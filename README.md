# node-port-manager

Windows-first local port monitor for inspecting which local processes own ports.

## Requirements

- Windows for the live collector, process control, and local UI flow.
- Go 1.22 or newer installed if you want to build from source.
- Node.js is only required for the optional Node integration test in `tests/integration/node_port_detection_test.go`.

## Scope and safety

- Local-only: the app is intended to run on the local machine only.
- Windows-first: the initial implementation targets Windows.
- The primary runtime is now the Wails desktop app at the repo root.
- The localhost browser runner in `cmd/portwatch` remains available only as transitional debug and compatibility infrastructure during the migration.
- The collector surfaces both IPv4 and IPv6 listeners, including loopback addresses like `127.0.0.1` and `::1`.
- Process termination is always an explicit user action.
- Some protected system processes may still require elevated permissions to inspect or terminate.

## Run the desktop app from source (primary path)

Install or verify the Wails CLI first:

```powershell
go install github.com/wailsapp/wails/v2/cmd/wails@latest
```

Make sure the Go bin directory that received the install (for example `%USERPROFILE%\go\bin`, or your configured `GOBIN`) is on `PATH` so the `wails` command is available.

Run the desktop app in development mode:

```powershell
wails dev
```

Run `wails dev` from the repo root. It launches the primary desktop window and uses the bound Go bridge instead of the legacy localhost UI transport.

Build the Windows desktop app:

```powershell
wails build
```

Run `wails build` from the repo root with Go on `PATH`. On Windows, the packaged desktop binary is produced at `build/bin/portwatch.exe`.

The Wails entrypoint in the repo root is the main PortWatch runtime. It creates the desktop app, starts the poller, and serves UI data through the bound Go bridge rather than through the legacy localhost HTTP UI path.

## Run the transitional localhost runner from source

```powershell
go run ./cmd/portwatch
```

Then open `http://127.0.0.1:43117` in your browser.

Use this path only for debug and compatibility checks while the desktop migration settles.

## Build the transitional localhost executable

```powershell
go build -o portwatch.exe ./cmd/portwatch
```

## Run the transitional localhost executable

```powershell
.\portwatch.exe
```

The transitional runner serves the legacy UI and APIs at `http://127.0.0.1:43117`.

## Tests

Run the integration package:

```powershell
go test ./tests/integration -v
```

Run the full test suite:

```powershell
go test ./...
```

Build the desktop package after Go is on your `PATH`:

```powershell
wails build
```

If Node.js is not installed, the optional Node integration test will skip while the rest of the suite continues to run.
