package main

// WinRT: Global System Media Transport Controls.

import (
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/saltosystems/winrt-go/windows/foundation"
	"github.com/saltosystems/winrt-go/windows/media"
	"github.com/saltosystems/winrt-go/windows/media/control"
	"golang.org/x/sys/windows"
)

type session = control.GlobalSystemMediaTransportControlsSession

const (
	// maior capa aceita: acima disso é lixo, não arte de álbum
	maxArtBytes = 4 << 20
	// depois de uma falha, só se pede um Manager novo passado este tempo
	managerRetry = 30 * time.Second
	asyncTimeout = 3 * time.Second
	// TimeSpan e DateTime do WinRT: ticks de 100 ns, DateTime desde 1601
	ticksPerSecond = 10_000_000.0
	epochGapSecs   = 11_644_473_600
)

// await espera a operação consultando o estado, sem registrar callback.
func await(op *foundation.IAsyncOperation) error {
	unknown, err := op.QueryInterface(ole.NewGUID(foundation.GUIDIAsyncInfo))
	if err != nil {
		return err
	}
	info := (*foundation.IAsyncInfo)(unsafe.Pointer(unknown))
	defer info.Release()
	for deadline := time.Now().Add(asyncTimeout); ; time.Sleep(2 * time.Millisecond) {
		status, err := info.GetStatus()
		switch {
		case err != nil:
			return err
		case status == foundation.AsyncStatusCompleted:
			return nil
		case status != foundation.AsyncStatusStarted:
			return errors.New("operação do Windows falhou")
		case time.Now().After(deadline):
			_ = info.Cancel()
			return errors.New("o Windows não respondeu")
		}
	}
}

func result(op *foundation.IAsyncOperation, err error) (unsafe.Pointer, error) {
	if err != nil {
		return nil, err
	}
	defer op.Release()
	if err := await(op); err != nil {
		return nil, err
	}
	return op.GetResults()
}

// refValue lê um IReference<T> pra dentro de out; false se vazio. O GetValue da biblioteca devolve o valor
// dentro de um ponteiro, o que o coletor de lixo do Go não aceita.
func refValue(ref *foundation.IReference, err error, out unsafe.Pointer) bool {
	if err != nil || ref == nil {
		return false
	}
	defer ref.Release()
	hr, _, _ := syscall.SyscallN(ref.VTable().GetValue, uintptr(unsafe.Pointer(ref)), uintptr(out))
	return hr == 0
}

var shared struct {
	sync.Mutex
	manager     *control.GlobalSystemMediaTransportControlsSessionManager
	requestedAt time.Time
}

// manager do processo: pedido uma vez e reaproveitado. Cada RequestAsync deixa um registro no serviço de
// sessões do Windows que nunca é liberado; um por leitura acumulava milhares e queimava CPU.
func manager() (*control.GlobalSystemMediaTransportControlsSessionManager, error) {
	comInit()
	shared.Lock()
	defer shared.Unlock()
	if shared.manager != nil {
		return shared.manager, nil
	}
	if time.Since(shared.requestedAt) < managerRetry {
		return nil, errors.New("sessões de mídia indisponíveis")
	}
	shared.requestedAt = time.Now()
	p, err := result(control.GlobalSystemMediaTransportControlsSessionManagerRequestAsync())
	if err != nil {
		return nil, err
	}
	shared.manager = (*control.GlobalSystemMediaTransportControlsSessionManager)(p)
	return shared.manager, nil
}

// findSession devolve a primeira sessão aceita por match; o chamador dá Release.
func findSession(match func(*session, string) bool) (*session, string) {
	m, err := manager()
	if err != nil {
		return nil, ""
	}
	list, err := m.GetSessions()
	if err != nil {
		// serviço reiniciado: o próximo manager() pede outro, respeitando o intervalo
		shared.Lock()
		shared.manager = nil
		shared.Unlock()
		return nil, ""
	}
	defer list.Release()
	n, _ := list.GetSize()
	for i := range n {
		p, err := list.GetAt(i)
		if err != nil || p == nil {
			continue
		}
		s := (*session)(p)
		id, _ := s.GetSourceAppUserModelId()
		if match(s, id) {
			return s, id
		}
		s.Release()
	}
	return nil, ""
}

