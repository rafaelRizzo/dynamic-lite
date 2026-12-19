package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// GIF do equalizer e iniciar com o macOS.

const maxGifBytes = 50 << 20

func (a *App) setGif(bytes uint64) error {
	a.mu.Lock()
	s := a.settings
	s.EqualizerGifBytes, s.EqualizerGifRev = bytes, uint64(time.Now().UnixMilli())
	if bytes == 0 {
		s.EqualizerStyle = "bars"
	}
	err := saveSettings(s)
	if err == nil {
		a.settings = s
	}
	a.mu.Unlock()
	if err == nil {
		a.app.Event.Emit("settings://changed", s)
	}
	return err
}

// EqualizerGifPick abre o seletor e valida assinatura e limite. false = cancelou.
func (a *App) EqualizerGifPick() (bool, error) {
	application.InvokeSync(activateApp)
	path, err := a.app.Dialog.OpenFile().SetTitle("Escolher GIF").AddFilter("GIF", "*.gif").CanChooseFiles(true).PromptForSingleSelection()
	if err != nil || path == "" {
		return false, nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	if info.Size() > maxGifBytes {
		return false, fmt.Errorf("O GIF tem %.1f MB. O limite é 50 MB.", float64(info.Size())/(1<<20))
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	if len(raw) < 6 || (string(raw[:6]) != "GIF87a" && string(raw[:6]) != "GIF89a") {
		return false, errors.New("Formato não suportado. Envie um arquivo GIF.")
	}
	target, err := dataPath("equalizer.gif")
	if err != nil {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return false, err
	}
	// temporário + rename: uma falha no meio não deixa um GIF pela metade
	if err := os.WriteFile(target+".tmp", raw, 0o600); err != nil {
		return false, err
	}
	if err := os.Rename(target+".tmp", target); err != nil {
		return false, err
	}
	return true, a.setGif(uint64(len(raw)))
}

func (a *App) EqualizerGifRemove() error {
	path, err := dataPath("equalizer.gif")
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return a.setGif(0)
}

// EqualizerGifRead devolve base64; native.ts converte em ArrayBuffer.
func (a *App) EqualizerGifRead() (string, error) {
	path, err := dataPath("equalizer.gif")
	if err != nil {
		return "", err
	}
	raw, err := os.ReadFile(path)
	return base64.StdEncoding.EncodeToString(raw), err
}

func (a *App) GetAutostart() bool {
	on, err := a.app.Autostart.IsEnabled()
	return err == nil && on
}

func (a *App) SetAutostart(enabled bool) (bool, error) {
	var err error
	if enabled {
		err = a.app.Autostart.Enable()
	} else {
		err = a.app.Autostart.Disable()
	}
	return a.GetAutostart(), err
}
