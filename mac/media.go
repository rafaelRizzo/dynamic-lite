package main

import (
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Metadados do áudio do sistema (ADR 0010): sem MediaRemote, lê a aba do navegador que está tocando por
// AppleScript (título e, no YouTube, a miniatura). Só roda enquanto há som audível no sistema.

const (
	mediaPoll = 2 * time.Second
	mediaIdle = time.Second
)

// SystemMedia: só App é garantido; o resto vem de uma aba reconhecida.
type SystemMedia struct {
	App        string  `json:"app"`
	Title      *string `json:"title"`
	Site       *string `json:"site"`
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

type browser struct {
	id, name string
	safari   bool
}

var browsers = []browser{
	{"com.google.Chrome", "Google Chrome", false},
	{"com.microsoft.edgemac", "Microsoft Edge", false},
	{"com.brave.Browser", "Brave Browser", false},
	{"company.thebrowser.Browser", "Arc", false},
	{"com.vivaldi.Vivaldi", "Vivaldi", false},
	{"com.operasoftware.Opera", "Opera", false},
	{"com.apple.Safari", "Safari", true},
}

// sites de mídia; mais específicos primeiro (music.youtube.com antes de youtube.com)
var sites = [][2]string{
	{"music.youtube.com", "YouTube Music"},
	{"youtube.com", "YouTube"},
	{"youtu.be", "YouTube"},
	{"soundcloud.com", "SoundCloud"},
	{"open.spotify.com", "Spotify"},
	{"music.apple.com", "Apple Music"},
	{"deezer.com", "Deezer"},
	{"twitch.tv", "Twitch"},
	{"netflix.com", "Netflix"},
	{"primevideo.com", "Prime Video"},
}

// tabsScript: primeira linha é a aba ativa, depois todas, no formato URL<tab>título.
func tabsScript(b browser) string {
	active, title := "active tab of front window", "title"
	if b.safari {
		active, title = "current tab of front window", "name"
	}
	return strings.NewReplacer("{name}", b.name, "{active}", active, "{title}", title).Replace(`tell application "{name}"
  set t to ASCII character 9
  set n to linefeed
  set r to ""
  try
    set r to (URL of {active}) & t & ({title} of {active})
  end try
  set r to r & n
  repeat with w in windows
    try
      set us to URL of tabs of w
      set ts to {title} of tabs of w
      repeat with i from 1 to count of us
        set r to r & (item i of us) & t & (item i of ts) & n
      end repeat
    end try
  end repeat
  return r
end tell`)
}

// splitURL: (host sem www, caminho + query) de uma URL http(s).
func splitURL(url string) (string, string, bool) {
	rest, ok := strings.CutPrefix(url, "https://")
	if !ok {
		if rest, ok = strings.CutPrefix(url, "http://"); !ok {
			return "", "", false
		}
	}
	end := strings.IndexByte(rest, '/')
	if end < 0 {
		end = len(rest)
	}
	return strings.TrimPrefix(rest[:end], "www."), rest[end:], true
}

func mediaSite(url string) string {
	host, path, ok := splitURL(url)
	if !ok {
		return ""
	}
	for _, s := range sites {
		if host != s[0] && !strings.HasSuffix(host, "."+s[0]) {
			continue
		}
		// YouTube comum só conta com vídeo aberto, não a home ou a busca
		video := slices.ContainsFunc([]string{"/watch", "/shorts", "/live"}, func(p string) bool { return strings.HasPrefix(path, p) })
		if s[0] == "youtube.com" && !video {
			return ""
		}
		return s[1]
	}
	return ""
}

// youtubeID: só [A-Za-z0-9_-], que vai direto numa URL de imagem.
func youtubeID(url string) string {
	host, path, ok := splitURL(url)
	if !ok {
		return ""
	}
	id := ""
	if host == "youtu.be" {
		id = strings.TrimLeft(path, "/")
		if i := strings.IndexAny(id, "?&#"); i >= 0 {
			id = id[:i]
		}
	} else if _, query, found := strings.Cut(path, "?"); found {
		for _, kv := range strings.FieldsFunc(query, func(r rune) bool { return r == '&' || r == '#' }) {
			if v, ok := strings.CutPrefix(kv, "v="); ok {
				id = v
				break
			}
		}
	}
	bad := func(r rune) bool {
		return r > unicode.MaxASCII || !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_')
	}
	if id == "" || len(id) > 20 || strings.ContainsFunc(id, bad) {
		return ""
	}
	return id
}

// invisible: caractere que não desenha nada; há vídeos intitulados só com eles.
func invisible(r rune) bool {
	switch r {
	case '\u115F', '\u1160', '\u3164', '\uFFA0', '\u2800', '\u2060':
		return true
	}
	return unicode.IsSpace(r) || r >= '\u200B' && r <= '\u200F'
}

// cleanTitle tira o contador de notificações "(3) " e o sufixo do site; vazio se nada for visível.
func cleanTitle(title string) string {
	t := strings.TrimSpace(title)
	if rest, ok := strings.CutPrefix(t, "("); ok {
		if n, after, found := strings.Cut(rest, ") "); found && !strings.ContainsFunc(n, func(r rune) bool { return r < '0' || r > '9' }) {
			t = after
		}
	}
	t = strings.TrimSuffix(strings.TrimSuffix(t, " - YouTube Music"), " - YouTube")
	if !strings.ContainsFunc(t, func(r rune) bool { return !invisible(r) }) {
		return ""
	}
	return strings.TrimSpace(t)
}

// pickTab: a ativa se for de mídia; senão a primeira de mídia (o AppleScript não diz qual é audível).
func pickTab(raw string) (url, title, site string) {
	for _, line := range strings.Split(raw, "\n") {
		u, t, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		if s := mediaSite(u); s != "" {
			return u, t, s
		}
	}
	return "", "", ""
}

// ownerApp: helper de navegador vira o navegador; o áudio do Safari sai do WebKit.GPU.
func ownerApp(bundle string) string {
	if strings.HasPrefix(bundle, "com.apple.WebKit") {
		return "com.apple.Safari"
	}
	if i := strings.Index(strings.ToLower(bundle), ".helper"); i >= 0 {
		return bundle[:i]
	}
	return bundle
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func readMedia() *SystemMedia {
	var owners []string
	for _, b := range outputBundles() {
		owners = append(owners, ownerApp(b))
	}
	// navegador primeiro: é o que dá título e miniatura
	for _, b := range browsers {
		if !slices.Contains(owners, b.id) {
			continue
		}
		media := &SystemMedia{App: b.name}
		if name := appName(b.id); name != "" {
			media.App = name
		}
		// `tell application` abriria o navegador se estivesse fechado
		if !isAppRunning(b.id) {
			return media
		}
		raw, err := osascript(tabsScript(b))
		if err != nil {
			return media
		}
		url, title, site := pickTab(raw)
		if site == "" {
			return media
		}
		media.Title, media.Site = optional(cleanTitle(title)), &site
		if id := youtubeID(url); id != "" {
			media.ArtworkURL = optional("https://i.ytimg.com/vi/" + id + "/mqdefault.jpg")
		}
		return media
	}
	for _, o := range owners {
		if name := appName(o); name != "" {
			return &SystemMedia{App: name}
		}
	}
	return nil
}

func (m *mediaState) watch(audible func() bool, emit func(event string, data any)) {
	for {
		var media *SystemMedia
		if audible() {
			media = readMedia()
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

func (a *App) SystemMedia() *SystemMedia {
	a.media.mu.Lock()
	defer a.media.mu.Unlock()
	return a.media.current
}
