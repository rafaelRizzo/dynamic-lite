package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"golang.org/x/crypto/blake2b"
	"slices"
	"testing"
	"time"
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

func TestNextRepeat(t *testing.T) {
	at := func(d, h int) int64 { return time.Date(2026, 10, d, h, 0, 0, 0, time.Local).UnixMilli() }
	// 11/10/2026 é domingo, 18h
	now := at(11, 18)
	for _, c := range []struct {
		from   int64
		repeat string
		want   int64
	}{
		{at(11, 9), "daily", at(12, 9)},
		{at(11, 19), "daily", at(11, 19)}, // ainda no futuro: não anda
		{at(1, 9), "weekly", at(15, 9)},   // quinta, perdeu várias: cai na próxima quinta
		{at(11, 8), "weekdays", at(12, 8)},
		{at(16, 8), "weekdays", at(16, 8)}, // sexta futura
	} {
		if got := nextRepeat(c.from, c.repeat, now); got != c.want {
			t.Errorf("nextRepeat(%v) = %v, quer %v", c.repeat, time.UnixMilli(got), time.UnixMilli(c.want))
		}
	}
	// sexta 17h repete na segunda
	if got := time.UnixMilli(nextRepeat(at(16, 17), "weekdays", at(16, 18))); got.Weekday() != time.Monday {
		t.Errorf("sexta repetiu em %v", got.Weekday())
	}
}

func TestWeatherHours(t *testing.T) {
	var f forecastResponse
	f.Current.Time = "2026-12-20T14:15"
	f.Hourly.Time = []string{"2026-12-20T13:00", "2026-12-20T14:00", "2026-12-20T15:00", "2026-12-20T16:00"}
	f.Hourly.Temp, f.Hourly.Code, f.Hourly.Rain = []float64{1, 2, 3, 4}, []int{0, 0, 3, 61}, []int{0, 0, 10, 80}
	f.Hourly.Mm = []float64{0, 0, 0.2, 3.4}
	f.Daily.Max, f.Daily.Min = []float64{30}, []float64{20}
	f.Daily.Chance, f.Daily.Sum = []int{80}, []float64{3.6}
	w := f.toWeather("X")
	if len(w.Hours) != 2 || w.Hours[0].Time != "15:00" || w.Hours[1].Rain != 80 || w.Hours[1].Mm != 3.4 || w.Max != 30 || w.RainChance != 80 || w.RainMm != 3.6 {
		t.Errorf("clima inesperado: %+v", w)
	}
}

func TestClipboardHistory(t *testing.T) {
	var h clipboardHistory
	h.add("a")
	h.add("b")
	got := h.add("a")
	if len(got) != 2 || got[0].Text != "a" || got[1].Text != "b" {
		t.Errorf("repetido não subiu ao topo: %+v", got)
	}
	for i := range 20 {
		got = h.add(string(rune('A' + i)))
	}
	if len(got) != clipboardMax {
		t.Errorf("limite = %d, quer %d", len(got), clipboardMax)
	}
	if got[0].Text != "T" || got[clipboardMax-1].Text != "K" {
		t.Errorf("quem sai deve ser o mais antigo: %+v", got)
	}
}

func TestClipboardRemove(t *testing.T) {
	var h clipboardHistory
	first := h.add("a")[0].ID
	h.add("b")
	if got := h.add("a"); got[0].ID != first {
		t.Errorf("repetido trocou de ID: %d, quer %d", got[0].ID, first)
	}
	if got := h.remove(first); len(got) != 1 || got[0].Text != "b" {
		t.Errorf("remove apagou o item errado: %+v", got)
	}
	if got := h.remove(999); len(got) != 1 {
		t.Errorf("ID inexistente mexeu na lista: %+v", got)
	}
	if got := h.remove(h.list()[0].ID); got == nil || len(got) != 0 {
		t.Errorf("apagar o último deve dar lista vazia, não nil: %v", got)
	}
}

func TestClipboardListNeverNil(t *testing.T) {
	var h clipboardHistory
	if h.list() == nil {
		t.Error("lista vazia virou nil (null no JSON derruba a tela)")
	}
	h.add("a")
	h.clear()
	if h.list() == nil {
		t.Error("lista limpa virou nil")
	}
}

func TestClipboardImages(t *testing.T) {
	var h clipboardHistory
	h.add("texto")
	h.addImage([]byte("png-a"), []byte("t"))
	got := h.addImage([]byte("png-a"), []byte("t"))
	if len(got) != 2 || got[0].Image == "" || got[1].Text != "texto" {
		t.Fatalf("imagem repetida deve subir sem duplicar: %+v", got)
	}
	if e, ok := h.find(got[0].ID); !ok || string(e.png) != "png-a" {
		t.Errorf("find não devolveu o PNG completo")
	}
}