func isSpotify(id string) bool { return strings.Contains(strings.ToLower(id), "spotify") }

func spotifySession() *session {
	s, _ := findSession(func(_ *session, id string) bool { return isSpotify(id) })
	return s
}

func playbackStatus(s *session) string {
	info, err := s.GetPlaybackInfo()
	if err != nil {
		return "stopped"
	}
	defer info.Release()
	switch status, _ := info.GetPlaybackStatus(); status {
	case control.GlobalSystemMediaTransportControlsSessionPlaybackStatusPlaying:
		return "playing"
	case control.GlobalSystemMediaTransportControlsSessionPlaybackStatusPaused:
		return "paused"
	}
	return "stopped"
}

func properties(s *session) (*control.GlobalSystemMediaTransportControlsSessionMediaProperties, error) {
	p, err := result(s.TryGetMediaPropertiesAsync())
	if err != nil {
		return nil, err
	}
	return (*control.GlobalSystemMediaTransportControlsSessionMediaProperties)(p), nil
}

var (
	createStream = windows.NewLazySystemDLL("shcore.dll").NewProc("CreateStreamOverRandomAccessStream")
	iidIStream   = ole.NewGUID("0000000c-0000-0000-c000-000000000046")
)

// comStream é o IStream clássico, lido como io.Reader.
type comStream struct {
	vtbl *struct{ queryInterface, addRef, release, read uintptr }
}

func (s *comStream) Read(b []byte) (int, error) {
	var n uint32
	hr, _, _ := syscall.SyscallN(s.vtbl.read, uintptr(unsafe.Pointer(s)), uintptr(unsafe.Pointer(&b[0])),
		uintptr(len(b)), uintptr(unsafe.Pointer(&n)))
	if int32(hr) < 0 {
		return 0, errors.New("falha lendo a capa")
	}
	if n == 0 {
		return 0, io.EOF
	}
	return int(n), nil
}

// thumbnail devolve a capa como data: URL (o CSP aceita); "" se não houver.
func thumbnail(props *control.GlobalSystemMediaTransportControlsSessionMediaProperties) string {
	ref, err := props.GetThumbnail()
	if err != nil || ref == nil {
		return ""
	}
	defer ref.Release()
	random, err := result(ref.OpenReadAsync())
	if err != nil || random == nil {
		return ""
	}
	defer (*ole.IUnknown)(random).Release()
	var stream *comStream
	if hr, _, _ := createStream.Call(uintptr(random), uintptr(unsafe.Pointer(iidIStream)), uintptr(unsafe.Pointer(&stream))); hr != 0 {
		return ""
	}
	defer syscall.SyscallN(stream.vtbl.release, uintptr(unsafe.Pointer(stream)))
	raw, err := io.ReadAll(io.LimitReader(stream, maxArtBytes+1))
	if err != nil || len(raw) == 0 || len(raw) > maxArtBytes {
		return ""
	}
	return "data:" + http.DetectContentType(raw) + ";base64," + base64.StdEncoding.EncodeToString(raw)
}

var spotifyArt artCache

