package main

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var playSoundW = windows.NewLazySystemDLL("winmm.dll").NewProc("PlaySoundW")

// playWav toca da memória e só volta no fim (SND_SYNC): o buffer precisa viver até lá.
func playWav(wav []byte) {
	const sndNoDefault, sndMemory = 0x2, 0x4
	if len(wav) > 0 {
		playSoundW.Call(uintptr(unsafe.Pointer(&wav[0])), 0, sndMemory|sndNoDefault)
		runtime.KeepAlive(wav)
	}
}
