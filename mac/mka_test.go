package main

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestMKAFormats(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("sem ffmpeg pra gerar os arquivos de teste")
	}
	dir := t.TempDir()
	for name, codec := range map[string][]string{
		"flac": {"-c:a", "flac"}, "mp3": {"-c:a", "libmp3lame"}, "aac": {"-c:a", "aac"},
		"vorbis": {"-c:a", "vorbis", "-strict", "-2"}, "pcm16": {"-c:a", "pcm_s16le"}, "pcm24": {"-c:a", "pcm_s24le"},
	} {
		in := filepath.Join(dir, name+".mka")
		args := append([]string{"-loglevel", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=3", "-ac", "2"}, codec...)
		if out, err := exec.Command("ffmpeg", append(args, in)...).CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
		got, err := convert(in, dir, "x", ConvertOptions{Format: "wav"}, func(float64) {})
		if err != nil {
			t.Error(name, err)
			continue
		}
		a, _ := readPCM16(got.Path)
		sum := 0.0
		for _, s := range a.samples {
			sum += float64(s) * float64(s)
		}
		rms := math.Sqrt(sum / float64(max(len(a.samples), 1)))
		t.Log(name, got.Seconds, a.rate, a.channels, int(rms))
		if math.Abs(got.Seconds-3) > 0.2 || rms < 1000 {
			t.Error(name, "áudio errado")
		}
		_ = os.Remove(got.Path)
	}
}
