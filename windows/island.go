package main

import (
	"errors"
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
	// o Windows pode tirar a janela do lugar (barra de tarefas, resolução, DPI) e não há aviso: reaplica
	repositionEvery = 2 * time.Second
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
	// menus (bandeja e clique direito) e o item de atualização de cada um
	menus       []*application.Menu
	updateItems []*application.MenuItem

	mu       sync.Mutex // protege layout e settings
	layout   layout
	settings Settings
	clip     clipboardHistory
}

// start roda uma vez, quando a janela da Island já existe.
func (a *App) start() {
	a.window.Show()
	application.InvokeSync(func() { configureWindow(a.window.NativeWindow()) })
	a.window.SetIgnoreMouseEvents(true)
	a.reposition() // depois do Show, que pode mover a janela
	a.applyTray()

	go a.trackHover()
	go a.keepPlaced()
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
}

func (a *App) currentSettings() Settings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings
}

// reposition recalcula Target Screen e reencaixa a janela no topo central.
func (a *App) reposition() {
	s := a.currentSettings()
	screen, dpi, ok := targetScreen(a.app, s.Display)
	if !ok {
		return
	}
	notch := Notch{Width: fakeNotchWidth, Height: fakeNotchHeight}
	scale := dpi * s.IslandScale

	a.mu.Lock()
	changed := a.layout.notch != notch
	moved := a.layout.screen != screen || a.layout.scale != scale
	a.layout.screen, a.layout.scale, a.layout.notch = screen, scale, notch
	if a.layout.islandW == 0 && a.layout.islandH == 0 {
		a.layout.islandW, a.layout.islandH = notch.Width, notch.Height
	}
	a.mu.Unlock()

	// a janela e o zoom crescem juntos: o frontend continua desenhando em 780x500 px. O WebView não aceita
	// zoom abaixo de 1 em janela sem borda, então a redução é feita pelo frontend (App.tsx)
	if moved {
		a.window.SetZoom(max(s.IslandScale, 1))
	}
	application.InvokeSync(func() {
		if moved {
			placeWindow(a.window.NativeWindow(), screen, windowWidth*scale, windowHeight*scale)
		}
		keepTopmost(a.window.NativeWindow())
	})
	if changed {
		a.app.Event.Emit("island://notch", notch)
	}
}

func (a *App) keepPlaced() {
	for range time.Tick(repositionEvery) {
		a.reposition()
	}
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
		MaximiseButtonState: application.ButtonDisabled,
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

func (a *App) ListDisplays() []string {
	names := []string{}
	for i, s := range a.app.Screen.GetAll() {
		names = append(names, screenLabel(s.Name, i))
	}
	return names
}

// OpenSystemSettings abre uma página dos Ajustes do Windows; qualquer outra URL é recusada.
func (a *App) OpenSystemSettings(url string) error {
	if !isSystemSettingsURL(url) {
		return errors.New("URL não permitida")
	}
	return shellOpen(url)
}

func isSystemSettingsURL(url string) bool {
	return strings.HasPrefix(url, "ms-settings:") &&
		!strings.ContainsFunc(url, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || r == '&' || r == '"' })
}

// Platform diz ao frontend o que esconder: nada disso existe no Windows.
type Platform struct {
	OS                string `json:"os"`
	GlassSupported    bool   `json:"glassSupported"`
	CalendarSupported bool   `json:"calendarSupported"`
	HapticsSupported  bool   `json:"hapticsSupported"`
	SpacesSupported   bool   `json:"spacesSupported"`
}

func (a *App) GetPlatform() Platform { return Platform{OS: "windows"} }

type IslandShape struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Radius float64 `json:"radius"`
	Ear    float64 `json:"ear"`
}

// SetGlass e Haptic: sem equivalente no Windows, mantidos pra o frontend ser o mesmo do macOS.
func (a *App) SetGlass(*IslandShape, IslandShape) {}
func (a *App) Haptic()                            {}
