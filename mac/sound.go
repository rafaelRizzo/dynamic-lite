package main

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

// Sons do sistema via afplay, sem dependência de áudio.
const soundsDir = "/System/Library/Sounds"

// só nomes simples: nada de caminhos
var soundName = regexp.MustCompile(`^[A-Za-z0-9]+$`)

func playSound(name string, volume float64) {
	if !soundName.MatchString(name) {
		return
	}
	cmd := exec.Command("afplay", "-v", fmt.Sprintf("%.2f", min(max(volume, 0), 1)), soundsDir+"/"+name+".aiff")
	if cmd.Start() == nil {
		go func() { _ = cmd.Wait() }() // sem deixar zumbi
	}
}

func (a *App) ListSounds() []string {
	names := []string{}
	entries, _ := os.ReadDir(soundsDir) // já vem ordenado
	for _, e := range entries {
		if name, ok := strings.CutSuffix(e.Name(), ".aiff"); ok {
			names = append(names, name)
		}
	}
	return names
}

func (a *App) PlaySound(name string, volume float64) { playSound(name, volume) }
