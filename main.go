package main

import (
	"context"
	"io/fs"
	"log"

	"github.com/james/node-port-manager/web"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

func main() {
	assets, err := fs.Sub(web.StaticFS, "static")
	if err != nil {
		log.Fatalf("desktop assets not available: %v", err)
	}

	app := &App{}

	err = wails.Run(&options.App{
		Title:  "PortWatch",
		Width:  1280,
		Height: 840,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup: app.startup,
		OnShutdown: app.shutdown,
		Bind: []interface{}{
			app,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}

type App struct {
	ctx context.Context
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

func (a *App) shutdown(context.Context) {}
