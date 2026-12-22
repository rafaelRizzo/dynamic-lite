package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

// tone é um segundo de 440 Hz estéreo a 44,1 kHz.
func tone() pcm {
	a := pcm{rate: 44100, channels: 2, samples: make([]int16, 44100*2)}
	for i := range 44100 {
		v := int16(10000 * math.Sin(2*math.Pi*440*float64(i)/44100))
		a.samples[2*i], a.samples[2*i+1] = v, v
	}
	return a
}

func writeTone(t *testing.T) string {
	path := filepath.Join(t.TempDir(), "tom.wav")
	if err := os.WriteFile(path, wavPCM16(tone()), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// cada formato de saída volta a ser lido com a mesma duração.
func TestConvertFormats(t *testing.T) {
	in := writeTone(t)
	for _, format := range []string{"wav", "wav-ulaw", "wav-alaw", "gsm", "wav-gsm"} {
		out, err := convert(in, filepath.Dir(in), format, ConvertOptions{Format: format}, func(float64) {})
		if err != nil {
			t.Fatal(format, err)
		}
		a, err := decodeAudio(out.Path)
		if err != nil {
			t.Fatal(format, err)
		}
		seconds := float64(len(a.samples)/a.channels) / float64(a.rate)
		if math.Abs(seconds-1) > 0.05 {
			t.Errorf("%s: %v s", format, seconds)
		}
		peak := 0
		for _, s := range a.samples {
			peak = max(peak, int(s))
		}
		if peak < 7000 || peak > 13000 {
			t.Errorf("%s: pico %d", format, peak)
		}
	}
}

func TestMP3Rate(t *testing.T) {
	for in, want := range map[int]int{8000: 32000, 32000: 32000, 44100: 44100, 96000: 48000} {
		if got := mp3Rate(in); got != want {
			t.Errorf("mp3Rate(%d) = %d", in, got)
		}
	}
}

func TestG711(t *testing.T) {
	for i := range 256 {
		b := byte(i)
		if fromAlaw(alaw(fromAlaw(b))) != fromAlaw(b) || fromUlaw(ulaw(fromUlaw(b))) != fromUlaw(b) {
			t.Fatal("ida e volta difere no byte", i)
		}
	}
}

func TestSafeSuffix(t *testing.T) {
	if got := safeSuffix(`a/b\c:d*e`); got != "a_b_c_d_e" {
		t.Error(got)
	}
}
