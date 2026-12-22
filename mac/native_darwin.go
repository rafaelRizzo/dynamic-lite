package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -lsqlite3 -framework Cocoa -framework WebKit -framework EventKit -framework CoreLocation -framework QuartzCore
#include <stdlib.h>
#include "native_darwin.h"
*/
import "C"

import (
	"strings"
	"unsafe"
)

// Funções de janela e tela: chamar só na main thread (application.InvokeSync).

func configureWindow(w unsafe.Pointer) { C.dlConfigureWindow(w) }

func setSpacesBehavior(w unsafe.Pointer, allSpaces, hideInMissionControl bool) {
	C.dlSetSpacesBehavior(w, C.bool(allSpaces), C.bool(hideInMissionControl))
}

func placeWindow(w unsafe.Pointer, screen Rect, width, height float64) {
	C.dlPlaceWindow(w, C.double(screen.X+(screen.W-width)/2), C.double(screen.Y+screen.H-height), C.double(width), C.double(height))
}

func targetScreen(display string) (Rect, Notch, bool) {
	name := C.CString(display)
	defer C.free(unsafe.Pointer(name))
	g := C.dlTargetScreen(name)
	return Rect{float64(g.x), float64(g.y), float64(g.w), float64(g.h)},
		Notch{Width: float64(g.notchW), Height: float64(g.notchH), HasNotch: bool(g.hasNotch)},
		bool(g.ok)
}

func screenNames() []string {
	raw := C.dlScreenNames()
	defer C.free(unsafe.Pointer(raw))
	return strings.Split(C.GoString(raw), "\n")
}

type IslandShape struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Radius float64 `json:"radius"`
	Ear    float64 `json:"ear"`
}

func (s IslandShape) c() C.IslandShape {
	return C.IslandShape{C.double(s.Width), C.double(s.Height), C.double(s.Radius), C.double(s.Ear)}
}

func glassSupported() bool { return bool(C.dlGlassSupported()) }

func setGlass(w unsafe.Pointer, target *IslandShape, rest IslandShape) {
	var shape *C.IslandShape
	if target != nil {
		s := target.c()
		shape = &s
	}
	C.dlSetGlass(w, shape, rest.c())
}

func haptic()      { C.dlHaptic() }
func activateApp() { C.dlActivateApp() }

// Seguras em qualquer thread.

func mouseLocation() (float64, float64) {
	var x, y C.double
	C.dlMouseLocation(&x, &y)
	return float64(x), float64(y)
}

func leftButtonDown() bool { return bool(C.dlLeftButtonDown()) }

func isAppRunning(bundleID string) bool {
	id := C.CString(bundleID)
	defer C.free(unsafe.Pointer(id))
	return bool(C.dlIsAppRunning(id))
}

var screenChanged, spotifyChanged func()

// onSystemChanges avisa troca de tela e de faixa. Chamar uma vez: os callbacks são gravados antes dos observadores.
func onSystemChanges(screen, spotify func()) {
	screenChanged, spotifyChanged = screen, spotify
	C.dlObserve()
}
