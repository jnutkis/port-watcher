package main

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/james/node-port-manager/internal/model"
	"github.com/james/node-port-manager/internal/snapshot"
)

func TestDesktopStartupUsesBoundBridge(t *testing.T) {
	t.Parallel()

	snapSvc := snapshot.NewService(10)
	app := NewApp(snapSvc, &fakeAppProcessService{})
	app.pollEvery = time.Hour
	app.logf = func(string, ...any) {}
	refreshed := make(chan struct{}, 1)
	app.refreshFn = func(now time.Time) ([]model.PortRecord, []snapshot.Event, error) {
		snapSvc.BuildNextSnapshot([]model.PortRecord{{
			Protocol:     "tcp",
			LocalAddress: "127.0.0.1",
			LocalPort:    43117,
			PID:          4242,
		}}, now)
		select {
		case refreshed <- struct{}{}:
		default:
		}
		return snapSvc.Current(), snapSvc.RecentEvents(), nil
	}

	runtime, err := newDesktopRuntime(desktopRuntimeConfig{
		app: app,
		assets: fstest.MapFS{
			"index.html":      &fstest.MapFile{Data: []byte("<!doctype html><title>PortWatch</title>")},
			"app.js":          &fstest.MapFile{Data: []byte("window.app = true;")},
			"desktop-api.js":  &fstest.MapFile{Data: []byte("window.desktopAPI = true;")},
			"styles.css":      &fstest.MapFile{Data: []byte("body { color: #111; }")},
		},
	})
	if err != nil {
		t.Fatalf("newDesktopRuntime() error = %v", err)
	}
	if runtime.app != app {
		t.Fatalf("runtime.app = %p, want %p", runtime.app, app)
	}
	if len(runtime.options.Bind) != 1 || runtime.options.Bind[0] != app {
		t.Fatalf("runtime.options.Bind = %#v, want only the desktop app bridge", runtime.options.Bind)
	}
	if runtime.options.AssetServer == nil || runtime.options.AssetServer.Assets == nil {
		t.Fatal("runtime options missing desktop asset server")
	}
	if runtime.options.OnStartup == nil {
		t.Fatal("runtime options missing startup hook")
	}
	if runtime.options.OnShutdown == nil {
		t.Fatal("runtime options missing shutdown hook")
	}

	runtime.options.OnStartup(context.Background())
	defer runtime.options.OnShutdown(context.Background())

	select {
	case <-refreshed:
	case <-time.After(250 * time.Millisecond):
		t.Fatal("desktop startup did not trigger the bound app poller")
	}

	ports, err := app.GetPorts()
	if err != nil {
		t.Fatalf("GetPorts() error = %v", err)
	}
	if len(ports) != 1 || ports[0].LocalPort != 43117 || ports[0].PID != 4242 {
		t.Fatalf("GetPorts() = %+v, want refreshed desktop snapshot data", ports)
	}
}

func TestDefaultDesktopRuntimeUsesRepoRootFrontendAssets(t *testing.T) {
	runtime, err := newDesktopRuntime(desktopRuntimeConfig{})
	if err != nil {
		t.Fatalf("newDesktopRuntime() error = %v", err)
	}
	if runtime.app == nil {
		t.Fatal("runtime.app is nil")
	}
	if runtime.options == nil || runtime.options.AssetServer == nil || runtime.options.AssetServer.Assets == nil {
		t.Fatal("runtime options missing default desktop asset server")
	}

	for _, name := range requiredDesktopAssetFiles {
		data, err := fs.ReadFile(runtime.options.AssetServer.Assets, name)
		if err != nil {
			t.Fatalf("default runtime asset %q read error = %v", name, err)
		}
		if len(data) == 0 {
			t.Fatalf("default runtime asset %q is empty", name)
		}
	}

	if len(runtime.options.Bind) != 1 || runtime.options.Bind[0] != runtime.app {
		t.Fatalf("runtime.options.Bind = %#v, want default runtime app bridge only", runtime.options.Bind)
	}
}

func TestDefaultDesktopRuntimeFailsFastWhenRequiredAssetMissing(t *testing.T) {
	originalLoader := desktopAssetsLoader
	desktopAssetsLoader = func() (fs.FS, error) {
		return fstest.MapFS{
			"index.html": &fstest.MapFile{Data: []byte("<!doctype html><title>PortWatch</title>")},
		}, nil
	}
	t.Cleanup(func() {
		desktopAssetsLoader = originalLoader
	})

	_, err := newDesktopRuntime(desktopRuntimeConfig{})
	if err == nil {
		t.Fatal("newDesktopRuntime() error = nil, want missing asset failure")
	}
	if !strings.Contains(err.Error(), "app.js") {
		t.Fatalf("newDesktopRuntime() error = %v, want missing app.js detail", err)
	}
}
