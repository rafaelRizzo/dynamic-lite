package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Uso do Claude Code lido dos transcritos locais, com leitura incremental (ADR 0008).

const (
	hourMs  = int64(3_600_000)
	blockMs = 5 * hourMs
	// o bastante pra achar onde o bloco de 5h atual começou
	usageWindow = 48 * time.Hour
	statusFile  = ".claude/dynano-usage.json"
	usageURL    = "https://api.anthropic.com/api/oauth/usage"
	liveTTL     = 2 * time.Minute
	liveBackoff = 5 * time.Minute // depois de falha: não insiste num Keychain negado
)

type usageEntry struct {
	ts                                   int64
	input, output, cacheWrite, cacheRead int64
	cost                                 float64
}

type UsageTotals struct {
	Input      int64   `json:"input"`
	Output     int64   `json:"output"`
	CacheWrite int64   `json:"cacheWrite"`
	CacheRead  int64   `json:"cacheRead"`
	Cost       float64 `json:"cost"` // USD, estimado
	Messages   int     `json:"messages"`
}

func (t *UsageTotals) add(e usageEntry) {
	t.Input += e.input
	t.Output += e.output
	t.CacheWrite += e.cacheWrite
	t.CacheRead += e.cacheRead
	t.Cost += e.cost
	t.Messages++
}

type UsageBlock struct {
	Start  int64       `json:"start"`
	End    int64       `json:"end"`
	Totals UsageTotals `json:"totals"`
}

type UsageLimit struct {
	Used     float64 `json:"used"` // 0-100
	ResetsAt int64   `json:"resetsAt"`
}

type UsageLimits struct {
	FiveHour  *UsageLimit `json:"fiveHour"`
	SevenDay  *UsageLimit `json:"sevenDay"`
	UpdatedAt int64       `json:"updatedAt"`
	Live      bool        `json:"live"`
}

type ClaudeUsage struct {
	Today     UsageTotals  `json:"today"`
	Limits    *UsageLimits `json:"limits"`
	LiveError *string      `json:"liveError"` // keychain, expired, network
	Block     *UsageBlock  `json:"block"`
}

// rates: USD por milhão de tokens (entrada, saída), estimativa por família.
func rates(model string) (float64, float64) {
	m := strings.ToLower(model)
	switch {
	case strings.Contains(m, "haiku"):
		return 1, 5
	case strings.Contains(m, "opus"):
		if strings.Contains(m, "opus-4-1") || strings.Contains(m, "opus-4-2025") || strings.Contains(m, "claude-3-opus") {
			return 15, 75
		}
		return 5, 25
	}
	return 3, 15
}

// costOf: escrita de cache custa 1,25x a entrada e leitura 0,1x.
func costOf(model string, input, output, cacheWrite, cacheRead int64) float64 {
	in, out := rates(model)
	return (float64(input)*in + float64(output)*out + float64(cacheWrite)*in*1.25 + float64(cacheRead)*in*0.1) / 1e6
}

func parseTS(s string) int64 {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return 0
	}
	return t.UnixMilli()
}

func clampPercent(v float64) float64 { return min(max(v, 0), 100) }

// parseStatusline lê o JSON do statusline do Claude Code (resets_at em segundos).
func parseStatusline(raw []byte, updatedAt int64) *UsageLimits {
	type limit struct {
		Used     *float64 `json:"used_percentage"`
		ResetsAt *float64 `json:"resets_at"`
	}
	var file struct {
		RateLimits struct {
			FiveHour *limit `json:"five_hour"`
			SevenDay *limit `json:"seven_day"`
		} `json:"rate_limits"`
	}
	if json.Unmarshal(raw, &file) != nil {
		return nil
	}
	of := func(l *limit) *UsageLimit {
		if l == nil || l.Used == nil || l.ResetsAt == nil {
			return nil
		}
		return &UsageLimit{Used: clampPercent(*l.Used), ResetsAt: int64(*l.ResetsAt * 1000)}
	}
	five, seven := of(file.RateLimits.FiveHour), of(file.RateLimits.SevenDay)
	if five == nil && seven == nil {
		return nil
	}
	return &UsageLimits{FiveHour: five, SevenDay: seven, UpdatedAt: updatedAt}
}

