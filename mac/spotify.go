package main

import (
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Now Playing do Spotify via AppleScript (ADR 0002).

const spotifyBundleID = "com.spotify.client"

const readScript = `
tell application "Spotify"
  set s to player state as string
  if s is "stopped" then return "stopped"
  set t to current track
  set n to linefeed
  return s & n & (id of t) & n & (name of t) & n & (artist of t) & n & (album of t) & n & (artwork url of t) & n & ((duration of t) as integer) & n & ((player position * 1000) as integer) & n & sound volume & n & shuffling & n & repeating
end tell
`

const (
	// quanto antes do fim da faixa o "repetir faixa" volta pro começo
	repeatOneLead = 0.8
	// faixa trocou com a anterior a menos disso do fim: foi fim natural, não pulo manual
	naturalEndWindow = 5.0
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
	// "track" é emulado pelo app; o Spotify só tem repetir liga/desliga
	Repeat string `json:"repeat"`
}

func idleState(status string) PlayerState { return PlayerState{Status: status, Repeat: "off"} }

func (s PlayerState) equal(o PlayerState) bool {
	a, b := s.Track, o.Track
	s.Track, o.Track = nil, nil
	return s == o && (a == b || a != nil && b != nil && *a == *b)
}

type spotify struct {
	wake chan struct{}

	mu          sync.Mutex
	last        PlayerState
	repeatTrack string // id da faixa em "repetir faixa", se ativo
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

func (s *spotify) repeating() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.repeatTrack
}

func (s *spotify) setRepeating(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.repeatTrack = id
}

func (s *spotify) state() PlayerState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last
}

func osascript(script string) (string, error) {
	out, err := exec.Command("osascript", "-e", script).Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return "", errors.New(strings.TrimSpace(string(exit.Stderr)))
		}
		return "", err
	}
	return strings.TrimRight(string(out), "\r\n"), nil
}

func parseState(raw string) PlayerState {
	f := strings.Split(raw, "\n")
	if len(f) < 11 || (f[0] != "playing" && f[0] != "paused") {
		return idleState("stopped")
	}
	number := func(v string) float64 {
		n, _ := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return n
	}
	repeat := "off"
	if strings.TrimSpace(f[10]) == "true" {
		repeat = "context"
	}
	return PlayerState{
		Status:   f[0],
		Track:    &Track{ID: f[1], Name: f[2], Artist: f[3], Album: f[4], ArtworkURL: f[5], Duration: number(f[6]) / 1000},
		Position: number(f[7]) / 1000,
		Volume:   int(min(max(number(f[8]), 0), 100)),
		Shuffle:  strings.TrimSpace(f[9]) == "true",
		Repeat:   repeat,
	}
}

func readState() PlayerState {
	// checa antes: `tell application` abriria o Spotify se estivesse fechado
	if !isAppRunning(spotifyBundleID) {
		return idleState("closed")
	}
	raw, err := osascript(readScript)
	if err != nil {
		return idleState("stopped")
	}
	return parseState(raw)
}

// repeatOne emula "repetir faixa": volta pro começo perto do fim; se o Spotify avançou mesmo assim, volta pra faixa;
// se o usuário pulou de faixa, vira "repetir tudo" (como o próprio Spotify faz).
func (s *spotify) repeatOne(id string, state, prev PlayerState, prevAt time.Time) PlayerState {
	if state.Track == nil {
		return state
	}
	if state.Track.ID == id {
		if state.Status == "playing" && state.Track.Duration-state.Position <= repeatOneLead {
			_, _ = osascript(`tell application "Spotify" to set player position to 0`)
			return readState()
		}
		return state
	}
	if t := prev.Track; t != nil && t.ID == id {
		elapsed := 0.0
		if prev.Status == "playing" {
			elapsed = time.Since(prevAt).Seconds()
		}
		if t.Duration-(prev.Position+elapsed) < naturalEndWindow {
			// no começo da faixa nova, "previous track" volta pra anterior (a repetida)
			_, _ = osascript(`tell application "Spotify" to previous track`)
			time.Sleep(150 * time.Millisecond)
			return readState()
		}
	}
	s.setRepeating("")
	return state
}

