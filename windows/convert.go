package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// Conversor de áudio: o Media Foundation do Windows decodifica (MP3, M4A, AAC, FLAC, OGG, MKA) e grava o MP3;
// WAV PCM, G.711, GSM e a reamostragem são em Go, sem C (ADR 0013).

type ConvertOptions struct {
	Format     string `json:"format"` // wav, wav-ulaw, wav-alaw, gsm, wav-gsm, mp3
	SampleRate *int   `json:"sampleRate"`
	Channels   *int   `json:"channels"`
	Bitrate    *int   `json:"bitrate"`   // kbps, só no MP3
	Normalize  bool   `json:"normalize"` // leva o pico a -1 dBFS
}

type Converted struct {
	Path    string  `json:"path"`
	Bytes   int64   `json:"bytes"`
	Seconds float64 `json:"seconds"`
}

type ConvertProgress struct {
	Job      string  `json:"job"`
	Fraction float64 `json:"fraction"`
}

type pcm struct {
	rate, channels int
	samples        []int16 // intercaladas
}

func ulaw(s int16) byte {
	v, sign := int(s), 0
	if v < 0 {
		v, sign = -v, 0x80
	}
	v = min(v, 32635) + 0x84
	exp := 7
	for mask := 0x4000; exp > 0 && v&mask == 0; mask >>= 1 {
		exp--
	}
	return byte(^(sign | exp<<4 | (v>>(exp+3))&0x0F))
}

func alaw(s int16) byte {
	v, mask := int(s)>>3, 0xD5
	if v < 0 {
		v, mask = -v-1, 0x55
	}
	seg := 0
	for end := 0x1F; v > end && seg < 8; end = end<<1 | 1 {
		seg++
	}
	if seg == 8 {
		return byte(0x7F ^ mask)
	}
	shift := max(seg, 1)
	return byte((seg<<4 | (v>>shift)&0x0F) ^ mask)
}

func fromUlaw(b byte) int16 {
	u := int(^b)
	v := ((u&0x0F)<<3+0x84)<<((u>>4)&7) - 0x84
	if u&0x80 != 0 {
		v = -v
	}
	return int16(v)
}

func fromAlaw(b byte) int16 {
	a := int(b) ^ 0x55
	v, seg := (a&0x0F)<<4+8, (a>>4)&7
	if seg > 0 {
		v = (v + 0x100) << (seg - 1)
	}
	if a&0x80 == 0 {
		v = -v
	}
	return int16(v)
}

type chunk struct {
	id   string
	data []byte
}

func riff(chunks ...chunk) []byte {
	body := []byte("WAVE")
	for _, c := range chunks {
		body = binary.LittleEndian.AppendUint32(append(body, c.id...), uint32(len(c.data)))
		body = append(body, c.data...)
		if len(c.data)%2 == 1 {
			body = append(body, 0)
		}
	}
	return append(binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(len(body))), body...)
}

func fmtChunk(tag, channels, rate, byteRate, align, bits int, extra []byte) chunk {
	le := binary.LittleEndian
	f := le.AppendUint16(le.AppendUint16(nil, uint16(tag)), uint16(channels))
	f = le.AppendUint32(le.AppendUint32(f, uint32(rate)), uint32(byteRate))
	f = le.AppendUint16(le.AppendUint16(f, uint16(align)), uint16(bits))
	if tag != 1 {
		f = append(le.AppendUint16(f, uint16(len(extra))), extra...)
	}
	return chunk{"fmt ", f}
}

func factChunk(samples int) chunk {
	return chunk{"fact", binary.LittleEndian.AppendUint32(nil, uint32(samples))}
}

func wavPCM16(a pcm) []byte {
	var data bytes.Buffer
	_ = binary.Write(&data, binary.LittleEndian, a.samples) // buffer em memória não falha
	return riff(fmtChunk(1, a.channels, a.rate, a.rate*a.channels*2, a.channels*2, 16, nil), chunk{"data", data.Bytes()})
}

func wavG711(samples []int16, tag int, encode func(int16) byte) []byte {
	data := make([]byte, len(samples))
	for i, s := range samples {
		data[i] = encode(s)
	}
	return riff(fmtChunk(tag, 1, 8000, 8000, 1, 8, nil), factChunk(len(samples)), chunk{"data", data})
}

