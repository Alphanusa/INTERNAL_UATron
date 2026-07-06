package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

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
}

func main() {
	app := application.New(application.Options{
		Name:        "UATron",
		Description: "UAT orchestration desktop app (command + http + human verdict)",
		Services: []application.Service{
			application.NewService(&AppService{}),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:           "UATron",
		Width:           1200,
		Height:          780,
		DevToolsEnabled: true,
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
