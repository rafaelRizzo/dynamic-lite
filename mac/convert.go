package main

/*
#cgo CFLAGS: -I/opt/homebrew/opt/lame/include -I/opt/homebrew/opt/libgsm/include
#cgo LDFLAGS: /opt/homebrew/opt/lame/lib/libmp3lame.a /opt/homebrew/opt/libgsm/lib/libgsm.a /opt/homebrew/opt/mpg123/lib/libmpg123.a
#include <gsm.h>
#include <lame/lame.h>
*/
import "C"

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"unsafe"
)

// Conversor de áudio: o afconvert (do macOS) decodifica, reamostra e mistura; libgsm e LAME codificam
// o que o sistema não grava.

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

// wavChunk devolve o conteúdo de um bloco RIFF ("fmt ", "data").
func wavChunk(b []byte, id string) []byte {
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return nil
	}
	for at := 12; at+8 <= len(b); {
		size := int(binary.LittleEndian.Uint32(b[at+4:]))
		if string(b[at:at+4]) == id {
			return b[at+8 : min(at+8+size, len(b))]
		}
		at += 8 + size + size&1
	}
	return nil
}

// decodeGSM: quadros crus (33 bytes) ou WAV49 (65 bytes a cada 2 quadros).
func decodeGSM(data []byte, wav49 bool) []int16 {
	h := C.gsm_create()
	defer C.gsm_destroy(h)
	var frame [160]int16
	var out []int16
	decode := func(at int) {
		C.gsm_decode(h, (*C.gsm_byte)(&data[at]), (*C.gsm_signal)(&frame[0]))
		out = append(out, frame[:]...)
	}
	if !wav49 {
		for at := 0; at+33 <= len(data); at += 33 {
			decode(at)
		}
		return out
	}
	on := C.int(1)
	C.gsm_option(h, C.GSM_OPT_WAV49, &on)
	for at := 0; at+65 <= len(data); at += 65 {
		decode(at)
		decode(at + 33)
	}
	return out
}

func encodeGSM(samples []int16, wav49 bool) []byte {
	h := C.gsm_create()
	defer C.gsm_destroy(h)
	on := C.int(1)
	if wav49 {
		C.gsm_option(h, C.GSM_OPT_WAV49, &on)
	}
	step := 160
	if wav49 {
		step = 320
	}
	out := []byte{}
	for at := 0; at < len(samples); at += step {
		block := make([]int16, step) // o resto do último bloco fica em silêncio
		copy(block, samples[at:])
		frame := make([]byte, 66)
		C.gsm_encode(h, (*C.gsm_signal)(&block[0]), (*C.gsm_byte)(&frame[0]))
		if wav49 {
			C.gsm_encode(h, (*C.gsm_signal)(&block[160]), (*C.gsm_byte)(&frame[32]))
			out = append(out, frame[:65]...)
		} else {
			out = append(out, frame[:33]...)
		}
	}
	return out
}

