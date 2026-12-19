package main

// Now Playing do Spotify pela sessão de mídia do Windows (a mesma do overlay de mídia do sistema).
// O volume vem do mixer de áudio: o Spotify não expõe o dele por fora.

import (
	"fmt"
	"hash/fnv"
	"sync"
	"time"
)

type Track struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Artist     string  `json:"artist"`
	Album      string  `json:"album"`
	ArtworkURL string  `json:"artworkUrl"`
	Duration   float64 `json:"duration"` // segundos
}

type PlayerState struct {
	Status   string  `json:"status"` // closed, stopped, playing, paused
	Track    *Track  `json:"track"`
	Position float64 `json:"position"` // segundos, no momento da leitura
	Volume   int     `json:"volume"`
	Shuffle  bool    `json:"shuffle"`
	Repeat   string  `json:"repeat"` // off, context, track
}

func idleState(status string) PlayerState { return PlayerState{Status: status, Repeat: "off"} }

func (s PlayerState) equal(o PlayerState) bool {
	a, b := s.Track, o.Track
	s.Track, o.Track = nil, nil
	return s == o && (a == b || a != nil && b != nil && *a == *b)
}

// trackID: o Windows não expõe o id da faixa; um hash dos metadados serve pra notar a troca.
func trackID(title, artist, album string) string {
	h := fnv.New64a()
	fmt.Fprintf(h, "%s\x00%s\x00%s", title, artist, album)
	return fmt.Sprintf("%016x", h.Sum64())
}

type spotify struct {
	wake chan struct{}

	mu   sync.Mutex
	last PlayerState
}

func newSpotify() *spotify {
	return &spotify{wake: make(chan struct{}, 1), last: idleState("closed")}
}

// wakeUp força uma leitura imediata no watcher.
func (s *spotify) wakeUp() {
	select {
	case s.wake <- struct{}{}:
	default: // já há uma leitura pendente
	}
}

func (s *spotify) state() PlayerState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last
}

// shortcut: polling em vez dos eventos do WinRT; assinar os eventos se os 2s de atraso incomodarem.
func (s *spotify) watch(changed func(PlayerState)) {
	for {
		state := readSpotify()
		s.mu.Lock()
		dirty := !s.last.equal(state)
		s.last = state
		s.mu.Unlock()
		if dirty {
			changed(state)
		}
		interval := 3 * time.Second
		if state.Status == "playing" {
			interval = 2 * time.Second
		}
		select {
		case <-s.wake:
			// a sessão às vezes ainda não refletiu o comando
			time.Sleep(150 * time.Millisecond)
		case <-time.After(interval):
		}
	}
}

func (s *spotify) run(command func() error) error {
	err := command()
	s.wakeUp()
	return err
}

func (a *App) SpotifyState() PlayerState { return a.spotify.state() }

func (a *App) SpotifyControl(action string) error {
	if action != "playpause" && action != "next" && action != "previous" {
		return fmt.Errorf("ação desconhecida: %s", action)
	}
	return a.spotify.run(func() error { return spotifyControl(action) })
}

func (a *App) SpotifySeek(position float64) error {
	return a.spotify.run(func() error { return spotifySeek(max(position, 0)) })
}

func (a *App) SpotifyVolume(volume int) error {
	return a.spotify.run(func() error { return setSpotifyVolume(min(max(volume, 0), 100)) })
}

func (a *App) SpotifyShuffle(enabled bool) error {
	return a.spotify.run(func() error { return spotifyShuffle(enabled) })
}

func (a *App) SpotifyRepeat(mode string) error {
	if mode != "off" && mode != "context" && mode != "track" {
		return fmt.Errorf("modo desconhecido: %s", mode)
	}
	return a.spotify.run(func() error { return spotifyRepeat(mode) })
}

// SpotifyOpen traz o Spotify pra frente. O id do frontend é só um hash, então abre o app, sem argumento.
func (a *App) SpotifyOpen(_ string) error { return shellOpen("spotify:") }