func parseAPIUsage(raw []byte, now int64) *UsageLimits {
	type limit struct {
		Utilization *float64 `json:"utilization"`
		ResetsAt    *string  `json:"resets_at"`
	}
	var api struct {
		FiveHour *limit `json:"five_hour"`
		SevenDay *limit `json:"seven_day"`
	}
	if json.Unmarshal(raw, &api) != nil {
		return nil
	}
	of := func(l *limit) *UsageLimit {
		if l == nil || l.Utilization == nil {
			return nil
		}
		out := &UsageLimit{Used: clampPercent(*l.Utilization)}
		if l.ResetsAt != nil {
			out.ResetsAt = parseTS(*l.ResetsAt)
		}
		return out
	}
	five, seven := of(api.FiveHour), of(api.SevenDay)
	if five == nil && seven == nil {
		return nil
	}
	return &UsageLimits{FiveHour: five, SevenDay: seven, UpdatedAt: now, Live: true}
}

// readToken lê o token de acesso do Claude Code (no Windows fica em arquivo, não há Keychain).
// Só em memória: nunca é salvo nem logado. "keychain" é o código que o frontend já conhece.
func readToken(now int64) (string, string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "keychain"
	}
	raw, err := os.ReadFile(filepath.Join(home, ".claude", ".credentials.json"))
	if err != nil {
		return "", "keychain"
	}
	var creds struct {
		OAuth struct {
			AccessToken string `json:"accessToken"`
			ExpiresAt   *int64 `json:"expiresAt"`
		} `json:"claudeAiOauth"`
	}
	if json.Unmarshal(raw, &creds) != nil || creds.OAuth.AccessToken == "" {
		return "", "keychain"
	}
	// o Claude Code renova o token quando roda; vencido, o arquivo do statusline cobre
	if creds.OAuth.ExpiresAt != nil && *creds.OAuth.ExpiresAt <= now+30_000 {
		return "", "expired"
	}
	return creds.OAuth.AccessToken, ""
}

func fetchUsage(token string) ([]byte, error) {
	req, err := http.NewRequest("GET", usageURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("anthropic-beta", "oauth-2025-04-20")
	req.Header.Set("Accept", "application/json")
	res, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, errors.New(res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 1<<20))
}

var live struct {
	sync.Mutex
	at     time.Time
	limits *UsageLimits
	err    string
}

func liveLimits(now int64) (*UsageLimits, string) {
	live.Lock()
	defer live.Unlock()
	ttl := liveTTL
	if live.err != "" {
		ttl = liveBackoff
	}
	if !live.at.IsZero() && time.Since(live.at) < ttl {
		return live.limits, live.err
	}
	token, failure := readToken(now)
	var limits *UsageLimits
	if failure == "" {
		if body, err := fetchUsage(token); err == nil {
			limits = parseAPIUsage(body, now)
		}
		if limits == nil {
			failure = "network"
		}
	}
	live.at, live.limits, live.err = time.Now(), limits, failure
	return limits, failure
}

// activeBlock: começa na hora cheia do primeiro uso e dura 5h; uso depois do fim, ou após 5h de pausa, abre outro.
// `entries` ordenadas por ts.
func activeBlock(entries []usageEntry, now int64) *UsageBlock {
	var start, last int64
	first := 0
	for i, e := range entries {
		if i == 0 || e.ts >= start+blockMs || e.ts-last >= blockMs {
			start, first = e.ts-e.ts%hourMs, i
		}
		last = e.ts
	}
	if len(entries) == 0 || now >= start+blockMs || now-last >= blockMs {
		return nil
	}
	block := &UsageBlock{Start: start, End: start + blockMs}
	for _, e := range entries[first:] {
		block.Totals.add(e)
	}
	return block
}

type transcript struct {
	offset  int64 // sempre no fim de uma linha completa
	entries []usageEntry
}

var usage struct {
	sync.Mutex
	files map[string]*transcript
	// message.id:requestId: o mesmo turno aparece em várias linhas
	seen map[string]bool
}

