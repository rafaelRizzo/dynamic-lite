package main

import "testing"

func TestHit(t *testing.T) {
	l := layout{screen: Rect{0, 0, 1920, 1080}, scale: 1.5, islandW: 200, islandH: 32}
	if !l.hit(960, 10) || l.hit(960, 100) || l.hit(500, 10) || !l.hit(1100, 40) {
		t.Fatal("Hit Region errada")
	}
	if (layout{scale: 1}).hit(0, 0) {
		t.Fatal("Island sem tamanho não tem Hit Region")
	}
}

func TestParseSettings(t *testing.T) {
	s := parseSettings([]byte(`{"opacity": 2, "autoUpdate": false, "shortcuts": ["a","a",""]}`))
	if s.Opacity != 1 || s.AutoUpdate || !s.Haptics || len(s.Shortcuts) != 1 {
		t.Fatalf("padrões ou limites errados: %+v", s)
	}
	for _, raw := range []string{`{`, `{"style":"neon"}`} {
		if got := parseSettings([]byte(raw)); got.Style != "black" || got.Opacity != 0.8 {
			t.Fatalf("%s deveria virar padrão", raw)
		}
	}
}

func TestSystemSettingsURL(t *testing.T) {
	if !isSystemSettingsURL("ms-settings:bluetooth") || isSystemSettingsURL("https://x.com") ||
		isSystemSettingsURL("ms-settings:a&calc") || isSystemSettingsURL("ms-settings: a") {
		t.Fatal("filtro de URL errado")
	}
}
