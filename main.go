package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

// EventUIMenu carries a menu-driven UI command from the native menu
// bar to the frontend ("about", "zoom-in", "zoom-out", "zoom-reset",
// "opened", "export", "welcome").
const EventUIMenu = "ui:menu"

func init() {
	// Fired whenever the currently-watched uat.yml (or its parent's rename
	// slot) changes on disk. Payload is the absolute path of the file.
	application.RegisterEvent[string](EventUATChanged)
	// Streamed by the engine's Logger during Run — pre/request/response/
	// stdout/stderr/console/post/error entries feed the Log panel.
	application.RegisterEvent[LogEvent](EventRunLog)
	// Emitted whenever the active environment or its stored values
	// change (create/rename/delete/activate/set-value).
	application.RegisterEvent[EnvView](EventEnvChanged)
	// Menu-driven UI commands (see EventUIMenu doc).
	application.RegisterEvent[string](EventUIMenu)
}

func main() {
	svc := &AppService{}

	app := application.New(application.Options{
		Name:        "UATron",
		Description: "UAT orchestration desktop app (command + http + human verdict)",
		Services: []application.Service{
			application.NewService(svc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	// Attach the application menu BEFORE creating the window: on
	// Windows the WebviewWindow reads globalApplication.applicationMenu
	// during construction (only when UseApplicationMenu=true) and sets
	// it on the HWND once. Register-then-create ensures the menu bar
	// actually appears under the title bar.
	app.Menu.SetApplicationMenu(buildAppMenu(app, svc))

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:              "UATron",
		Width:              1200,
		Height:             780,
		DevToolsEnabled:    true,
		UseApplicationMenu: true,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(255, 255, 255),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// buildAppMenu wires the native menu bar. Handlers run on the Go side:
// dialog + LoadYAML / SaveYAMLAs / Quit / OpenDevTools live in Go, while
// UI-only actions (About modal, zoom, welcome) fire a ui:menu event the
// Svelte frontend subscribes to.
func buildAppMenu(app *application.App, svc *AppService) *application.Menu {
	menu := application.NewMenu()

	// --- File -----------------------------------------------------------
	file := menu.AddSubmenu("File")
	file.Add("Open…").
		SetAccelerator("CmdOrCtrl+O").
		OnClick(func(_ *application.Context) {
			path, err := svc.OpenFileDialog()
			if err != nil || path == "" {
				return
			}
			res := svc.LoadYAML(path)
			if res == nil {
				return
			}
			app.Event.Emit(EventUIMenu, "opened:"+path)
		})
	file.Add("Save As…").
		SetAccelerator("CmdOrCtrl+Shift+S").
		OnClick(func(_ *application.Context) {
			path, err := svc.SaveFileDialogAs()
			if err != nil || path == "" {
				return
			}
			if err := svc.SaveYAMLAs(path); err != nil {
				return
			}
			app.Event.Emit(EventUIMenu, "saved-as:"+path)
		})
	file.Add("Export UAT report…").
		SetAccelerator("CmdOrCtrl+E").
		OnClick(func(_ *application.Context) {
			app.Event.Emit(EventUIMenu, "export")
		})
	file.AddSeparator()
	file.Add("Welcome screen").OnClick(func(_ *application.Context) {
		app.Event.Emit(EventUIMenu, "welcome")
	})
	file.AddSeparator()
	file.Add("Exit").
		SetAccelerator("CmdOrCtrl+Q").
		OnClick(func(_ *application.Context) {
			app.Quit()
		})

	// --- View -----------------------------------------------------------
	view := menu.AddSubmenu("View")
	view.Add("Zoom In").
		SetAccelerator("CmdOrCtrl+=").
		OnClick(func(_ *application.Context) {
			app.Event.Emit(EventUIMenu, "zoom-in")
		})
	view.Add("Zoom Out").
		SetAccelerator("CmdOrCtrl+-").
		OnClick(func(_ *application.Context) {
			app.Event.Emit(EventUIMenu, "zoom-out")
		})
	view.Add("Reset Zoom").
		SetAccelerator("CmdOrCtrl+0").
		OnClick(func(_ *application.Context) {
			app.Event.Emit(EventUIMenu, "zoom-reset")
		})
	view.AddSeparator()
	view.Add("Inspect Element").
		SetAccelerator("CmdOrCtrl+Shift+I").
		OnClick(func(_ *application.Context) {
			if w := app.Window.Current(); w != nil {
				w.OpenDevTools()
			}
		})

	// --- Help -----------------------------------------------------------
	help := menu.AddSubmenu("Help")
	help.Add("About UATron").OnClick(func(_ *application.Context) {
		app.Event.Emit(EventUIMenu, "about")
	})

	return menu
}
