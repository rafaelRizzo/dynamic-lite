package main

// Core Audio: captura loopback do equalizer e volume do Spotify no mixer.

import (
	"errors"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/moutend/go-wca/pkg/wca"
	"golang.org/x/sys/windows"
)

const (
	readEvery     = 10 * time.Millisecond
	idleReadEvery = 60 * time.Millisecond
	startTimeout  = 3 * time.Second
	// REFERENCE_TIME: 100 ms em ticks de 100 ns
	captureBuffer = wca.REFERENCE_TIME(1_000_000)
)

// activate chama IMMDevice::Activate direto: o wrapper da biblioteca passa o contexto por ponteiro.
func activate(device *wca.IMMDevice, iid *ole.GUID, out unsafe.Pointer) error {
	hr, _, _ := syscall.SyscallN(device.VTable().Activate, uintptr(unsafe.Pointer(device)), uintptr(unsafe.Pointer(iid)),
		uintptr(wca.CLSCTX_ALL), 0, uintptr(out))
	if hr != 0 {
		return ole.NewError(hr)
	}
	return nil
}

func defaultOutput() (*wca.IMMDevice, error) {
	comInit()
	var enumerator *wca.IMMDeviceEnumerator
	if err := wca.CoCreateInstance(wca.CLSID_MMDeviceEnumerator, 0, wca.CLSCTX_ALL, wca.IID_IMMDeviceEnumerator, &enumerator); err != nil {
		return nil, err
	}
	defer enumerator.Release()
	var device *wca.IMMDevice
	err := enumerator.GetDefaultAudioEndpoint(wca.ERender, wca.EConsole, &device)
	return device, err
}

type tap struct {
	quit, done chan struct{}
	bands      [4]atomic.Uint32
	heard      atomic.Bool
}

// startTap abre a captura numa thread própria: abrir o dispositivo pode demorar. nil se não der.
func startTap() *tap {
	t := &tap{quit: make(chan struct{}), done: make(chan struct{})}
	ready := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer close(t.done)
		t.capture(ready)
	}()
	select {
	case err := <-ready:
		if err == nil {
			return t
		}
	case <-time.After(startTimeout):
	}
	close(t.quit)
	return nil
}

func (t *tap) stop() {
	close(t.quit)
	<-t.done
}

// dead: a captura terminou sozinha (dispositivo trocado ou removido).
func (t *tap) dead() bool {
	select {
	case <-t.done:
		return true
	default:
		return false
	}
}

// levels devolve as barras atuais e se houve som desde a última leitura.
func (t *tap) levels() (bands [4]float32, heard bool) {
	for i := range bands {
		bands[i] = float32From(t.bands[i].Load())
	}
	return bands, t.heard.Swap(false)
}

