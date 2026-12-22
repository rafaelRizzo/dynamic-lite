package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

// Só roda no Windows (CI): o Media Foundation grava o MP3 nas taxas e canais que o app pede e lê de volta ele e
// um WAV que o Go não lê sozinho.
func TestMediaFoundation(t *testing.T) {
	in := writeTone(t)
	var last Converted
	for _, rate := range []int{8000, 44100, 48000} {
		for _, channels := range []int{1, 2} {
			out, err := convert(in, filepath.Dir(in), "", ConvertOptions{Format: "mp3", SampleRate: &rate, Channels: &channels}, func(float64) {})
			if err != nil {
				t.Fatal(rate, channels, err)
			}
			a, err := decodeSystem(out.Path)
			if err != nil || a.channels != channels || a.rate != mp3Rate(rate) {
				t.Fatal(rate, channels, a.rate, a.channels, err)
			}
			last = out
		}
	}
	// WAV de 8 bits: fica fora do readWAV
	low := riff(fmtChunk(1, 1, 8000, 8000, 1, 8, nil), chunk{"data", make([]byte, 8000)})
	wav8 := filepath.Join(filepath.Dir(in), "8bits.wav")
	if err := os.WriteFile(wav8, low, 0o600); err != nil {
		t.Fatal(err)
	}
	// o preset de 192k mantém os canais da origem
	for _, channels := range []int{1, 2} {
		kbps := 192
		if _, err := convert(in, filepath.Dir(in), "192k", ConvertOptions{Format: "mp3", Channels: &channels, Bitrate: &kbps}, func(float64) {}); err != nil {
			t.Fatal("192k", channels, err)
		}
	}
	paths := []string{last.Path, wav8, "testdata/tom.m4a", "testdata/tom.flac", "testdata/tom.mka"}
	// o codec de OGG vem das extensões de mídia da loja: pode faltar no Windows Server do CI
	if _, err := decodeSystem(testdata(t, "tom.ogg")); err != nil {
		t.Log("sem decodificador de OGG nesta máquina:", err)
	}
	for _, path := range paths {
		abs, err := filepath.Abs(path)
		if err != nil {
			t.Fatal(err)
		}
		a, err := decodeSystem(abs)
		if err != nil {
			t.Fatal(path, err)
		}
		if seconds := float64(len(a.samples)/a.channels) / float64(a.rate); math.Abs(seconds-1) > 0.15 {
			t.Error(path, a.rate, a.channels, seconds)
		}
	}
}

func testdata(t *testing.T, name string) string {
	path, err := filepath.Abs(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return path
}
