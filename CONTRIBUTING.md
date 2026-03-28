# Contributing

Thanks for helping improve PortWatch.

## Runtime target

PortWatch is a Windows-first project. The primary runtime is the Wails desktop app, and changes should be tested with the Windows desktop flow in mind.

## Setup

Prerequisites:

- Windows
- Go 1.22 or newer
- Wails CLI
- Node.js only if you want to run the optional Node integration test

Install the Wails CLI:

```powershell
go install github.com/wailsapp/wails/v2/cmd/wails@latest
```

Make sure the Go bin directory that received the install is on `PATH` so the `wails` command is available.

Run the desktop app in development mode from the repository root:

```powershell
wails dev
```

Build the desktop executable from the repository root:

```powershell
wails build
```

## Tests

Run the full Go test suite:

```powershell
go test ./...
```

Run the integration package:

```powershell
go test ./tests/integration -v
```

If Node.js is not installed, the optional Node integration test will skip while the rest of the suite continues to run.

## Contribution flow

1. Create a branch for your change.
2. Keep changes scoped to one task or fix at a time.
3. Run the relevant tests before opening a pull request.
4. Open a pull request with a clear summary of the problem, the change, and how you verified it.

The legacy localhost runner in `cmd/portwatch` is still available for advanced debug and compatibility checks, but it is not the primary product path.
