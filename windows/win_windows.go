package main

// Tudo que o Wails não alcança no Windows: estilo e posição da janela, mouse global, shell e COM.

import (
	"runtime"
	"sync"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	getCursorPos     = user32.NewProc("GetCursorPos")
	getAsyncKeyState = user32.NewProc("GetAsyncKeyState")
	getWindowLongPtr = user32.NewProc("GetWindowLongPtrW")
	setWindowLongPtr = user32.NewProc("SetWindowLongPtrW")
	setWindowPos     = user32.NewProc("SetWindowPos")
	setLayeredAttrs  = user32.NewProc("SetLayeredWindowAttributes")
)

const (
	gwlExStyle     = ^uintptr(19) // -20
	wsExTopmost    = 0x00000008
	wsExToolWindow = 0x00000080
	wsExAppWindow  = 0x00040000
	wsExLayered    = 0x00080000
	lwaAlpha       = 0x2
	hwndTopmost    = ^uintptr(0) // -1
	swpNoSize      = 0x0001
	swpNoMove      = 0x0002
	swpNoZOrder    = 0x0004
	swpNoActivate  = 0x0010
	vkLButton      = 0x01
)

// configureWindow tira a janela da barra de tarefas e do Alt+Tab e a deixa sempre acima.
func configureWindow(w unsafe.Pointer) {
	style, _, _ := getWindowLongPtr.Call(uintptr(w), gwlExStyle)
	setWindowLongPtr.Call(uintptr(w), gwlExStyle, style&^wsExAppWindow|wsExToolWindow)
	setWindowPos.Call(uintptr(w), hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
}

// placeWindow move em px físicos.
func placeWindow(w unsafe.Pointer, screen Rect, width, height float64) {
	x := screen.X + (screen.W-width)/2
	setWindowPos.Call(uintptr(w), 0, uintptr(int32(x)), uintptr(int32(screen.Y)), uintptr(int32(width)), uintptr(int32(height)),
		swpNoZOrder|swpNoActivate)
	// janela layered: SetWindowPos não atualiza a área que recebe cliques, só isto (o Wails faz o mesmo)
	if style, _, _ := getWindowLongPtr.Call(uintptr(w), gwlExStyle); style&wsExLayered != 0 {
		setLayeredAttrs.Call(uintptr(w), 0, 255, lwaAlpha)
	}
}

// keepTopmost só reafirma o topmost se ele foi perdido: reafirmar sempre jogaria a janela por cima do menu
// de contexto aberto sobre ela.
func keepTopmost(w unsafe.Pointer) {
	if style, _, _ := getWindowLongPtr.Call(uintptr(w), gwlExStyle); style&wsExTopmost == 0 {
		configureWindow(w)
	}
}

// targetScreen: "auto" e "main" são a principal; um nome desconectado cai pra principal também.
func targetScreen(app *application.App, display string) (Rect, float64, bool) {
	var chosen *application.Screen
	for i, s := range app.Screen.GetAll() {
		if screenLabel(s.Name, i) == display {
			chosen = s
			break
		}
		if s.IsPrimary {
			chosen = s
		}
	}
	if chosen == nil {
		return Rect{}, 0, false
	}
	b := chosen.PhysicalBounds
	return Rect{float64(b.X), float64(b.Y), float64(b.Width), float64(b.Height)}, float64(chosen.ScaleFactor), true
}

// mouseLocation em px físicos, no mesmo espaço de Rect.
func mouseLocation() (float64, float64) {
	var p struct{ X, Y int32 }
	if ok, _, _ := getCursorPos.Call(uintptr(unsafe.Pointer(&p))); ok == 0 {
		return -1e9, -1e9
	}
	return float64(p.X), float64(p.Y)
}

func leftButtonDown() bool {
	state, _, _ := getAsyncKeyState.Call(vkLButton)
	return state&0x8000 != 0
}

// shellOpen abre URL ou arquivo com o programa padrão, sem passar pelo cmd (nada é interpretado).
func shellOpen(target string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	file, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}

var comOnce sync.Once

// comInit sobe o COM multithreaded numa thread presa e que não morre: enquanto ela existe, as demais
// threads do processo (fora a da UI) participam do mesmo apartamento sem inicializar nada.
func comInit() {
	comOnce.Do(func() {
		ready := make(chan struct{})
		go func() {
			runtime.LockOSThread()
			// S_FALSE (já iniciado) serve do mesmo jeito
			_ = ole.RoInitialize(1)
			close(ready)
			select {}
		}()
		<-ready
	})
}