func parseLine(raw []byte, seen map[string]bool) (usageEntry, bool) {
	var none usageEntry
	// a maioria das linhas não tem uso: nem parseia
	if !bytes.Contains(raw, []byte(`"usage"`)) {
		return none, false
	}
	var line struct {
		Timestamp string `json:"timestamp"`
		RequestID string `json:"requestId"`
		Message   *struct {
			ID    string `json:"id"`
			Model string `json:"model"`
			Usage *struct {
				Input      int64 `json:"input_tokens"`
				Output     int64 `json:"output_tokens"`
				CacheWrite int64 `json:"cache_creation_input_tokens"`
				CacheRead  int64 `json:"cache_read_input_tokens"`
			} `json:"usage"`
		} `json:"message"`
	}
	if json.Unmarshal(raw, &line) != nil || line.Message == nil || line.Message.Usage == nil {
		return none, false
	}
	m := line.Message
	ts := parseTS(line.Timestamp)
	if strings.HasPrefix(m.Model, "<") || ts == 0 { // "<synthetic>"
		return none, false
	}
	if m.ID != "" {
		key := m.ID + ":" + line.RequestID
		if seen[key] {
			return none, false
		}
		seen[key] = true
	}
	u := m.Usage
	return usageEntry{ts, u.Input, u.Output, u.CacheWrite, u.CacheRead, costOf(m.Model, u.Input, u.Output, u.CacheWrite, u.CacheRead)}, true
}

// ingest lê o que foi anexado desde a última vez.
func ingest(path string, t *transcript) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return
	}
	if info.Size() < t.offset {
		*t = transcript{} // arquivo recomeçou
	}
	if info.Size() == t.offset {
		return
	}
	chunk, err := io.ReadAll(io.NewSectionReader(f, t.offset, info.Size()-t.offset))
	if err != nil {
		return
	}
	// a última linha pode estar sendo escrita: só consome até o último "\n"
	end := bytes.LastIndexByte(chunk, '\n')
	if end < 0 {
		return
	}
	t.offset += int64(end) + 1
	for _, line := range bytes.Split(chunk[:end], []byte("\n")) {
		if e, ok := parseLine(line, usage.seen); ok {
			t.entries = append(t.entries, e)
		}
	}
}

// readUsage: totais desde dayStart (meia-noite local) e o bloco de 5h em andamento.
func readUsage(dayStart int64, askAccount bool) ClaudeUsage {
	now := time.Now().UnixMilli()
	var out ClaudeUsage
	home, err := os.UserHomeDir()
	if err != nil {
		return out
	}
	cutoff := time.Now().Add(-usageWindow)

	usage.Lock()
	defer usage.Unlock()
	if usage.seen == nil {
		usage.seen = map[string]bool{}
	}
	files := map[string]*transcript{} // quem saiu da janela libera memória
	_ = filepath.WalkDir(filepath.Join(home, ".claude/projects"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".jsonl" {
			return nil
		}
		if info, err := d.Info(); err != nil || info.ModTime().Before(cutoff) {
			return nil
		}
		files[path] = cmp.Or(usage.files[path], &transcript{})
		ingest(path, files[path])
		return nil
	})
	usage.files = files

	var entries []usageEntry
	for _, t := range files {
		for _, e := range t.entries {
			if e.ts >= now-usageWindow.Milliseconds() {
				entries = append(entries, e)
			}
		}
	}
	slices.SortFunc(entries, func(a, b usageEntry) int { return cmp.Compare(a.ts, b.ts) })
	for _, e := range entries {
		if e.ts >= dayStart {
			out.Today.add(e)
		}
	}
	out.Block = activeBlock(entries, now)

	// ao vivo primeiro; se falhar ou estiver desligado, o arquivo do statusline cobre
	if askAccount {
		limits, failure := liveLimits(now)
		out.Limits = limits
		if failure != "" {
			out.LiveError = &failure
		}
	}
	if out.Limits == nil {
		path := filepath.Join(home, statusFile)
		if info, err := os.Stat(path); err == nil {
			if raw, err := os.ReadFile(path); err == nil {
				out.Limits = parseStatusline(raw, info.ModTime().UnixMilli())
			}
		}
	}
	return out
}

func (a *App) ClaudeUsage(dayStart int64) ClaudeUsage {
	return readUsage(dayStart, a.currentSettings().ClaudeLiveLimits)
}
