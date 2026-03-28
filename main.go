package main

import (
	"embed"
	"io/fs"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed frontend/*
var frontendFS embed.FS

func main() {
	assets, err := fs.Sub(frontendFS, "frontend")
	if err != nil {
		log.Fatalf("desktop assets not available: %v", err)
	}

	app := newDesktopApp()

	err = wails.Run(&options.App{
		Title:  "PortWatch",
		Width:  1280,
		Height: 840,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup:  app.startup,
		OnShutdown: app.shutdown,
		Bind: []interface{}{
			app,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
