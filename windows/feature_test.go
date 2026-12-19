package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"golang.org/x/crypto/blake2b"
	"slices"
	"testing"
)

func TestPomodoroCycle(t *testing.T) {
	s := defaultSettings()
	s.LongEvery = 2
	p := newPomodoro()
	var phases []string
	for i := range 4 {
		p.start(0, s)
		phases = append(phases, p.Phase)
		p.advance(int64(i), s)
	}
	if got := phases; got[0] != "focus" || got[1] != "short" || got[2] != "focus" || got[3] != "long" {
		t.Fatal(got)
	}
	p = newPomodoro()
	p.start(1000, s)
	p.pause(11_000)
	p.start(2_000_000, s)
	if p.Status != "running" || p.EndsAt != 2_000_000+25*60_000-10_000 {
		t.Fatalf("%+v", p)
	}
	if p.due(p.EndsAt-1) || !p.due(p.EndsAt) {
		t.Fatal("vencimento errado")
	}
}

func TestSchedulerFile(t *testing.T) {
	d := parseScheduler([]byte(`{"next_id":3,"reminders":[{"id":3,"text":"x","at":1,"fired":false}]}`))
	if d.NextID != 3 || len(d.Reminders) != 1 || d.Pomodoro.Status != "idle" {
		t.Fatalf("%+v", d)
	}
	if d := parseScheduler([]byte("{")); d.Reminders == nil {
		t.Fatal("lista nunca nil")
	}
}

func TestBestLyrics(t *testing.T) {
	s := func(v string) *string { return &v }
	f := func(v float64) *float64 { return &v }
	hits := []Lyrics{{PlainLyrics: s("texto"), Duration: f(200)}, {SyncedLyrics: s("outra"), Duration: f(260)}, {SyncedLyrics: s("certa"), Duration: f(201)}}
	if got := bestLyrics(hits, 200); *got.SyncedLyrics != "certa" {
		t.Fatal(*got.SyncedLyrics)
	}
	if bestLyrics([]Lyrics{{SyncedLyrics: s("  ")}}, 200) != nil {
		t.Fatal("letra vazia não vale")
	}
	if firstArtist("Daft Punk, Pharrell") != "Daft Punk" {
		t.Fatal("primeiro artista")
	}
}

func TestClaudeUsage(t *testing.T) {
	seen := map[string]bool{}
	line := []byte(`{"timestamp":"2026-10-11T20:00:00.000Z","requestId":"r","message":{"id":"m","model":"claude-sonnet-5-5","usage":{"input_tokens":1000000,"output_tokens":1000000}}}`)
	e, ok := parseLine(line, seen)
	if !ok || e.cost != 18 {
		t.Fatal(e, ok)
	}
	if _, again := parseLine(line, seen); again {
		t.Fatal("turno contado duas vezes")
	}
	t0 := 10 * hourMs
	if activeBlock([]usageEntry{{ts: t0}}, t0+blockMs) != nil {
		t.Fatal("bloco encerrado")
	}
	if b := activeBlock([]usageEntry{{ts: t0}, {ts: t0 + blockMs + 60_000}}, t0+blockMs+120_000); b == nil || b.Totals.Messages != 1 {
		t.Fatal(b)
	}
	if l := parseStatusline([]byte(`{"rate_limits":{"seven_day":{"used_percentage":57,"resets_at":10}}}`), 5); l.SevenDay.ResetsAt != 10_000 || l.FiveHour != nil {
		t.Fatal(l)
	}
}

func TestUpdateSignatureAndVersion(t *testing.T) {
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	b64 := base64.StdEncoding.EncodeToString
	id := []byte("12345678")
	key := b64([]byte("untrusted comment: k\n" + b64(slices.Concat([]byte("Ed"), id, public))))
	data := []byte("pacote")
	hash := blake2b.Sum512(data)
	sig := ed25519.Sign(private, hash[:])
	comment := "timestamp:1\tfile:a.tar.gz\tversion:1.2.0"
	global := ed25519.Sign(private, append(slices.Clone(sig), comment...))
	signature := b64([]byte("untrusted comment: s\n" + b64(slices.Concat([]byte("ED"), id, sig)) +
		"\ntrusted comment: " + comment + "\n" + b64(global) + "\n"))

	if err := verifyUpdate(data, key, signature, "1.2.0"); err != nil {
		t.Fatal(err)
	}
	if verifyUpdate([]byte("trocado"), key, signature, "1.2.0") == nil || verifyUpdate(data, key, signature, "1.3.0") == nil ||
		verifyUpdate(data, key, "lixo", "1.2.0") == nil {
		t.Fatal("aceitou pacote, versão ou assinatura errados")
	}
	if !newer("v0.16.0", "0.15.3") || newer("0.15.3", "0.15.3") || newer("0.9.0", "0.10.0") || newer("x", "0.1.0") {
		t.Fatal("comparação de versões")
	}
}

func TestShelfPrefix(t *testing.T) {
	if trimShelfID("19a2b3c4d5e1-19a2b3c4d5e2-som.wav") != "som.wav" || trimShelfID("meu-audio.wav") != "meu-audio.wav" {
		t.Fatal("prefixo da prateleira")
	}
}