// watch lê o estado quando acordado (notificação do Spotify ou comando) ou num polling lento de segurança.
func (s *spotify) watch(changed func(PlayerState)) {
	var prev PlayerState
	var prevAt time.Time
	for {
		state := readState()
		if id := s.repeating(); id != "" {
			state = s.repeatOne(id, state, prev, prevAt)
		}
		if s.repeating() != "" {
			state.Repeat = "track"
		}

		interval := 4 * time.Second
		switch state.Status {
		case "playing":
			interval = 3 * time.Second
		case "closed":
			interval = 5 * time.Second
		}
		// repetindo faixa: acorda a tempo de voltar pro começo antes do fim
		if state.Repeat == "track" && state.Status == "playing" && state.Track != nil {
			lead := max(state.Track.Duration-state.Position-repeatOneLead, 0.15)
			interval = min(interval, time.Duration(lead*float64(time.Second)))
		}

		s.mu.Lock()
		dirty := !s.last.equal(state)
		s.last = state
		s.mu.Unlock()
		if dirty {
			changed(state)
		}
		prev, prevAt = state, time.Now()

		select {
		case <-s.wake:
			// o Spotify às vezes ainda não atualizou a posição no instante da notificação
			time.Sleep(120 * time.Millisecond)
			select {
			case <-s.wake:
			default:
			}
		case <-time.After(interval):
		}
	}
}

// run manda um comando ao Spotify, se ele estiver aberto, e relê o estado.
func (s *spotify) run(command string) error {
	if !isAppRunning(spotifyBundleID) {
		return nil
	}
	if _, err := osascript(`tell application "Spotify" to ` + command); err != nil {
		return err
	}
	s.wakeUp()
	return nil
}

func (a *App) SpotifyState() PlayerState { return a.spotify.state() }

func (a *App) SpotifyControl(action string) error {
	verb, ok := map[string]string{"playpause": "playpause", "next": "next track", "previous": "previous track"}[action]
	if !ok {
		return fmt.Errorf("ação desconhecida: %s", action)
	}
	// pular de faixa sai do "repetir faixa" (vira "repetir tudo"), como no Spotify
	if action != "playpause" {
		a.spotify.setRepeating("")
	}
	return a.spotify.run(verb)
}

func (a *App) SpotifySeek(position float64) error {
	return a.spotify.run(fmt.Sprintf("set player position to %.3f", max(position, 0)))
}

func (a *App) SpotifyVolume(volume int) error {
	return a.spotify.run(fmt.Sprintf("set sound volume to %d", min(max(volume, 0), 100)))
}

func (a *App) SpotifyShuffle(enabled bool) error {
	return a.spotify.run(fmt.Sprintf("set shuffling to %t", enabled))
}

func (a *App) SpotifyRepeat(mode string) error {
	if mode != "off" && mode != "context" && mode != "track" {
		return fmt.Errorf("modo desconhecido: %s", mode)
	}
	id := ""
	if t := a.spotify.state().Track; mode == "track" && t != nil {
		id = t.ID
	}
	a.spotify.setRepeating(id)
	// no "repetir faixa" o Spotify fica em "repetir tudo": se a emulação falhar, ao menos não para
	return a.spotify.run(fmt.Sprintf("set repeating to %t", mode != "off"))
}

// só URIs de faixa: o comando não pode virar um "open" genérico
var trackURI = regexp.MustCompile(`^spotify:track:[A-Za-z0-9]+$`)

// SpotifyOpen traz o Spotify pra frente mostrando a faixa, sem interromper a reprodução.
func (a *App) SpotifyOpen(uri string) error {
	if !trackURI.MatchString(uri) {
		return fmt.Errorf("URI inválida: %s", uri)
	}
	return exec.Command("open", uri).Run()
}
