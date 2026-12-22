package main

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// Settings: fonte da verdade no Go, JSON em Application Support, aplicadas na hora.
// Os nomes JSON são os mesmos do app em Rust: o arquivo antigo carrega sem conversão.
type Settings struct {
	Style                string   `json:"style"`
	Opacity              float64  `json:"opacity"`
	ExpandOn             string   `json:"expandOn"`
	HoverDelayMs         int      `json:"hoverDelayMs"`
	HoverExitDelayMs     int      `json:"hoverExitDelayMs"`
	HideIdleWithoutNotch bool     `json:"hideIdleWithoutNotch"`
	Accent               string   `json:"accent"`
	EqualizerStyle       string   `json:"equalizerStyle"`
	SystemAudio          bool     `json:"systemAudio"`
	EqualizerFps         int      `json:"equalizerFps"`
	EqualizerGifSize     int      `json:"equalizerGifSize"`
	EqualizerGifBytes    uint64   `json:"equalizerGifBytes"`
	EqualizerGifRev      uint64   `json:"equalizerGifRev"`
	Haptics              bool     `json:"haptics"`
	RememberTab          bool     `json:"rememberTab"`
	ShowMenuBarIcon      bool     `json:"showMenuBarIcon"`
	Display              string   `json:"display"`
	AllSpaces            bool     `json:"allSpaces"`
	HideInMissionControl bool     `json:"hideInMissionControl"`
	AutoUpdate           bool     `json:"autoUpdate"`
	ShowClaudeUsage      bool     `json:"showClaudeUsage"`
	ClaudeLiveLimits     bool     `json:"claudeLiveLimits"`
	ShowAgenda           bool     `json:"showAgenda"`
	CalendarLeadMin      int      `json:"calendarLeadMin"`
	ShowPomodoro         bool     `json:"showPomodoro"`
	FocusMin             int      `json:"focusMin"`
	ShortBreakMin        int      `json:"shortBreakMin"`
	LongBreakMin         int      `json:"longBreakMin"`
	LongEvery            int      `json:"longEvery"`
	AutoStartNext        bool     `json:"autoStartNext"`
	Sfx                  string   `json:"sfx"`
	SfxVolume            float64  `json:"sfxVolume"`
	ShowBluetooth        bool     `json:"showBluetooth"`
	ShowLyrics           bool     `json:"showLyrics"`
	LyricsOffsetMs       int      `json:"lyricsOffsetMs"`
	ShowFiles            bool     `json:"showFiles"`
	ConvertSound         bool     `json:"convertSound"`
	ShowShortcuts        bool     `json:"showShortcuts"`
	Shortcuts            []string `json:"shortcuts"`
	ShowClipboard        bool     `json:"showClipboard"`
	ShowWeather          bool     `json:"showWeather"`
	WeatherCity          string   `json:"weatherCity"`
	WeatherLat           float64  `json:"weatherLat"`
	WeatherLon           float64  `json:"weatherLon"`
	ShowNotifications    bool     `json:"showNotifications"`
	NotifyWhatsApp       bool     `json:"notifyWhatsApp"`
	NotifyDiscord        bool     `json:"notifyDiscord"`
	NotifyHideText       bool     `json:"notifyHideText"`
}

const maxShortcuts = 12

func defaultSettings() Settings {
	return Settings{
		Style: "black", Opacity: 0.8, ExpandOn: "hover", HoverDelayMs: 100, HoverExitDelayMs: 300,
		HideIdleWithoutNotch: true, Accent: "artwork", EqualizerStyle: "bars", EqualizerGifSize: 24,
		EqualizerFps: 15,
		Haptics:      true, RememberTab: true, ShowMenuBarIcon: true, Display: "auto",
		AllSpaces: true, HideInMissionControl: true, AutoUpdate: true, ShowClaudeUsage: true,
		ClaudeLiveLimits: true, ShowAgenda: true, CalendarLeadMin: 5, ShowPomodoro: true, FocusMin: 25,
		ShortBreakMin: 5, LongBreakMin: 15, LongEvery: 4, Sfx: "Glass", SfxVolume: 0.8,
		ShowBluetooth: true, ShowLyrics: true, ShowFiles: true, ConvertSound: true,
		NotifyWhatsApp: true, NotifyDiscord: true,
		Shortcuts: []string{"wifi", "bluetooth", "sound", "battery", "displays", "notifications"},
	}
}