// readWAV lê o que dispensa o sistema: PCM 16 bits, G.711 e GSM dentro de WAV; false se for outra coisa.
func readWAV(raw []byte) (pcm, bool) {
	le := binary.LittleEndian
	head, data := wavChunk(raw, "fmt "), wavChunk(raw, "data")
	if len(head) < 16 || len(data) == 0 {
		return pcm{}, false
	}
	a := pcm{channels: int(le.Uint16(head[2:])), rate: int(le.Uint32(head[4:]))}
	tag, bits := le.Uint16(head), le.Uint16(head[14:])
	switch {
	case tag == 0x31:
		a.samples = decodeGSM(data, true)
	case (tag == 6 || tag == 7) && bits == 8:
		expand := fromAlaw
		if tag == 7 {
			expand = fromUlaw
		}
		a.samples = make([]int16, len(data))
		for i, b := range data {
			a.samples[i] = expand(b)
		}
	case (tag == 1 || tag == 0xFFFE) && bits == 16: // 0xFFFE = EXTENSIBLE
		a.samples = make([]int16, len(data)/2)
		for i := range a.samples {
			a.samples[i] = int16(le.Uint16(data[2*i:]))
		}
	default:
		return pcm{}, false
	}
	return a, a.channels > 0 && a.rate > 0 && len(a.samples) >= a.channels
}

// mixChannels: mono é a média de todos; estéreo duplica o mono ou fica com os dois primeiros.
func mixChannels(a pcm, target int) pcm {
	if target == a.channels {
		return a
	}
	frames := len(a.samples) / a.channels
	out := make([]int16, frames*target)
	for i := range frames {
		frame := a.samples[i*a.channels : (i+1)*a.channels]
		if target == 1 {
			sum := 0
			for _, s := range frame {
				sum += int(s)
			}
			out[i] = int16(sum / a.channels)
			continue
		}
		for c := range target {
			out[i*target+c] = frame[min(c, a.channels-1)]
		}
	}
	return pcm{a.rate, target, out}
}

func gcd(a, b int) int {
	if b == 0 {
		return a
	}
	return gcd(b, a%b)
}

// resample usa um passa-baixa sinc com janela Blackman em fases pré-calculadas (polifásico). O corte fica um
// pouco abaixo da metade da taxa de saída, pra não deixar aliasing ao reduzir.
func resample(a pcm, to int) pcm {
	if a.rate == to || len(a.samples) == 0 {
		return a
	}
	const zeros, maxPhases = 12.0, 8192
	g := gcd(a.rate, to)
	l, m := to/g, a.rate/g
	phases := min(l, maxPhases)
	fc := 0.5 * min(float64(to)/float64(a.rate), 1) * 0.96
	half := zeros / (2 * fc)
	radius := int(math.Ceil(half))
	taps := 2 * radius
	kernels := make([][]float32, phases)
	for p := range kernels {
		frac, sum := float64(p)/float64(phases), 0.0
		k := make([]float64, taps)
		for j := range k {
			x := float64(j-radius+1) - frac
			if math.Abs(x) >= half {
				continue
			}
			sinc, w := 1.0, math.Pi*2*fc*x
			if math.Abs(w) >= 1e-9 {
				sinc = math.Sin(w) / w
			}
			t := x / half
			k[j] = 2 * fc * sinc * (0.42 + 0.5*math.Cos(math.Pi*t) + 0.08*math.Cos(2*math.Pi*t))
			sum += k[j]
		}
		kernels[p] = make([]float32, taps)
		for j, v := range k {
			kernels[p][j] = float32(v / sum)
		}
	}
	ch := a.channels
	frames := len(a.samples) / ch
	n := (frames*l + m - 1) / m
	out := make([]int16, n*ch)
	for i := range n {
		at, rem := i*m/l, i*m%l
		phase := int(math.Round(float64(rem) / float64(l) * float64(phases)))
		if phase >= phases {
			phase, at = 0, at+1
		}
		start := at - radius + 1
		for c := range ch {
			var acc float32
			for j, k := range kernels[phase] {
				if s := start + j; s >= 0 && s < frames {
					acc += float32(a.samples[s*ch+c]) * k
				}
			}
			out[i*ch+c] = int16(min(max(math.Round(float64(acc)), -32768), 32767))
		}
	}
	return pcm{to, ch, out}
}

// decodeAudio devolve o PCM 16 bits do arquivo, na taxa e canais dele.
func decodeAudio(input string) (pcm, error) {
	switch strings.ToLower(filepath.Ext(input)) {
	case ".gsm":
		raw, err := os.ReadFile(input)
		if err != nil {
			return pcm{}, err
		}
		if samples := decodeGSM(raw, false); len(samples) > 0 {
			return pcm{8000, 1, samples}, nil
		}
		return pcm{}, errors.New("não encontrei áudio no arquivo")
	case ".wav", ".wave", ".wav49":
		raw, err := os.ReadFile(input)
		if err != nil {
			return pcm{}, err
		}
		if a, ok := readWAV(raw); ok {
			return a, nil
		}
	}
	a, err := decodeSystem(input)
	if err != nil {
		return pcm{}, fmt.Errorf("não consegui ler este áudio: %w", err)
	}
	if a.channels < 1 || a.rate < 1 || len(a.samples) < a.channels {
		return pcm{}, errors.New("não encontrei áudio no arquivo")
	}
	return a, nil
}

