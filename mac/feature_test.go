package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"golang.org/x/crypto/blake2b"
	"math"
	"os"
	"path/filepath"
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

func TestBluetoothParsers(t *testing.T) {
	d := parseProfiler([]byte(`{"SPBluetoothDataType":[{"device_connected":[{"AirPods":{"device_address":"AA:01","device_batteryLevelLeft":"15%","device_batteryLevelRight":"80%"}}],"device_not_connected":[{"Caixa":{}}]}]}`))
	if len(d) != 2 || *d[0].Battery != 15 || d[1].Battery != nil {
		t.Fatalf("%+v", d)
	}
	if parseAccps(" -AZ09 (id=2)\t90%; discharging\n")["AZ09"] != 90 {
		t.Fatal("accps")
	}
	ioreg := "+-o X\n \"BatteryPercent\" = 16\n \"DeviceAddress\" = \"bc-d0\"\n"
	if parseIoreg(ioreg)[addrKey("BC:D0")] != 16 {
		t.Fatal("ioreg")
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

func TestConvertRoundTrip(t *testing.T) {
	dir := t.TempDir()
	tone := make([]int16, 16000)
	for i := range tone {
		tone[i] = int16(8000 * math.Sin(float64(i)*2*math.Pi*440/16000))
	}
	input := filepath.Join(dir, "tom.wav")
	if err := os.WriteFile(input, wavPCM16(pcm{16000, 1, tone}), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"wav", "wav-ulaw", "wav-alaw", "gsm", "wav-gsm", "mp3"} {
		out, err := convert(input, dir, format, ConvertOptions{Format: format, Normalize: true}, func(float64) {})
		if err != nil {
			t.Fatal(format, err)
		}
		// o que gravamos tem que voltar a ser lido, com a mesma duração e som audível
		back, err := decodeAudio(out.Path, 8000, 1)
		if err != nil {
			t.Fatal(format, err)
		}
		peak := 0
		for _, s := range back.samples {
			peak = max(peak, int(s))
		}
		if seconds := float64(len(back.samples)) / 8000; math.Abs(seconds-1) > 0.15 || peak < 15000 {
			t.Fatalf("%s: %.2fs pico %d", format, seconds, peak)
		}
	}
	if ulaw(0) != 0xFF || alaw(0) != 0xD5 {
		t.Fatal("G.711")
	}
}

func TestSystemMediaTabs(t *testing.T) {
	url, title, site := pickTab("https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=3\t(2) Song - YouTube\n")
	if site != "YouTube" || youtubeID(url) != "dQw4w9WgXcQ" || cleanTitle(title) != "Song" {
		t.Fatal(url, title, site)
	}
	_, _, site = pickTab("https://example.com/\tE\nhttps://music.youtube.com/watch?v=abc\tX - YouTube Music\n")
	if site != "YouTube Music" || cleanTitle("\u3164\u3164 \u3164 - YouTube") != "" {
		t.Fatal(site)
	}
	if mediaSite("https://www.youtube.com/") != "" || mediaSite("https://youtu.be/abc") != "YouTube" || youtubeID("https://youtu.be/abc?t=1") != "abc" {
		t.Fatal("YouTube home/youtu.be")
	}
	if ownerApp("com.google.Chrome.helper.Renderer") != "com.google.Chrome" || ownerApp("com.apple.WebKit.GPU") != "com.apple.Safari" {
		t.Fatal("dono do helper")
	}
}

func TestAudioSource(t *testing.T) {
	running := func() bool { return true }
	if wantedSource(true, true, running) != spotifySource || wantedSource(false, true, running) != systemSource ||
		wantedSource(false, false, running) != noSource {
		t.Fatal("fonte do equalizer")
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

func TestMP3Rate(t *testing.T) {
	if mp3Rate(96_000) != 48_000 || mp3Rate(44_100) != 44_100 || mp3Rate(9000) != 8000 {
		t.Fatal("taxa do MP3")
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "alta.wav")
	if err := os.WriteFile(input, wavPCM16(pcm{96_000, 1, make([]int16, 96_000)}), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := convert(input, dir, "mp3", ConvertOptions{Format: "mp3"}, func(float64) {})
	if err != nil || out.Seconds < 0.9 || out.Seconds > 1.1 {
		t.Fatal(out, err)
	}
}
