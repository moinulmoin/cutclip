package main

import (
	"embed"
	"log"

	"github.com/moinulmoin/cutclip/internal/core/engine"
	"github.com/moinulmoin/cutclip/internal/core/license"
	"github.com/moinulmoin/cutclip/internal/core/queue"
	"github.com/moinulmoin/cutclip/internal/core/ytdlp"
	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	application.RegisterEvent[engine.Progress]("engine:progress")
	application.RegisterEvent[[]queue.ExportJob]("queue:updated")
	application.RegisterEvent[ytdlp.CooldownState]("cooldown:updated")
	application.RegisterEvent[license.Status]("license:updated")
}

func main() {
	svc, err := NewCutClipService()
	if err != nil {
		log.Fatalf("Failed to initialize CutClip core: %v", err)
	}
	defer svc.shutdown()

	app := application.New(application.Options{
		Name:        "CutClip",
		Description: "Fast cross-platform video clipper for macOS and Windows",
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

	svc.bindApp(app)

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "CutClip",
		Width:     1240,
		Height:    780,
		MinWidth:  980,
		MinHeight: 640,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 42,
			Backdrop:                application.MacBackdropNormal,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(11, 13, 18),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