func (t *tap) capture(ready chan<- error) {
	fail := func(err error) { ready <- err }
	device, err := defaultOutput()
	if err != nil {
		fail(err)
		return
	}
	defer device.Release()
	var client *wca.IAudioClient
	if err := activate(device, wca.IID_IAudioClient, unsafe.Pointer(&client)); err != nil {
		fail(err)
		return
	}
	defer client.Release()
	var format *wca.WAVEFORMATEX
	if err := client.GetMixFormat(&format); err != nil {
		fail(err)
		return
	}
	defer ole.CoTaskMemFree(uintptr(unsafe.Pointer(format)))
	rate, channels, bits := int(format.NSamplesPerSec), int(format.NChannels), int(format.WBitsPerSample)
	// o mix compartilhado é float de 32 bits; 16 bits é PCM
	if channels == 0 || (bits != 32 && bits != 16) {
		fail(errors.New("formato de áudio não suportado"))
		return
	}
	if err := client.Initialize(wca.AUDCLNT_SHAREMODE_SHARED, wca.AUDCLNT_STREAMFLAGS_LOOPBACK, captureBuffer, 0, format, nil); err != nil {
		fail(err)
		return
	}
	var reader *wca.IAudioCaptureClient
	if err := client.GetService(wca.IID_IAudioCaptureClient, &reader); err != nil {
		fail(err)
		return
	}
	defer reader.Release()
	if err := client.Start(); err != nil {
		fail(err)
		return
	}
	defer client.Stop()
	ready <- nil

	a := newAnalyzer(float64(rate))
	mono := make([]float32, 0, rate/20)
	// 10 ms de silêncio, pra os envelopes caírem quando o loopback para de entregar pacotes
	quiet := make([]float32, rate/100)
	feed := func(block []float32) {
		bands, heard := a.process(block)
		for i, b := range bands {
			t.bands[i].Store(float32Bits(b))
		}
		if heard {
			t.heard.Store(true)
		}
	}
	for wait := readEvery; ; {
		select {
		case <-t.quit:
			return
		case <-time.After(wait):
		}
		got := false
		for {
			var packet uint32
			if reader.GetNextPacketSize(&packet) != nil {
				return
			}
			if packet == 0 {
				break
			}
			var data *byte
			var frames, flags uint32
			if reader.GetBuffer(&data, &frames, &flags, nil, nil) != nil {
				return
			}
			if flags&wca.AUDCLNT_BUFFERFLAGS_SILENT != 0 || data == nil {
				mono = append(mono[:0], make([]float32, frames)...)
			} else {
				mono = mixDown(mono[:0], unsafe.Slice(data, int(frames)*channels*bits/8), channels, bits)
			}
			feed(mono)
			if reader.ReleaseBuffer(frames) != nil {
				return
			}
			got = true
		}
		if !got && !a.settled() {
			feed(quiet)
		}
		wait = readEvery
		if a.settled() {
			wait = idleReadEvery
		}
	}
}

// sessionID chama o método direto: o wrapper da biblioteca lê o ponteiro mesmo quando a chamada falha e
// derrubaria o app (ex.: fone desconectado no meio da listagem).
func sessionID(control *wca.IAudioSessionControl2) string {
	var raw *uint16
	hr, _, _ := syscall.SyscallN(control.VTable().GetSessionIdentifier, uintptr(unsafe.Pointer(control)), uintptr(unsafe.Pointer(&raw)))
	if hr != 0 || raw == nil {
		return ""
	}
	defer ole.CoTaskMemFree(uintptr(unsafe.Pointer(raw)))
	return windows.UTF16PtrToString(raw)
}

// spotifySessions são os controles de volume do Spotify (uma sessão por processo que toca).
func spotifySessions() (found []*wca.ISimpleAudioVolume) {
	device, err := defaultOutput()
	if err != nil {
		return nil
	}
	defer device.Release()
	var manager *wca.IAudioSessionManager2
	if activate(device, wca.IID_IAudioSessionManager2, unsafe.Pointer(&manager)) != nil {
		return nil
	}
	defer manager.Release()
	var list *wca.IAudioSessionEnumerator
	if manager.GetSessionEnumerator(&list) != nil {
		return nil
	}
	defer list.Release()
	var n int
	if list.GetCount(&n) != nil {
		return nil
	}
	for i := range int(int32(n)) {
		var control *wca.IAudioSessionControl
		if list.GetSession(i, &control) != nil {
			continue
		}
		var control2 *wca.IAudioSessionControl2
		if control.PutQueryInterface(wca.IID_IAudioSessionControl2, &control2) == nil {
			if strings.Contains(strings.ToLower(sessionID(control2)), "spotify.exe") {
				var volume *wca.ISimpleAudioVolume
				if control.PutQueryInterface(wca.IID_ISimpleAudioVolume, &volume) == nil {
					found = append(found, volume)
				}
			}
			control2.Release()
		}
		control.Release()
	}
	return found
}

// spotifyVolume: 0-100; 0 se não há sessão de áudio.
func spotifyVolume() int {
	level := float32(0)
	for i, v := range spotifySessions() {
		if i == 0 {
			_ = v.GetMasterVolume(&level)
		}
		v.Release()
	}
	return int(min(max(level, 0), 1)*100 + 0.5)
}

func setSpotifyVolume(percent int) error {
	var errs []error
	for _, v := range spotifySessions() {
		errs = append(errs, v.SetMasterVolume(float32(percent)/100, nil))
		v.Release()
	}
	return errors.Join(errs...)
}
