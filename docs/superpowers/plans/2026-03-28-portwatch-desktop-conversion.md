# PortWatch Desktop Conversion Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Convert PortWatch from a localhost browser-served Go app into a Wails-based native Windows desktop app with a simple single-window lifecycle, while preserving the existing Go monitoring core.

**Architecture:** Keep `internal/collector/windows`, `internal/process`, `internal/detect`, and `internal/snapshot` as the core domain layer. Add a Wails desktop shell at the repo root, expose a small bound Go API for current ports, recent events, and guarded process termination, and migrate the frontend from browser `fetch('/api/...')` polling to Wails-bound method polling. Keep the current HTTP server path only as transitional/debug infrastructure until the desktop path is stable.

**Tech Stack:** Go 1.22+, Wails v2, existing vanilla HTML/CSS/JS frontend, existing Go test suite and integration tests.

---

## File Structure

- Create: `.gitignore` — ignore generated binaries, logs, Wails build output, and local scratch files
- Create: `wails.json` — Wails project configuration
- Create: `main.go` — Wails desktop entrypoint and window configuration
- Create: `app.go` — bound desktop app struct with lifecycle hooks and Go methods exposed to the frontend
- Create: `app_test.go` — tests for desktop bridge methods and startup-safe wiring
- Create: `frontend/index.html` — desktop-hosted entry HTML migrated from `web/static/index.html`
- Create: `frontend/app.js` — desktop data layer and UI interactions migrated from `web/static/app.js`
- Create: `frontend/styles.css` — desktop-hosted styles migrated from `web/static/styles.css`
- Create: `frontend/desktop-api.js` — thin browser-vs-Wails transport adapter used by `frontend/app.js`
- Create: `build/windows/info.json` — Windows app metadata for Wails build output
- Modify: `internal/snapshot/service.go` — optional minimal helper additions only if the desktop bridge needs cleaner read access
- Modify: `README.md` — desktop build/run instructions and updated architecture description
- Modify: `tests/integration/node_port_detection_test.go` — keep or adapt if startup assumptions change
- Modify: `tests/integration/kill_process_test.go` — keep or adapt if startup assumptions change
- Keep (transitional): `cmd/portwatch/main.go` — legacy localhost runner until desktop path is proven
- Keep (transitional): `internal/httpapi/*` — no longer primary UI transport, but still useful for compatibility and testing while migrating

## Migration Rules

- Desktop window behavior only: close = quit
- No tray mode, no background mode, no auto-start, no updater work
- Do not rewrite collector/process/snapshot logic just because the shell changes
- Prefer a transport migration over a UI redesign
- Preserve the guarded kill-flow semantics when moving from HTTP headers to bound-method arguments

### Task 1: Clean Repo State and Bootstrap Wails Shell

**Files:**
- Create: `.gitignore`
- Create: `wails.json`
- Create: `main.go`
- Create: `build/windows/info.json`
- Modify: `README.md`

- [ ] **Step 1: Write the failing repo-hygiene expectation as a checklist comment in the plan implementation notes**

State that generated files like `portwatch.exe`, `app.log`, `node.log`, `nul`, `build/bin/`, and Wails-generated output must not remain tracked or staged.

- [ ] **Step 2: Add a `.gitignore` that ignores current generated artifacts**

Include at minimum:

```gitignore
portwatch.exe
portwatch.exe~
app.log
node.log
nul
build/bin/
frontend/wailsjs/
```

- [ ] **Step 3: Install or verify the Wails CLI**

Run: `go install github.com/wailsapp/wails/v2/cmd/wails@latest`
Expected: the `wails` CLI is available in the Go bin path

- [ ] **Step 4: Add minimal Wails configuration and desktop entrypoint files**

Create a `wails.json` with the project name/output settings and a root `main.go` using `wails.Run(...)` with a single window, fixed title, and `Bind: []interface{}{app}`.

- [ ] **Step 5: Add a minimal `README` desktop bootstrap section**

Document `wails dev` and `wails build` as the new desktop commands while noting that `cmd/portwatch` still exists as transitional debug infrastructure.

- [ ] **Step 6: Verify the bootstrap compiles**