func encodeMP3(a pcm, kbps int) ([]byte, error) {
	lame := C.lame_init()
	if lame == nil {
		return nil, errors.New("falha no MP3: codec indisponível")
	}
	defer C.lame_close(lame)
	C.lame_set_num_channels(lame, C.int(a.channels))
	if a.channels == 1 {
		C.lame_set_mode(lame, C.MONO)
	}
	C.lame_set_in_samplerate(lame, C.int(a.rate))
	C.lame_set_brate(lame, C.int(min(max(kbps, 8), 320)))
	C.lame_set_quality(lame, 5)
	if C.lame_init_params(lame) < 0 {
		return nil, errors.New("falha no MP3: combinação de taxa e canais não suportada")
	}
	var out []byte
	buf := make([]byte, 1<<20)
	dst, size := (*C.uchar)(unsafe.Pointer(&buf[0])), C.int(len(buf))
	const block = 1152 * 64
	for at := 0; at < len(a.samples); at += block * a.channels {
		chunk := a.samples[at:min(at+block*a.channels, len(a.samples))]
		frames := C.int(len(chunk) / a.channels)
		in := (*C.short)(unsafe.Pointer(&chunk[0]))
		var n C.int
		if a.channels == 1 {
			n = C.lame_encode_buffer(lame, in, in, frames, dst, size)
		} else {
			n = C.lame_encode_buffer_interleaved(lame, in, frames, dst, size)
		}
		if n < 0 {
			return nil, errors.New("falha no MP3: codificação")
		}
		out = append(out, buf[:n]...)
	}
	n := C.lame_encode_flush(lame, dst, size)
	return append(out, buf[:max(n, 0)]...), nil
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

// decodeAudio devolve PCM 16 bits na taxa e canais pedidos (0 = os do arquivo).
func decodeAudio(input string, rate, channels int) (pcm, error) {
	tmp, err := os.MkdirTemp("", "dynamic-lite-convert")
	if err != nil {
		return pcm{}, err
	}
	defer os.RemoveAll(tmp)

	ext := strings.ToLower(filepath.Ext(input))
	if ext == ".mka" {
		raw, err := os.ReadFile(input)
		if err != nil {
			return pcm{}, err
		}
		data, to, err := demuxMKA(raw)
		if err != nil {
			return pcm{}, err
		}
		input = filepath.Join(tmp, "mka"+to)
		if err := os.WriteFile(input, data, 0o600); err != nil {
			return pcm{}, err
		}
	}
	if ext == ".gsm" || ext == ".wav" || ext == ".wav49" {
		raw, err := os.ReadFile(input)
		if err != nil {
			return pcm{}, err
		}
		format := wavChunk(raw, "fmt ")
		wav49 := len(format) >= 2 && binary.LittleEndian.Uint16(format) == 0x31
		if ext == ".gsm" || wav49 {
			data := raw
			if wav49 {
				data = wavChunk(raw, "data")
			}
			input = filepath.Join(tmp, "gsm.wav")
			if err := os.WriteFile(input, wavPCM16(pcm{8000, 1, decodeGSM(data, wav49)}), 0o600); err != nil {
				return pcm{}, err
			}
		}
	}

	// já está como pedido: não passa pelo afconvert, que recusa converter pro mesmo formato
	if a, ok := readPCM16(input); ok && (rate == 0 || a.rate == rate) && (channels == 0 && a.channels <= 2 || a.channels == channels) {
		return a, nil
	}
	out := filepath.Join(tmp, "out.wav")
	format := "LEI16"
	if rate > 0 {
		format += "@" + strconv.Itoa(rate)
	}
	args := []string{"-f", "WAVE", "-d", format}
	if channels > 0 {
		args = append(args, "-c", strconv.Itoa(channels), "--mix")
	}
	if msg, err := exec.Command("/usr/bin/afconvert", append(args, input, out)...).CombinedOutput(); err != nil {
		return pcm{}, fmt.Errorf("não consegui ler este áudio: %s", strings.TrimSpace(string(msg)))
	}
	a, ok := readPCM16(out)
	if !ok {
		return pcm{}, errors.New("não encontrei áudio no arquivo")
	}
	if a.channels > 2 {
		return decodeAudio(input, rate, 2)
	}
	return a, nil
}

// readPCM16 lê um WAV PCM de 16 bits; false se for outra coisa.
func readPCM16(path string) (pcm, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return pcm{}, false
	}
	le := binary.LittleEndian
	head, data := wavChunk(raw, "fmt "), wavChunk(raw, "data")
	if len(head) < 16 || len(data) < 2 || le.Uint16(head[14:]) != 16 {
		return pcm{}, false
	}
	// 1 = PCM; 0xFFFE = EXTENSIBLE, como o afconvert grava multicanal
	if tag := le.Uint16(head); tag != 1 && tag != 0xFFFE {
		return pcm{}, false
	}
	a := pcm{channels: int(le.Uint16(head[2:])), rate: int(le.Uint32(head[4:])), samples: make([]int16, len(data)/2)}
	for i := range a.samples {
		a.samples[i] = int16(le.Uint16(data[2*i:]))
	}
	return a, a.channels > 0 && a.rate > 0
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

func mp3Rate(rate int) int {
	best := 8000
	for _, r := range []int{11_025, 12_000, 16_000, 22_050, 24_000, 32_000, 44_100, 48_000} {
		if max(r-rate, rate-r) < max(best-rate, rate-best) {
			best = r
		}
	}
	return best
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

	a, err := decodeAudio(input, rate, channels)
	// o MP3 só aceita algumas taxas: quem reamostra pra mais próxima é o afconvert, não o LAME
	if err == nil && o.Format == "mp3" && mp3Rate(a.rate) != a.rate {
		a, err = decodeAudio(input, mp3Rate(a.rate), channels)
	}
	if err != nil {
		return Converted{}, err
	}
	progress(0.5)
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
	// o sufixo vai no nome do arquivo: sem separadores de pasta
	converted, err := convert(input, dir, safeSuffix(suffix), options, func(f float64) {
		a.app.Event.Emit("convert://progress", ConvertProgress{job, f})
	})
	if err == nil && a.currentSettings().ConvertSound {
		s := a.currentSettings()
		playSound(s.Sfx, s.SfxVolume)
	}
	return converted, err
}

func safeSuffix(s string) string { return strings.NewReplacer("/", "_", ":", "_").Replace(s) }
