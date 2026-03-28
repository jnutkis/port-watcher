# PortWatch

PortWatch is a Windows desktop app for seeing which local processes own which TCP and UDP ports.

Built with Wails, PortWatch gives you a single desktop window for inspecting active listeners and connections, spotting recent port activity, and deliberately terminating a selected process when you need to free a port.

## Features

- View active TCP and UDP ports with local address, remote address, socket state, PID, process name, and command line details.
- Search by port, process, PID, or address from the main desktop view.
- Filter the list to Node.js processes or listening sockets only.
- Review recent open and close events in the desktop app.
- Terminate a selected process with an explicit confirmation step.

## Install

PortWatch is released as a Windows installer `.exe` on GitHub Releases.

1. Download the latest installer `.exe` from GitHub Releases.
2. Run the installer on Windows.
3. Launch PortWatch and use the desktop app as the primary runtime.

The public release path is the installer `.exe`. This repository does not currently publish MSI packages.

## Safety

- Windows-first: PortWatch is currently built and documented for Windows desktop use.
- Local-only: the app inspects ports and processes on the local machine only.
- Explicit actions: process termination happens only when you deliberately confirm it.
- Protected processes: some system or elevated processes may not expose full details or may resist termination without additional permissions.
- Desktop-first: the Wails desktop app is the primary product experience for this repository.

## Build from source

Prerequisites:

- Windows
- Go 1.22 or newer
- Wails CLI
- Node.js only if you want to run the optional Node integration test

Install the Wails CLI:

```powershell
go install github.com/wailsapp/wails/v2/cmd/wails@latest
```

Make sure the Go bin directory that received the install (for example `%USERPROFILE%\go\bin`, or your configured `GOBIN`) is on `PATH` so the `wails` command is available.

Build the desktop executable:

```powershell
wails build
```

Run the command from the repository root. The Windows desktop executable is produced at `build/bin/portwatch.exe`.

## Development

Run the desktop app in development mode:

```powershell
wails dev
```

Run the full Go test suite:

```powershell
go test ./...
```

Run the integration package:

```powershell
go test ./tests/integration -v
```

If Node.js is not installed, the optional Node integration test will skip while the rest of the suite continues to run.

## Advanced debug path

The legacy localhost runner remains in the repository only as a transitional debug and compatibility path while the desktop-first release shape settles.

```powershell
go run ./cmd/portwatch
```

Then open `http://127.0.0.1:43117` in your browser.
