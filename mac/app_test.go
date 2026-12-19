package main

import "testing"

func TestHit(t *testing.T) {
	l := layout{screen: Rect{0, 0, 1512, 982}, islandW: 200, islandH: 32}
	if !l.hit(756, 970) || l.hit(756, 900) || l.hit(500, 970) {
		t.Fatal("Hit Region errada")
	}
	if (layout{}).hit(0, 0) {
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

func TestParseState(t *testing.T) {
	s := parseState("playing\nspotify:track:x\nN\nA\nB\nurl\n200000\n1500\n70\ntrue\nfalse")
	if s.Track == nil || s.Track.Duration != 200 || s.Position != 1.5 || s.Volume != 70 || !s.Shuffle || s.Repeat != "off" {
		t.Fatalf("%+v", s)
	}
	if got := parseState("stopped"); got.Status != "stopped" || got.Track != nil {
		t.Fatalf("%+v", got)
	}
	if !s.equal(parseState("playing\nspotify:track:x\nN\nA\nB\nurl\n200000\n1500\n70\ntrue\nfalse")) {
		t.Fatal("estados iguais")
	}
}

func TestSystemSettingsURL(t *testing.T) {
	if !isSystemSettingsURL("x-apple.systempreferences:com.apple.wifi") || isSystemSettingsURL("https://x.com") || isSystemSettingsURL("x-apple.systempreferences: a") {
		t.Fatal("filtro de URL errado")
	}
}
