package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Sons de C:\Windows\Media, sem dependência de áudio: o WAV é lido, o volume aplicado nas amostras e o
// resultado tocado da memória.

const defaultSound = "Windows Notify System Generic"

// só nomes simples: nada de caminhos
var soundName = regexp.MustCompile(`^[A-Za-z0-9 _-][A-Za-z0-9 ._-]{0,63}$`)

func validSound(name string) bool {
	return soundName.MatchString(name) && !strings.Contains(name, "..")
}

func soundsDir() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return filepath.Join(root, "Media")
}

// applyVolume escala (0-1) um WAV PCM de 16 bits no próprio buffer. Outros formatos tocam como estão.
func applyVolume(wav []byte, volume float64) {
	format := wavChunk(wav, "fmt ")
	if len(format) < 16 || binary.LittleEndian.Uint16(format) != 1 || binary.LittleEndian.Uint16(format[14:]) != 16 {
		return
	}
	data := wavChunk(wav, "data")
	for i := 0; i+1 < len(data); i += 2 {
		v := float64(int16(binary.LittleEndian.Uint16(data[i:]))) * volume
		binary.LittleEndian.PutUint16(data[i:], uint16(int16(v)))
	}
}

// wavChunk devolve o conteúdo de um bloco RIFF ("fmt ", "data"), apontando pro buffer original.
func wavChunk(b []byte, id string) []byte {
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return nil
	}
	for at := 12; at+8 <= len(b); {
		size := int(binary.LittleEndian.Uint32(b[at+4:]))
		if size < 0 {
			return nil
		}
		if string(b[at:at+4]) == id {
			return b[at+8 : min(at+8+size, len(b))]
		}
		at += 8 + size + size&1
	}
	return nil
}

func playSound(name string, volume float64) {
	if !validSound(name) {
		return
	}
	raw, err := os.ReadFile(filepath.Join(soundsDir(), name+".wav"))
	if err != nil {
		// as Settings podem vir do macOS ou de outra máquina
		if raw, err = os.ReadFile(filepath.Join(soundsDir(), defaultSound+".wav")); err != nil {
			return
		}
	}
	applyVolume(raw, min(max(volume, 0), 1))
	go playWav(raw) // bloqueia até o som acabar
}

func (a *App) ListSounds() []string {
	names := []string{}
	entries, _ := os.ReadDir(soundsDir())
	for _, e := range entries {
		if name, ok := strings.CutSuffix(e.Name(), ".wav"); ok && validSound(name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

func (a *App) PlaySound(name string, volume float64) { playSound(name, volume) }
