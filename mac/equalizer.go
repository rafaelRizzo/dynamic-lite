package main

/*
#cgo LDFLAGS: -framework CoreAudio
#include <stdlib.h>
#include "audio_darwin.h"
*/
import "C"

import (
	"strings"
	"sync/atomic"
	"time"
	"unsafe"
)

// Equalizer ao vivo (ADR 0005, 0010): o Spotify tocando manda; senão, o sistema (se ligado e com saída
// aberta). Sem suporte ou permissão nada é emitido e o frontend mantém a animação CSS.

const (
	// variação mínima (0-1) em alguma barra pra valer um novo evento
	minDelta = 0.015
	// repete o último nível nesse intervalo, menor que o LIVE_TIMEOUT do frontend (400 ms)
	levelsHeartbeat = 200 * time.Millisecond
	// tocando sem tap (Spotify sem processo de áudio, device ocupado): tenta de novo
	tapRetry = 5 * time.Second
	// com a fonte Sistema ligada, de quanto em quanto tempo se olha se algum app começou/parou de tocar
	systemPoll = time.Second
	// sem sinal por esse tempo o áudio do sistema conta como parado (pausas curtas não piscam a Island)
	systemHold = 2 * time.Second
)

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

func wantedSource(spotify, system bool, outputRunning func() bool) audioSource {
	switch {
	case spotify:
		return spotifySource
	case system && outputRunning():
		return systemSource
	}
	return noSource
}

func outputBundles() []string {
	raw := C.dlOutputBundles()
	if raw == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(raw))
	return strings.Split(C.GoString(raw), "\n")
}

func appName(bundleID string) string {
	id := C.CString(bundleID)
	defer C.free(unsafe.Pointer(id))
	raw := C.dlAppName(id)
	if raw == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(raw))
	return C.GoString(raw)
}

// run é o único dono do tap: liga enquanto há o que mostrar e desliga sem áudio (some o indicador de
// gravação). Criar o tap pode bloquear no pedido de permissão.
func (e *equalizer) run(systemEnabled func() bool, fps func() int, emit func(event string, data any)) {
	var (
		tap         unsafe.Pointer
		source      audioSource
		frames      <-chan time.Time
		sent        [4]float32
		heard       uint32
		lastHeard   time.Time
		lastSent    time.Time
		first       bool
		rate        = fps()
		frameTicker = time.NewTicker(time.Second / time.Duration(rate))
		control     = time.NewTimer(0)
	)
	frameTicker.Stop()

	setAudible := func(on bool) {
		if e.audible.Swap(on) != on {
			emit("equalizer://system", on)
		}
	}
	stop := func() {
		if tap == nil {
			return
		}
		frameTicker.Stop()
		C.dlTapStop(tap)
		tap, frames, source = nil, nil, noSource
		setAudible(false)
	}
	reconcile := func() {
		if now := fps(); now != rate {
			rate = now
			if tap != nil {
				frameTicker.Reset(time.Second / time.Duration(rate))
			}
		}
		want := wantedSource(e.playing.Load(), systemEnabled(), func() bool { return len(outputBundles()) > 0 })
		if want != source {
			stop() // o tap antigo sai antes do novo entrar
			if want != noSource {
				if tap = C.dlTapStart(C.bool(want == systemSource)); tap != nil {
					source, heard, first = want, 0, true
					frameTicker.Reset(time.Second / time.Duration(rate))
					frames = frameTicker.C
				}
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
		case <-frames:
			var out [4]C.float
			count := uint32(C.dlTapLevels(tap, &out[0]))
			if count != heard {
				heard, lastHeard = count, time.Now()
			}
			if source == systemSource {
				setAudible(count > 0 && time.Since(lastHeard) < systemHold)
			}
			if count == 0 {
				continue
			}
			bands := [4]float32{float32(out[0]), float32(out[1]), float32(out[2]), float32(out[3])}
			// repete o último nível: sem isso, som baixo e estável parece mudo e o frontend liga a animação falsa
			if first || changed(bands, sent) || time.Since(lastSent) >= levelsHeartbeat {
				sent, first, lastSent = bands, false, time.Now()
				emit("equalizer://levels", bands)
			}
		}
	}
}

func changed(a, b [4]float32) bool {
	for i := range a {
		if d := a[i] - b[i]; d >= minDelta || d <= -minDelta {
			return true
		}
	}
	return false
}

func (a *App) EqualizerSystemActive() bool { return a.eq.audible.Load() }
