package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Letra na LRCLIB (gratuita, sem chave). A busca roda no Go pro CSP do frontend continuar sem rede.

const (
	lyricsAPI = "https://lrclib.net/api"
	// faixas em cache; ao encher, recomeça do zero
	lyricsCacheMax = 40
	// diferença máxima de duração (s) pra contar como a mesma gravação
	durationSlack = 3.0
)

type Lyrics struct {
	SyncedLyrics *string  `json:"syncedLyrics"`
	PlainLyrics  *string  `json:"plainLyrics"`
	Duration     *float64 `json:"duration,omitempty"`
}

func filled(s *string) bool      { return s != nil && strings.TrimSpace(*s) != "" }
func (l Lyrics) hasSynced() bool { return filled(l.SyncedLyrics) }
func (l Lyrics) hasText() bool   { return l.hasSynced() || filled(l.PlainLyrics) }

var (
	lyricsClient = &http.Client{Timeout: 8 * time.Second}
	lyricsMu     sync.Mutex
	lyricsCache  = map[string]*Lyrics{}
)

// getJSON: 404 é "não existe" (found=false); qualquer outra falha é erro (rede fora, serviço instável).
func getJSON(endpoint string, query url.Values, out any) (found bool, err error) {
	req, err := http.NewRequest("GET", endpoint+"?"+query.Encode(), nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("User-Agent", "DynamicLite/"+version+" (https://github.com/rafaelRizzo/dynamic-lite)")
	res, err := lyricsClient.Do(req)
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		return true, json.NewDecoder(res.Body).Decode(out)
	case http.StatusNotFound:
		return false, nil
	}
	return false, errors.New(res.Status)
}

// firstArtist de "A, B": a LRCLIB casa melhor só com ele.
func firstArtist(artist string) string {
	if i := strings.IndexAny(artist, ",&"); i >= 0 {
		artist = artist[:i]
	}
	return strings.TrimSpace(artist)
}

// bestLyrics: da mesma duração e sincronizada, depois qualquer sincronizada, depois a primeira com texto.
func bestLyrics(hits []Lyrics, duration float64) *Lyrics {
	var synced, first *Lyrics
	for i := range hits {
		h := &hits[i]
		if !h.hasText() {
			continue
		}
		if h.hasSynced() {
			if h.Duration != nil && math.Abs(*h.Duration-duration) <= durationSlack {
				return h
			}
			if synced == nil {
				synced = h
			}
		}
		if first == nil {
			first = h
		}
	}
	if synced != nil {
		return synced
	}
	return first
}

func fetchLyrics(title, artist, album string, duration float64) (*Lyrics, error) {
	var exact Lyrics
	found, err := getJSON(lyricsAPI+"/get", url.Values{
		"track_name": {title}, "artist_name": {artist}, "album_name": {album},
		"duration": {strconv.Itoa(int(math.Round(duration)))},
	}, &exact)
	if err != nil {
		return nil, err
	}
	// casamento exato só com texto simples não serve de cara: pode existir outra gravação sincronizada
	var plain *Lyrics
	if found && exact.hasText() {
		if exact.hasSynced() {
			return &exact, nil
		}
		plain = &exact
	}
	var hits []Lyrics
	if _, err := getJSON(lyricsAPI+"/search", url.Values{"track_name": {title}, "artist_name": {firstArtist(artist)}}, &hits); err != nil {
		return nil, err
	}
	best := bestLyrics(hits, duration)
	if best != nil && (best.hasSynced() || plain == nil) {
		return best, nil
	}
	return plain, nil
}

func (a *App) LyricsGet(title, artist, album string, duration float64) (*Lyrics, error) {
	key := fmt.Sprintf("%s\n%s\n%s\n%.0f", artist, title, album, duration)
	lyricsMu.Lock()
	hit, ok := lyricsCache[key]
	lyricsMu.Unlock()
	if ok {
		return hit, nil
	}
	result, err := fetchLyrics(title, artist, album, duration)
	if err != nil {
		return nil, err
	}
	if result != nil {
		result.Duration = nil // só serve pra escolher na busca
	}
	lyricsMu.Lock()
	defer lyricsMu.Unlock()
	if len(lyricsCache) >= lyricsCacheMax {
		clear(lyricsCache)
	}
	lyricsCache[key] = result
	return result, nil
}
