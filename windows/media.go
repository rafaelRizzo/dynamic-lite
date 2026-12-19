package main

// Metadados do áudio do sistema (ADR 0010): a sessão de mídia do Windows que está tocando (navegador,
// player...). Só roda enquanto há som audível.

import (
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	mediaPoll = 2 * time.Second
	mediaIdle = time.Second
)

// SystemMedia: só App é garantido.
type SystemMedia struct {
	App        string  `json:"app"`
	Title      *string `json:"title"`
	Site       *string `json:"site"` // artista ou canal, quando o app informa
	ArtworkURL *string `json:"artworkUrl"`
}

func (m *SystemMedia) equal(o *SystemMedia) bool {
	if m == nil || o == nil {
		return m == o
	}
	same := func(a, b *string) bool { return a == b || a != nil && b != nil && *a == *b }
	return m.App == o.App && same(m.Title, o.Title) && same(m.Site, o.Site) && same(m.ArtworkURL, o.ArtworkURL)
}

type mediaState struct {
	mu      sync.Mutex
	current *SystemMedia
}

func optional(s string) *string {
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}
	return &s
}

var knownApps = [][2]string{
	{"msedge", "Microsoft Edge"}, {"chrome", "Google Chrome"}, {"firefox", "Firefox"}, {"brave", "Brave"},
	{"opera", "Opera"}, {"vivaldi", "Vivaldi"}, {"applemusic", "Apple Music"}, {"itunes", "iTunes"},
	{"zunemusic", "Media Player"}, {"vlc", "VLC"}, {"spotify", "Spotify"},
}

// appLabel: nome legível a partir do AppUserModelId (`msedge.exe`, `Chrome`, `Microsoft.ZuneMusic_...!App`).
func appLabel(aumid string) string {
	lower := strings.ToLower(aumid)
	for _, k := range knownApps {
		if strings.Contains(lower, k[0]) {
			return k[1]
		}
	}
	base := aumid[strings.LastIndexAny(aumid, `!\`)+1:]
	if len(base) > 4 && strings.EqualFold(base[len(base)-4:], ".exe") {
		base = base[:len(base)-4]
	}
	if base == "" {
		return "App"
	}
	r, size := utf8.DecodeRuneInString(base)
	return string(unicode.ToUpper(r)) + base[size:]
}

func (m *mediaState) watch(audible func() bool, emit func(event string, data any)) {
	art := artCache{}
	for {
		var media *SystemMedia
		if audible() {
			media = readMedia(&art)
		}
		m.mu.Lock()
		dirty := !m.current.equal(media)
		m.current = media
		m.mu.Unlock()
		if dirty {
			emit("equalizer://media", media)
		}
		if media != nil {
			time.Sleep(mediaPoll)
		} else {
			time.Sleep(mediaIdle)
		}
	}
}

// artCache: ler a capa é uma ida ao sistema, só se repete quando a faixa muda ou ela ainda não chegou.
type artCache struct{ key, url string }

func (a *App) SystemMedia() *SystemMedia {
	a.media.mu.Lock()
	defer a.media.mu.Unlock()
	return a.media.current
}
