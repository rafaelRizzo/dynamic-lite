// Dynamic Lite para macOS.
package main

import (
	"bytes"
	"embed"
	"errors"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

// id próprio enquanto o app está em teste: não toca nos ajustes nem nas permissões do app instalado.
// Trocar por com.rafael.dynamic-lite só na primeira release.
const bundleID = "com.rafael.dynamic-lite.dev"

var version = "0.1.0"

func main() {
	svc := &App{spotify: newSpotify(), sched: newScheduler(), eq: newEqualizer()}
	svc.settings = loadSettings()
	// o arquivo do GIF sumiu (apagado à mão): volta pras barras em vez de mostrar nada
	if path, err := dataPath("equalizer.gif"); err == nil && svc.settings.EqualizerGifBytes > 0 {
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			svc.settings.EqualizerGifBytes, svc.settings.EqualizerStyle = 0, "bars"
		}
	}

	app := application.New(application.Options{
		Name:     "Dynamic Lite",
		Services: []application.Service{application.NewService(svc)},
		Assets:   application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Mac:      application.MacOptions{ActivationPolicy: application.ActivationPolicyAccessory},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               bundleID,
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { application.InvokeAsync(svc.openSettings) },
		},
	})
	svc.app = app

	// mesmo menu na menu bar e no clique direito; o item de atualização fica escondido até haver uma
	menu := func(m *application.Menu) {
		m.Add("Ajustes…").SetAccelerator("CmdOrCtrl+,").OnClick(func(*application.Context) { svc.openSettings() })
		update := m.Add("Instalar atualização").SetHidden(true).OnClick(func(*application.Context) {
			if err := svc.install(); err != nil {
				log.Printf("instalar atualização: %v", err)
			}
		})
		svc.updateItems = append(svc.updateItems, update)
		svc.menus = append(svc.menus, m)
		m.AddSeparator()
		m.Add("Sair do Dynamic Lite").SetAccelerator("CmdOrCtrl+q").OnClick(func(*application.Context) { app.Quit() })
	}
	context := app.ContextMenu.New()
	menu(context.Menu)
	app.ContextMenu.Add("island", context)

	trayMenu := app.NewMenu()
	menu(trayMenu)
	svc.tray = app.SystemTray.New()
	svc.tray.SetTemplateIcon(pillIcon()).SetMenu(trayMenu)
	svc.tray.SetTooltip("Dynamic Lite")

	svc.window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:              "main",
		Title:             "Dynamic Lite",
		Width:             windowWidth,
		Height:            windowHeight,
		Frameless:         true,
		DisableResize:     true,
		Hidden:            true,
		AlwaysOnTop:       true,
		IgnoreMouseEvents: true,
		BackgroundType:    application.BackgroundTypeTransparent,
		Mac: application.MacWindow{
			Backdrop:      application.MacBackdropTransparent,
			DisableShadow: true,
			// borderless de verdade: janela com título é empurrada pra baixo da menu bar
			CornerType:       application.MacWindowCornerTypeSquare,
			WindowClass:      application.MacWindowClassPanel,
			PanelPreferences: application.MacPanelPreferences{NonActivating: true, FloatingPanel: true},
		},
		URL:            "/",
		EnableFileDrop: true,
	})
	svc.window.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		go svc.dropped(e.Context().DroppedFiles())
	})

	var once sync.Once
	svc.window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		once.Do(svc.start)
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// pillIcon desenha o ícone template da menu bar: o macOS pinta conforme o tema.
func pillIcon() []byte {
	const w, h, pw, ph = 36, 22, 30.0, 12.0
	x0, y0, r := (w-pw)/2, (h-ph)/2, ph/2
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// distância até o retângulo arredondado, com antialias de 1px
			px, py := float64(x)+0.5, float64(y)+0.5
			d := math.Hypot(px-min(max(px, x0+r), x0+pw-r), py-min(max(py, y0+r), y0+ph-r)) - r
			img.Set(x, y, color.NRGBA{A: uint8(min(max(0.5-d, 0), 1) * 255)})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img) // buffer em memória não falha
	return buf.Bytes()
}
