//go:build !windows

// Só pra `go test` rodar a lógica portátil fora do Windows. Nada disto vai pro app.
package main

import (
	"errors"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

var errWindowsOnly = errors.New("só no Windows")

func configureWindow(unsafe.Pointer)                              {}
func placeWindow(unsafe.Pointer, Rect, float64, float64)          {}
func keepTopmost(unsafe.Pointer)                                  {}
func targetScreen(*application.App, string) (Rect, float64, bool) { return Rect{}, 0, false }
func mouseLocation() (float64, float64)                           { return 0, 0 }
func leftButtonDown() bool                                        { return false }
func shellOpen(string) error                                      { return errWindowsOnly }
func reveal(string) error                                         { return errWindowsOnly }
func readClipboard() ([]string, []byte)                           { return nil, nil }
func clipboardCount() int64                                       { return 0 }
func clipboardContent() (string, []byte, bool)                    { return "", nil, false }
func encodeMP3(pcm, int) ([]byte, error)                          { return nil, errWindowsOnly }
func decodeSystem(string) (pcm, error)                            { return pcm{}, errWindowsOnly }
func setClipboardPNG([]byte) int64                                { return -1 }
func playWav([]byte)                                              {}
func readSpotify() PlayerState                                    { return idleState("closed") }
func readMedia(*artCache) *SystemMedia                            { return nil }
func spotifyControl(string) error                                 { return errWindowsOnly }
func spotifySeek(float64) error                                   { return errWindowsOnly }
func spotifyShuffle(bool) error                                   { return errWindowsOnly }
func spotifyRepeat(string) error                                  { return errWindowsOnly }
func setSpotifyVolume(int) error                                  { return errWindowsOnly }
func pairedClassic() []btNode                                     { return nil }
func presentNodes() []btNode                                      { return nil }

type tap struct{}

func startTap() *tap                    { return nil }
func (*tap) stop()                      {}
func (*tap) dead() bool                 { return false }
func (*tap) levels() ([4]float32, bool) { return [4]float32{}, false }
