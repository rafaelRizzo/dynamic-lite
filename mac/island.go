package main

import (
	"errors"
	"os/exec"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	hoverPoll = 16 * time.Millisecond
	// ritmo com o mouse parado há hoverRestAfter fora da Island
	hoverPollIdle  = 80 * time.Millisecond
	hoverRestAfter = 600 * time.Millisecond
)

// App é o serviço exposto ao frontend (`main.App.*` em native.ts).
type App struct {
	app     *application.App
	window  *application.WebviewWindow
	tray    *application.SystemTray
	spotify *spotify
	sched   *scheduler
	eq      *equalizer
	media   mediaState
	updates updates
	// menus (menu bar e clique direito) e o item de atualização de cada um
	menus       []*application.Menu
	updateItems []*application.MenuItem

	mu       sync.Mutex // protege layout e settings
	layout   layout
	settings Settings
	clip     clipboardHistory
}

// start roda uma vez, quando a janela da Island já existe.
func (a *App) start() {
	application.InvokeSync(func() { configureWindow(a.window.NativeWindow()) })
	a.applySpaces()
	a.window.Show()
	a.reposition() // depois do Show, que pode mover a janela
	a.applyTray()

	onSystemChanges(a.reposition, a.spotify.wakeUp)
	go a.trackHover()
	go a.runScheduler()
	go a.spotify.watch(func(s PlayerState) {
		a.eq.setPlaying(s.Status == "playing")
		a.app.Event.Emit("spotify://state", s)
	})

	emit := func(event string, data any) { a.app.Event.Emit(event, data) }
	go a.eq.run(func() bool { return a.currentSettings().SystemAudio },
		func() int { return a.currentSettings().EqualizerFps }, emit)
	go a.media.watch(a.eq.audible.Load, emit)
	go a.runUpdateChecker()
	go a.watchClipboard()
	go a.watchNotifications()

}

func (a *App) currentSettings() Settings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings
}

// reposition recalcula Target Screen/Notch e reposiciona a janela.
func (a *App) reposition() {
	display := a.currentSettings().Display
	var changed bool
	var notch Notch
	application.InvokeSync(func() {
		screen, n, ok := targetScreen(display)
		if !ok {
			return
		}
		placeWindow(a.window.NativeWindow(), screen, windowWidth, windowHeight)

		a.mu.Lock()
		defer a.mu.Unlock()
		changed, notch = a.layout.notch != n, n
		a.layout.screen, a.layout.notch = screen, n
		if a.layout.islandW == 0 && a.layout.islandH == 0 {
			a.layout.islandW, a.layout.islandH = n.Width, n.Height
		}
	})
	if changed {
		a.app.Event.Emit("island://notch", notch)
	}
}

func (a *App) applySpaces() {
	s := a.currentSettings()
	application.InvokeSync(func() {
		setSpacesBehavior(a.window.NativeWindow(), s.AllSpaces, s.HideInMissionControl)
	})
}

func (a *App) applyTray() {
	if a.currentSettings().ShowMenuBarIcon {
		a.tray.Show()
	} else {
		a.tray.Hide()
	}
}

// trackHover liga o click-through fora da Hit Region e avisa o hover ao frontend (ADR 0003).
func (a *App) trackHover() {
	inside, lastX, lastY, lastMove := false, -1.0, -1.0, time.Now()
	for {
		if !inside && time.Since(lastMove) > hoverRestAfter {
			time.Sleep(hoverPollIdle)
		} else {
			time.Sleep(hoverPoll)
		}
		x, y := mouseLocation()
		if x != lastX || y != lastY {
			lastX, lastY, lastMove = x, y, time.Now()
		}
		a.mu.Lock()
		now := a.layout.hit(x, y)
		a.mu.Unlock()
		if now == inside {
			continue
		}
		inside = now
		a.window.SetIgnoreMouseEvents(!inside)
		a.app.Event.Emit("island://hover", inside)
		if inside && leftButtonDown() {
			a.app.Event.Emit("island://drag", true)
		}
	}
}

func (a *App) openSettings() {
	application.InvokeSync(activateApp)
	if w, ok := a.app.Window.GetByName("settings"); ok {
		w.Show()
		w.Focus()
		return
	}
	a.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:                "settings",
		Title:               "Ajustes do Dynamic Lite",
		Width:               780,
		Height:              580,
		DisableResize:       true,
		MinimiseButtonState: application.ButtonDisabled,
		URL:                 "/?view=settings",
	}).Focus()
}

func (a *App) GetVersion() string { return version }

func (a *App) GetNotch() Notch {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.layout.notch
}

func (a *App) SetIslandSize(width, height float64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.layout.islandW, a.layout.islandH = width, height
}

type Platform struct {
	GlassSupported bool `json:"glassSupported"`
}

func (a *App) GetPlatform() Platform { return Platform{GlassSupported: glassSupported()} }

// SetGlass: InvokeAsync mantém a ordem das chamadas sem segurar o frontend.
func (a *App) SetGlass(target *IslandShape, rest IslandShape) {
	application.InvokeAsync(func() { setGlass(a.window.NativeWindow(), target, rest) })
}

func (a *App) ListDisplays() (names []string) {
	application.InvokeSync(func() { names = screenNames() })
	return names
}

func (a *App) Haptic() { application.InvokeSync(haptic) }

// OpenSystemSettings abre um painel dos Ajustes do Sistema; qualquer outra URL é recusada.
func (a *App) OpenSystemSettings(url string) error {
	if !isSystemSettingsURL(url) {
		return errors.New("URL não permitida")
	}
	return exec.Command("open", url).Run()
}

func isSystemSettingsURL(url string) bool {
	return strings.HasPrefix(url, "x-apple.systempreferences:") &&
		!strings.ContainsFunc(url, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
}