func readSpotify() PlayerState {
	s := spotifySession()
	if s == nil {
		return idleState("closed")
	}
	defer s.Release()
	props, err := properties(s)
	if err != nil {
		return idleState("stopped")
	}
	defer props.Release()
	title, _ := props.GetTitle()
	if title == "" {
		return idleState("stopped")
	}
	artist, _ := props.GetArtist()
	album, _ := props.GetAlbumTitle()

	id := trackID(title, artist, album)
	if spotifyArt.key != id || spotifyArt.url == "" {
		spotifyArt = artCache{id, thumbnail(props)}
	}
	state := idleState(playbackStatus(s))
	state.Volume = spotifyVolume()
	track := &Track{ID: id, Name: title, Artist: artist, Album: album, ArtworkURL: spotifyArt.url}
	state.Track = track

	if t, err := s.GetTimelineProperties(); err == nil {
		defer t.Release()
		start, _ := t.GetStartTime()
		end, _ := t.GetEndTime()
		position, _ := t.GetPosition()
		track.Duration = float64(max(end.Duration-start.Duration, 0)) / ticksPerSecond
		state.Position = float64(max(position.Duration-start.Duration, 0)) / ticksPerSecond
		if updated, err := t.GetLastUpdatedTime(); err == nil && state.Status == "playing" {
			// a posição é a da última atualização: avança até agora
			now := (time.Now().UnixNano() / 100) + epochGapSecs*int64(ticksPerSecond)
			state.Position += float64(max(now-updated.UniversalTime, 0)) / ticksPerSecond
		}
		if track.Duration > 0 {
			state.Position = min(state.Position, track.Duration)
		}
	}
	if info, err := s.GetPlaybackInfo(); err == nil {
		defer info.Release()
		var shuffle bool
		ref, err := info.GetIsShuffleActive()
		state.Shuffle = refValue(ref, err, unsafe.Pointer(&shuffle)) && shuffle
		var mode media.MediaPlaybackAutoRepeatMode
		if ref, err := info.GetAutoRepeatMode(); refValue(ref, err, unsafe.Pointer(&mode)) {
			switch mode {
			case media.MediaPlaybackAutoRepeatModeTrack:
				state.Repeat = "track"
			case media.MediaPlaybackAutoRepeatModeList:
				state.Repeat = "context"
			}
		}
	}
	return state
}

// command manda um pedido à sessão do Spotify, se houver.
func command(f func(*session) (*foundation.IAsyncOperation, error)) error {
	s := spotifySession()
	if s == nil {
		return nil
	}
	defer s.Release()
	op, err := f(s)
	if err != nil {
		return err
	}
	defer op.Release()
	return await(op)
}

func spotifyControl(action string) error {
	return command(func(s *session) (*foundation.IAsyncOperation, error) {
		switch action {
		case "next":
			return s.TrySkipNextAsync()
		case "previous":
			return s.TrySkipPreviousAsync()
		}
		return s.TryTogglePlayPauseAsync()
	})
}

func spotifySeek(seconds float64) error {
	return command(func(s *session) (*foundation.IAsyncOperation, error) {
		return s.TryChangePlaybackPositionAsync(int64(seconds * ticksPerSecond))
	})
}

func spotifyShuffle(on bool) error {
	return command(func(s *session) (*foundation.IAsyncOperation, error) { return s.TryChangeShuffleActiveAsync(on) })
}

func spotifyRepeat(mode string) error {
	value := map[string]media.MediaPlaybackAutoRepeatMode{
		"off":     media.MediaPlaybackAutoRepeatModeNone,
		"track":   media.MediaPlaybackAutoRepeatModeTrack,
		"context": media.MediaPlaybackAutoRepeatModeList,
	}[mode]
	return command(func(s *session) (*foundation.IAsyncOperation, error) { return s.TryChangeAutoRepeatModeAsync(value) })
}

// readMedia: a primeira sessão tocando que não seja o Spotify (ele tem a própria Activity).
func readMedia(art *artCache) *SystemMedia {
	s, id := findSession(func(s *session, id string) bool { return !isSpotify(id) && playbackStatus(s) == "playing" })
	if s == nil {
		return nil
	}
	defer s.Release()
	out := &SystemMedia{App: appLabel(id)}
	props, err := properties(s)
	if err != nil {
		return out
	}
	defer props.Release()
	title, _ := props.GetTitle()
	artist, _ := props.GetArtist()
	out.Title, out.Site = optional(title), optional(artist)
	if key := out.App + "\n" + title + "\n" + artist; art.key != key || art.url == "" {
		*art = artCache{key, thumbnail(props)}
	}
	out.ArtworkURL = optional(art.url)
	return out
}
