# Windows release process

This document is for maintainers preparing a public Windows release of PortWatch.

## Prerequisites

- Windows
- Go 1.22 or newer
- Wails CLI on `PATH`
- NSIS installed with `makensis` on `PATH`

Install or verify the Wails CLI:

```powershell
go install github.com/wailsapp/wails/v2/cmd/wails@latest
where.exe wails
```

Verify NSIS is available before building the installer:

```powershell
where.exe makensis
```

If `where.exe makensis` does not return a path, install NSIS and add it to `PATH` before running the release build.

## Build the installer

Run the installer build from the repository root:

```powershell
wails build -nsis
```

Expected outputs land in `build/bin/`:

- `build/bin/portwatch.exe` - desktop executable
- `build/bin/PortWatch-<arch>-installer.exe` - Windows installer created by the current NSIS project template

The local NSIS script at `build/windows/installer/project.nsi` currently writes the installer to `..\..\bin\${INFO_PROJECTNAME}-${ARCH}-installer.exe`. In this worktree's current `windows/amd64` build, that resolves to `build/bin/PortWatch-amd64-installer.exe`.

## WebView2 strategy

PortWatch uses Wails' default Windows WebView2 handling for the public installer.

- The release build command is plain `wails build -nsis`; this project does not pass a custom `-webview2` flag.
- Official Wails CLI docs state that `-webview2` defaults to `download` when no strategy is specified.
- `main.go` does not configure a fixed WebView2 runtime path such as `WebviewBrowserPath`, so this project does not bundle a fixed WebView2 runtime inside the repo.
- Current Wails builds in this worktree report that Wails is using the new Go WebView2Loader; the legacy loader would require the `native_webview2loader` build tag, which this project does not set.

For public releases, that means the installer ships the PortWatch app and relies on Wails' default download-based WebView2 runtime handling on systems where a suitable Microsoft WebView2 Runtime is not already present. This project does not use the `embed`, `browser`, or `error` WebView2 strategies for the public installer.

## GitHub Releases assets

Upload the generated installer `.exe` from `build/bin/` as the public release asset:

- `build/bin/PortWatch-<arch>-installer.exe`

For the current `windows/amd64` release target, that asset is `build/bin/PortWatch-amd64-installer.exe`.

The raw desktop executable `build/bin/portwatch.exe` is a build output, but the public release path for this repository is the installer `.exe`, so the generated installer should be the primary GitHub Releases asset.

## Suggested release flow

1. Update release notes and changelog entries for the version being published.
2. Build the installer with `wails build -nsis`.
3. Confirm the installer and desktop executable are present in `build/bin/`.
4. Upload the generated `build/bin/*-installer.exe` file to GitHub Releases.
5. Publish the release with notes that match the shipped version and installer branding.

## Final pre-release checklist

- [ ] `go test ./...`
- [ ] `wails build -nsis`
- [ ] confirm `build/bin/portwatch.exe` exists
- [ ] confirm the generated `build/bin/*-installer.exe` exists for the release architecture
- [ ] smoke-launch the installed app after running the installer
- [ ] verify installer branding and version strings match `PortWatch` and the current version in `wails.json`
- [ ] verify the GitHub Releases upload uses the installer `.exe` as the public asset