func normalize(samples []int16) {
	peak := 0
	for _, s := range samples {
		peak = max(peak, int(s), -int(s))
	}
	if peak == 0 {
		return
	}
	gain := 0.891 * 32767 / float64(peak)
	for i, s := range samples {
		samples[i] = int16(math.Round(float64(s) * gain))
	}
}

// freePath é `pasta/nome_sufixo.ext`, com " (2)", " (3)"... se já existir: nunca sobrescreve.
func freePath(dir, stem, suffix, ext string) string {
	if suffix != "" {
		stem += "_" + suffix
	}
	path := filepath.Join(dir, stem+"."+ext)
	for n := 2; ; n++ {
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			return path
		}
		path = filepath.Join(dir, fmt.Sprintf("%s (%d).%s", stem, n, ext))
	}
}

// mp3Rate é a taxa que o codificador MP3 do Windows aceita mais próxima da pedida.
func mp3Rate(rate int) int {
	switch {
	case rate <= 38_000:
		return 32_000
	case rate <= 46_000:
		return 44_100
	}
	return 48_000
}

func convert(input, outDir, suffix string, o ConvertOptions, progress func(float64)) (Converted, error) {
	value := func(p *int, lo, hi int) int {
		if p == nil {
			return 0
		}
		return min(max(*p, lo), hi)
	}
	rate, channels := value(o.SampleRate, 8000, 192_000), value(o.Channels, 1, 2)
	ext := "wav"
	switch o.Format {
	case "wav":
	case "wav-ulaw", "wav-alaw", "wav-gsm":
		rate, channels = 8000, 1 // telefonia só existe em 8 kHz mono
	case "gsm":
		rate, channels, ext = 8000, 1, "gsm"
	case "mp3":
		ext = "mp3"
	default:
		return Converted{}, fmt.Errorf("formato desconhecido: %s", o.Format)
	}

	a, err := decodeAudio(input)
	if err != nil {
		return Converted{}, err
	}
	progress(0.4)
	if channels == 0 {
		channels = min(a.channels, 2)
	}
	if rate == 0 {
		rate = a.rate
	}
	if o.Format == "mp3" {
		rate = mp3Rate(rate)
	}
	a = resample(mixChannels(a, channels), rate)
	progress(0.6)
	if o.Normalize {
		normalize(a.samples)
	}
	var out []byte
	switch o.Format {
	case "wav":
		out = wavPCM16(a)
	case "wav-ulaw":
		out = wavG711(a.samples, 7, ulaw)
	case "wav-alaw":
		out = wavG711(a.samples, 6, alaw)
	case "gsm":
		out = encodeGSM(a.samples, false)
	case "wav-gsm":
		extra := binary.LittleEndian.AppendUint16(nil, 320)
		out = riff(fmtChunk(0x31, 1, 8000, 1625, 65, 0, extra), factChunk(len(a.samples)), chunk{"data", encodeGSM(a.samples, true)})
	case "mp3":
		kbps := 128
		if o.Bitrate != nil {
			kbps = *o.Bitrate
		}
		if out, err = encodeMP3(a, kbps); err != nil {
			return Converted{}, err
		}
	}
	progress(0.9)

	name := filepath.Base(input)
	path := freePath(outDir, strings.TrimSuffix(name, filepath.Ext(name)), suffix, ext)
	if err := os.WriteFile(path, out, 0o644); err != nil {
		return Converted{}, err
	}
	progress(1)
	return Converted{path, int64(len(out)), float64(len(a.samples)/a.channels) / float64(a.rate)}, nil
}

func (a *App) ConvertAudio(job, input string, outDir *string, suffix string, options ConvertOptions) (Converted, error) {
	dir := filepath.Dir(input)
	if outDir != nil && *outDir != "" {
		dir = *outDir
	}
	converted, err := convert(input, dir, safeSuffix(suffix), options, func(f float64) {
		a.app.Event.Emit("convert://progress", ConvertProgress{job, f})
	})
	if s := a.currentSettings(); err == nil && s.ConvertSound {
		playSound(s.Sfx, s.SfxVolume)
	}
	return converted, err
}

// safeSuffix: o sufixo vai no nome do arquivo, sem separadores de pasta nem caracteres que o Windows recusa.
func safeSuffix(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, s)
}