func (s Settings) valid() bool {
	return slices.Contains([]string{"black", "translucent", "glass", "themed"}, s.Style) &&
		slices.Contains([]string{"hover", "click"}, s.ExpandOn) &&
		slices.Contains([]string{"artwork", "white"}, s.Accent) &&
		slices.Contains([]string{"bars", "gif"}, s.EqualizerStyle)
}

func (s Settings) sanitized() Settings {
	clamp := func(v, lo, hi int) int { return min(max(v, lo), hi) }
	s.Opacity = min(max(s.Opacity, 0.6), 1)
	s.EqualizerGifSize = clamp(s.EqualizerGifSize, 16, 32)
	if !slices.Contains([]int{15, 24, 30, 60}, s.EqualizerFps) {
		s.EqualizerFps = 15
	}
	s.HoverDelayMs = clamp(s.HoverDelayMs, 0, 1000)
	s.HoverExitDelayMs = clamp(s.HoverExitDelayMs, 0, 3000)
	if s.Display == "" {
		s.Display = "auto"
	}
	s.CalendarLeadMin = clamp(s.CalendarLeadMin, 0, 60)
	s.FocusMin = clamp(s.FocusMin, 1, 1440)
	s.ShortBreakMin = clamp(s.ShortBreakMin, 1, 1440)
	s.LongBreakMin = clamp(s.LongBreakMin, 1, 1440)
	s.LongEvery = clamp(s.LongEvery, 2, 10)
	s.SfxVolume = min(max(s.SfxVolume, 0.1), 1)
	s.LyricsOffsetMs = clamp(s.LyricsOffsetMs, -3000, 3000)
	notAlnum := func(r rune) bool { return r > unicode.MaxASCII || !(unicode.IsLetter(r) || unicode.IsDigit(r)) }
	if s.Sfx == "" || strings.ContainsFunc(s.Sfx, notAlnum) {
		s.Sfx = "Glass"
	}
	seen := map[string]bool{}
	shortcuts := []string{} // nunca nil: o frontend espera uma lista
	for _, id := range s.Shortcuts {
		if id != "" && len(id) <= 32 && !seen[id] && len(shortcuts) < maxShortcuts {
			seen[id] = true
			shortcuts = append(shortcuts, id)
		}
	}
	s.Shortcuts = shortcuts
	city := []rune(strings.TrimSpace(s.WeatherCity))
	s.WeatherCity = string(city[:min(len(city), 80)])
	s.WeatherLat, s.WeatherLon = min(max(s.WeatherLat, -90), 90), min(max(s.WeatherLon, -180), 180)
	return s
}

// parseSettings completa com os padrões o que faltar; arquivo inválido vira padrão.
func parseSettings(raw []byte) Settings {
	s := defaultSettings()
	if err := json.Unmarshal(raw, &s); err != nil || !s.valid() {
		return defaultSettings()
	}
	return s.sanitized()
}

func settingsPath() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, bundleID, "settings.json"), err
}

func loadSettings() Settings {
	path, err := settingsPath()
	if err != nil {
		return defaultSettings()
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return defaultSettings()
	}
	return parseSettings(raw)
}

// saveSettings grava por arquivo temporário: uma queda no meio não corrompe o anterior.
func saveSettings(s Settings) error {
	path, err := settingsPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", raw, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

func (a *App) GetSettings() Settings { return a.currentSettings() }

func (a *App) SetSettings(value Settings) error {
	if !value.valid() {
		return errors.New("ajuste com valor desconhecido")
	}
	value = value.sanitized()

	a.mu.Lock()
	previous := a.settings
	// dados do GIF são do Go: o frontend não sobrescreve (pode estar com a cópia antiga)
	value.EqualizerGifBytes, value.EqualizerGifRev = previous.EqualizerGifBytes, previous.EqualizerGifRev
	if value.EqualizerGifBytes == 0 {
		value.EqualizerStyle = "bars"
	}
	err := saveSettings(value)
	if err == nil {
		a.settings = value
	}
	a.mu.Unlock()
	if err != nil {
		log.Printf("salvar ajustes: %v", err)
		return err
	}

	if previous.Display != value.Display {
		a.reposition()
	}
	if previous.AllSpaces != value.AllSpaces || previous.HideInMissionControl != value.HideInMissionControl {
		a.applySpaces()
	}
	if previous.ShowMenuBarIcon != value.ShowMenuBarIcon {
		a.applyTray()
	}
	a.sched.wakeUp() // durações e agenda mudam o próximo vencimento
	a.eq.refresh()
	a.app.Event.Emit("settings://changed", value)
	return nil
}