Run: `go test ./...`
Expected: PASS with no regressions from adding Wails config/entry files

- [ ] **Step 7: Commit**

```bash
git add .gitignore wails.json main.go build/windows/info.json README.md
git commit -m "chore: bootstrap wails desktop shell"
```

### Task 2: Add the Desktop Bridge Layer in Go

**Files:**
- Create: `app.go`
- Create: `app_test.go`
- Modify: `main.go`
- Modify: `internal/snapshot/service.go` (only if small helper methods are needed)

- [ ] **Step 1: Write failing tests for the desktop bridge methods**

Cover these behaviors:
- startup stores context safely
- `GetPorts()` returns current snapshot data
- `GetEvents()` returns recent events
- `KillProcess(pid, observedIdentity)` validates against current snapshot state before delegating

Example shape:

```go
func TestAppGetPortsReturnsSnapshotState(t *testing.T) {
	snap := snapshot.NewService(10)
	snap.BuildNextSnapshot([]model.PortRecord{{Protocol: "tcp", LocalAddress: "127.0.0.1", LocalPort: 5173, PID: 42}}, time.Unix(100, 0))
	app := NewApp(snap, fakeProcessService{})

	ports, err := app.GetPorts()
	if err != nil || len(ports) != 1 || ports[0].LocalPort != 5173 {
		t.Fatalf("GetPorts() err=%v ports=%+v", err, ports)
	}
}
```

- [ ] **Step 2: Run the focused bridge tests to verify failure**

Run: `go test ./... -run TestAppGetPortsReturnsSnapshotState -v`
Expected: FAIL because `App` bridge methods are not implemented yet

- [ ] **Step 3: Implement `app.go` with bound methods**

The struct should own references to:
- snapshot service
- process service
- collector/poller coordination if needed
- startup/shutdown context hooks

Add public methods intended for Wails binding:
- `GetPorts() ([]model.PortRecord, error)`
- `GetEvents() ([]snapshot.Event, error)`
- `KillProcess(pid int32, observedIdentity string) (process.KillResult, error)`

- [ ] **Step 4: Wire the root `main.go` to create and bind `App`**

Use `OnStartup`/`OnShutdown` to initialize lifecycle state and launch/stop the poller cleanly.

- [ ] **Step 5: Re-run the bridge and full test suite**

