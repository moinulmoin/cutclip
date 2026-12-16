package main

import (
	"context"
	"embed"
	"log"
	"os"

	"github.com/moinulmoin/cutclip/internal/core/engine"
	"github.com/moinulmoin/cutclip/internal/core/license"
	"github.com/moinulmoin/cutclip/internal/core/mcpserver"
	"github.com/moinulmoin/cutclip/internal/core/queue"
	"github.com/moinulmoin/cutclip/internal/core/updater"
	"github.com/moinulmoin/cutclip/internal/core/ytdlp"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	application.RegisterEvent[engine.Progress]("engine:progress")
	application.RegisterEvent[[]queue.ExportJob]("queue:updated")
	application.RegisterEvent[ytdlp.CooldownState]("cooldown:updated")
	application.RegisterEvent[license.Status]("license:updated")
	application.RegisterEvent[MCPTimelinePush]("mcp:timeline_clips")
	application.RegisterEvent[string]("file:dropped")
	application.RegisterEvent[updater.Info]("update:available")
}

func main() {
	// Parse --mcp BEFORE any Wails GUI initialization so stdout remains pure MCP JSON-RPC.
	for _, arg := range os.Args[1:] {
		if arg == "--mcp" {
			if err := mcpserver.RunStdio(context.Background(), AppVersion, resolvePolarOrgID(), resolvePolarV2ProBenefitID(), resolvePolarV2TeamBenefitID()); err != nil {
				os.Exit(1)
			}
			return
		}
	}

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

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:          "CutClip",
		Width:          1280,
		Height:         800,
		MinWidth:       980,
		MinHeight:      640,
		EnableFileDrop: true,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 42,
			Backdrop:                application.MacBackdropNormal,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(11, 13, 18),
		URL:              "/",
	})

	win.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		files := e.Context().DroppedFiles()
		if len(files) > 0 && files[0] != "" {
			app.Event.Emit("file:dropped", files[0])
		}
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
