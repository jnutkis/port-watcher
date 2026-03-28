# node-port-manager

Windows-first local port monitor for inspecting which local processes own ports.

## Requirements

- Windows for the live collector, process control, and local UI flow.
- Go 1.22 or newer installed if you want to build from source.
- Node.js is only required for the optional Node integration test in `tests/integration/node_port_detection_test.go`.

## Scope and safety

- Local-only: the app is intended to run on the local machine only.
- Windows-first: the initial implementation targets Windows.
- The UI and server bind to `127.0.0.1` only.
- The collector surfaces both IPv4 and IPv6 listeners, including loopback addresses like `127.0.0.1` and `::1`.
- Process termination is always an explicit user action.
- Some protected system processes may still require elevated permissions to inspect or terminate.

## Run from source

```powershell
go run ./cmd/portwatch
```

Then open `http://127.0.0.1:43117` in your browser.

## Build the executable

```powershell
go build -o portwatch.exe ./cmd/portwatch
```

## Run the built executable

```powershell
.\portwatch.exe
```

The app serves the UI and APIs at `http://127.0.0.1:43117`.

## Tests

Run the integration package:

```powershell
go test ./tests/integration -v
```

Run the full test suite:

```powershell
go test ./...
```

If Node.js is not installed, the optional Node integration test will skip while the rest of the suite continues to run.