Run: `go test ./...`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add app.go app_test.go main.go internal/snapshot/service.go
git commit -m "feat: add wails desktop bridge"
```

### Task 3: Migrate the Frontend Transport from HTTP Polling to Wails Calls

**Files:**
- Create: `frontend/index.html`
- Create: `frontend/app.js`
- Create: `frontend/styles.css`
- Create: `frontend/desktop-api.js`
- Modify: `web/static/index.html` (optional note only if keeping as legacy transport)
- Modify: `web/static/app.js` (only if shared utility extraction is cleaner than duplication)

- [ ] **Step 1: Write the failing transport-adapter expectation in a browserless test or fixture-driven assertion**

The new adapter must provide the same three behaviors the UI currently expects:
- get ports
- get events
- kill process with observed identity

If no JS test runner is added in this phase, document that the adapter will be validated through Wails desktop smoke checks plus existing Go-side bridge tests.

- [ ] **Step 2: Copy the current UI shell into `frontend/`**

Move the structure of:
- `web/static/index.html`
- `web/static/app.js`
- `web/static/styles.css`

into the Wails frontend directory, preserving the current visual behavior first.

- [ ] **Step 3: Replace raw `fetch('/api/...')` calls with adapter calls**

`frontend/desktop-api.js` should expose small functions such as:

```javascript
window.PortWatchDesktopAPI = {
  getPorts: async function() { ... },
  getEvents: async function() { ... },
  killProcess: async function(pid, observedIdentity) { ... }
};
```

Then `frontend/app.js` should call that adapter instead of direct browser HTTP endpoints.

- [ ] **Step 4: Preserve guarded kill behavior**

The frontend must still send the observed process identity collected from the visible row when the user confirms a kill action.

- [ ] **Step 5: Verify desktop frontend behavior in development mode**

Run: `wails dev`
Expected:
- desktop window opens
- ports appear
- events refresh
- kill confirmation still works

- [ ] **Step 6: Commit**

```bash
git add frontend/index.html frontend/app.js frontend/styles.css frontend/desktop-api.js
git commit -m "feat: migrate portwatch ui to wails frontend transport"
```

### Task 4: Make the Desktop App the Primary Runtime Path

**Files:**
- Modify: `main.go`
- Modify: `app.go`
- Modify: `cmd/portwatch/main.go`
- Modify: `README.md`

- [ ] **Step 1: Write a failing regression test for desktop startup wiring**

Verify that the desktop runtime creates the app, starts the poller, and does not depend on the legacy HTTP path for UI data flow.

- [ ] **Step 2: Run the startup regression test to verify it fails**

Run: `go test ./... -run TestDesktopStartupUsesBoundBridge -v`
Expected: FAIL because the startup path is not fully desktop-primary yet

- [ ] **Step 3: Update the runtime wiring so Wails is the main path**

Keep `cmd/portwatch/main.go` only as a legacy debug/compatibility runner. Update `README.md` to make Wails the default way to run PortWatch.

- [ ] **Step 4: Keep the legacy HTTP path explicitly transitional**

Document clearly in code comments or README that:
- root desktop runtime is primary
- `cmd/portwatch` exists for debugging and compatibility during migration

- [ ] **Step 5: Re-run full tests and desktop startup checks**

Run:
- `go test ./...`
- `wails dev`

Expected: tests pass and desktop startup works as the primary runtime path

- [ ] **Step 6: Commit**

```bash
git add main.go app.go cmd/portwatch/main.go README.md
git commit -m "feat: make wails desktop runtime primary"
```

### Task 5: Add Desktop-Specific Verification and Build Output Checks

**Files:**
- Modify: `app_test.go`
- Modify: `README.md`
- Modify: `tests/integration/node_port_detection_test.go`
- Modify: `tests/integration/kill_process_test.go`

- [ ] **Step 1: Add or extend desktop bridge tests**

Cover:
- `GetPorts()` returns live-enough data after refresh
- `GetEvents()` returns recent events in expected order
- `KillProcess()` rejects stale observed identity and succeeds on a current one

- [ ] **Step 2: Keep end-to-end Node detection and kill integration coverage green**

Update integration tests only if the desktop entrypoint changes shared assumptions. Do not rewrite them without cause.

- [ ] **Step 3: Add desktop build/run instructions to the README**

Include:
- Wails CLI requirement
- `wails dev`
- `wails build`
- where the desktop binary is produced
- note that `cmd/portwatch` remains a debug/local server runner during migration

- [ ] **Step 4: Run final verification**

Run:
- `go test ./...`
- `wails dev`
- `wails build`

Expected:
- Go suite passes
- desktop window launches successfully
- production desktop build completes successfully

- [ ] **Step 5: Manual QA checklist**

Verify all of the following in the desktop window:
- active ports render
- IPv4 and IPv6 listeners appear
- Node processes are flagged
- search/filter toggles work
- recent events update
- kill confirmation appears
- killing a real Node-owned port removes it from the list
- closing the window exits the app

- [ ] **Step 6: Commit**

```bash
git add app_test.go README.md tests/integration/node_port_detection_test.go tests/integration/kill_process_test.go
git commit -m "test: verify desktop runtime and wails packaging"
```

## Implementation Notes

- Do not redesign the UI during migration. Preserve the current PortWatch experience.
- Do not introduce tray mode or background utility behavior.
- Prefer direct Wails bindings over keeping localhost HTTP as the permanent frontend transport.
- The existing guarded kill-flow semantics must survive the move to Wails.
- If Wails-generated support files appear (for example generated frontend bindings), do not hand-edit generated output; treat it as build output or generated source.

## Definition of Done

- PortWatch launches as a native desktop window via Wails
- The existing Go monitoring core is reused rather than rewritten
- The UI no longer depends on a browser tab to be usable
- Current ports, recent events, and guarded kill behavior work through the desktop bridge
- `go test ./...` passes
- `wails build` succeeds
- README documents the new desktop-first workflow
