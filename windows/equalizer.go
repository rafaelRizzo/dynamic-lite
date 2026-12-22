package main

// Equalizer ao vivo (ADR 0005, 0010): captura o que sai pela caixa de som padrão (WASAPI loopback, sem
// pedir permissão) e reduz a 4 bandas. O loopback pega o mix inteiro do sistema.

import (
	"math"
	"sync/atomic"
	"time"
)

const (
	// variação mínima (0-1) em alguma barra pra valer um novo evento
	minDelta = 0.015
	// repete o último nível nesse intervalo, menor que o LIVE_TIMEOUT do frontend (400 ms)
	levelsHeartbeat = 200 * time.Millisecond
	// sem captura (nenhuma saída, device trocado): tenta de novo
	tapRetry = 5 * time.Second
	// com a fonte Sistema ligada, de quanto em quanto tempo se olha se a captura ainda está viva
	systemPoll = time.Second
	// sem sinal por esse tempo o áudio do sistema conta como parado (pausas curtas não piscam a Island)
	systemHold = 2 * time.Second

	bandQ      = 1.0
	attackSec  = 0.008
	releaseSec = 0.06
	// média recente de cada banda: a barra mostra as batidas, não o volume absoluto
	average = 0.8
	// desvio da média que leva a barra do meio ao topo (ou ao fundo)
	punchDB = 5.0
	// meia-vida do pico: trechos baixos encolhem as barras
	peakDecay = 3.0
	// abaixo do pico, quanto até a barra zerar
	rangeDB = 30.0
	// ~-80 dBFS
	silence = 1e-4
)

// centro (Hz) de cada barra: grave, médio-grave, médio, agudo
var bandCenters = [4]float64{80, 350, 1500, 6000}

// biquad passa-banda RBJ (ganho 0 dB no centro), forma direta transposta II.
type biquad struct{ b0, b2, a1, a2, z1, z2 float64 }

func bandPass(freq, q, rate float64) biquad {
	w := 2 * math.Pi * min(freq, rate*0.45) / rate
	alpha := math.Sin(w) / (2 * q)
	a0 := 1 + alpha
	return biquad{b0: alpha / a0, b2: -alpha / a0, a1: -2 * math.Cos(w) / a0, a2: (1 - alpha) / a0}
}

func (f *biquad) run(x float64) float64 {
	y := f.b0*x + f.z1
	f.z1 = -f.a1*y + f.z2
	f.z2 = f.b2*x - f.a2*y
	return y
}

type analyzer struct {
	rate           float64
	filters        [4]biquad
	env, avg, peak [4]float64
}

func newAnalyzer(rate float64) *analyzer {
	a := &analyzer{rate: rate}
	for i, f := range bandCenters {
		a.filters[i] = bandPass(f, bandQ, rate)
		a.avg[i], a.peak[i] = silence, silence
	}
	return a
}

// settled: todos os envelopes já caíram ao silêncio.
func (a *analyzer) settled() bool {
	return a.env[0] <= silence && a.env[1] <= silence && a.env[2] <= silence && a.env[3] <= silence
}

// process recebe um bloco mono e devolve as 4 barras (0-1) e se há som.
func (a *analyzer) process(mono []float32) (bands [4]float32, heard bool) {
	if len(mono) == 0 {
		return
	}
	var energy [4]float64
	for _, x := range mono {
		for i := range a.filters {
			y := a.filters[i].run(float64(x))
			energy[i] += y * y
		}
	}
	dt := float64(len(mono)) / a.rate
	up, down := 1-math.Exp(-dt/attackSec), 1-math.Exp(-dt/releaseSec)
	smooth, decay := 1-math.Exp(-dt/average), math.Pow(0.5, dt/peakDecay)
	db := func(ratio float64) float64 { return 20 * math.Log10(max(ratio, 1e-6)) }
	for i, e := range energy {
		rms := math.Sqrt(e / float64(len(mono)))
		k := down
		if rms > a.env[i] {
			k = up
		}
		a.env[i] += (rms - a.env[i]) * k
		a.avg[i] = max(a.avg[i]+(a.env[i]-a.avg[i])*smooth, silence)
		a.peak[i] = max(a.peak[i]*decay, a.env[i], silence)
		if a.env[i] > silence {
			heard = true
			punch := min(max(0.5+db(a.env[i]/a.avg[i])/(2*punchDB), 0), 1)
			loud := min(max(1+db(a.avg[i]/a.peak[i])/rangeDB, 0), 1)
			bands[i] = float32(punch * loud)
		}
	}
	return
}

type audioSource int

const (
	noSource audioSource = iota
	spotifySource
	systemSource
)

type equalizer struct {
	playing atomic.Bool   // Spotify tocando
	audible atomic.Bool   // há som no sistema (só com a fonte Sistema)
	wake    chan struct{} // Spotify ou Settings mudaram
}

func newEqualizer() *equalizer { return &equalizer{wake: make(chan struct{}, 1)} }

func (e *equalizer) refresh() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

func (e *equalizer) setPlaying(playing bool) {
	e.playing.Store(playing)
	e.refresh()
}

// wantedSource: o Spotify tocando manda; senão, o sistema (se ligado).
func wantedSource(spotify, system bool) audioSource {
	switch {
	case spotify:
		return spotifySource
	case system:
		return systemSource
	}
	return noSource
}

func changed(a, b [4]float32) bool {
	for i := range a {
		if d := a[i] - b[i]; d >= minDelta || d <= -minDelta {
			return true
		}
	}
	return false
}

// run liga a captura enquanto há o que mostrar e desliga quando não há.
func (e *equalizer) run(systemEnabled func() bool, fps func() int, emit func(event string, data any)) {
	var (
		tap       *tap
		source    audioSource
		sent      [4]float32
		lastHeard time.Time
		lastSent  time.Time
		first     bool
		control   = time.NewTimer(0)
		frame     = time.NewTimer(time.Hour)
	)
	setAudible := func(on bool) {
		if e.audible.Swap(on) != on {
			emit("equalizer://system", on)
		}
	}
	reconcile := func() {
		want := wantedSource(e.playing.Load(), systemEnabled())
		if tap != nil && (want != source || tap.dead()) {
			tap.stop()
			tap, source = nil, noSource
			setAudible(false)
		}
		if tap == nil && want != noSource {
			if tap = startTap(); tap != nil {
				source, first = want, true
				frame.Reset(0)
			}
		}
		wait := tapRetry
		if systemEnabled() {
			wait = systemPoll
		}
		control.Reset(wait)
	}

	for {
		select {
		case <-e.wake:
			reconcile()
		case <-control.C:
			reconcile()
		case <-frame.C:
			if tap == nil {
				continue
			}
			bands, heard := tap.levels()
			if heard {
				lastHeard = time.Now()
			}
			audible := source == systemSource && time.Since(lastHeard) < systemHold
			if source == systemSource {
				setAudible(audible)
			}
			if !lastHeard.IsZero() && (first || changed(bands, sent) || time.Since(lastSent) >= levelsHeartbeat) {
				sent, first, lastSent = bands, false, time.Now()
				emit("equalizer://levels", bands)
			}
			next := time.Second / time.Duration(fps())
			// sistema em silêncio: olha devagar até o som voltar
			if source == systemSource && !audible {
				next = 120 * time.Millisecond
			}
			frame.Reset(next)
		}
	}
}

func (a *App) EqualizerSystemActive() bool { return a.eq.audible.Load() }
