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

type desktopRuntime struct {
	app     *App
	options *options.App
}

type desktopRuntimeConfig struct {
	app    *App
	assets fs.FS
}

func main() {
	runtime, err := newDesktopRuntime(desktopRuntimeConfig{})
	if err != nil {
		log.Fatal(err)
	}

	err = wails.Run(runtime.options)
	if err != nil {
		log.Fatal(err)
	}
}

func newDesktopRuntime(config desktopRuntimeConfig) (*desktopRuntime, error) {
	app := config.app
	if app == nil {
		app = newDesktopApp()
	}

	assets := config.assets
	if assets == nil {
		var err error
		assets, err = loadFrontendAssets()
		if err != nil {
			return nil, err
		}
	}

	return &desktopRuntime{
		app:     app,
		options: newDesktopOptions(app, assets),
	}, nil
}

func loadFrontendAssets() (fs.FS, error) {
	assets, err := fs.Sub(frontendFS, "frontend")
	if err != nil {
		return nil, err
	}
	return assets, nil
}

func newDesktopOptions(app *App, assets fs.FS) *options.App {
	return &options.App{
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
	}
}
