# PortWatch Desktop App Design

## Goal

Convert PortWatch from a local browser-served app into a native Windows desktop application while preserving the existing Go collector, process control, snapshotting, and port-monitoring behavior.

## Product Direction

- **Shell type:** native desktop app
- **Behavior:** simple app window
- **Lifecycle:** launch into the main monitor window; closing the window quits the app
- **Scope:** desktop conversion only, not tray/background mode, not auto-start, not installer/update infrastructure

## Recommended Technical Approach

Use **Wails** as the desktop shell.

This is the best fit for the current codebase because the application’s real core is already in Go:

- Windows socket collection is in Go
- process lookup and termination are in Go
- snapshot state and event tracking are in Go
- the current HTTP server is only a transport and packaging layer around that core

Wails lets the project keep Go as the system-of-record backend while replacing the browser shell with a native desktop window. That avoids introducing Rust just to wrap an already-working Go backend.

## Alternatives Considered

### 1. Wails — Recommended

**Pros**
- Best alignment with the existing Go codebase
- Native window without a browser-tab workflow
- Go methods can be exposed directly to the frontend
- Lower conceptual mismatch than adding a second systems language

**Cons**
- Requires a desktop packaging/tooling layer to be added
- Frontend transport will need to move away from assuming plain browser HTTP

### 2. Tauri

**Pros**
- Strong native desktop shell
- Leaner than Electron in runtime shape

**Cons**
- Adds Rust to a codebase whose backend is already correctly centered in Go
- Creates an avoidable multi-runtime integration story

### 3. Electron

**Pros**
- Familiar browser-like mental model
- Straightforward shell behavior

**Cons**
- Heaviest runtime
- Weakest fit for a Go-first local systems utility
- Adds packaging overhead without giving a strong technical benefit here

## Architecture

### Keep

These packages remain the core of the application:

- `internal/collector/windows`
- `internal/process`
- `internal/detect`
- `internal/snapshot`

These are already doing the real work and should remain authoritative.

### Replace or Adapt

- `cmd/portwatch/main.go` stops acting as a localhost web-server entrypoint and becomes a desktop app entrypoint.
- `internal/httpapi` becomes transitional infrastructure only. It can be preserved briefly during migration, but should stop being the primary UI transport.
- `web/static/*` remains the UI layer initially, but it should be adapted to consume Wails bindings/events instead of assuming browser polling against localhost endpoints.

### Desktop Runtime Model

The desktop app should have three runtime layers:

1. **Go domain layer**
   - collector
   - process service
   - snapshot service
   - node detection

2. **Desktop bridge layer**
   - Wails-exposed methods for current ports, recent events, and kill actions
   - optional event push from Go to frontend for live refresh

3. **Frontend presentation layer**
   - current PortWatch UI adapted to native-window hosting
   - no dependency on an external browser tab

## Data Flow

### Current State

Today the flow is:

`collector -> snapshot service -> HTTP API -> browser polling UI`

### Target State

The desktop flow should become:

`collector -> snapshot service -> Wails bindings/events -> desktop window UI`

This keeps the domain logic unchanged while removing public localhost transport as the main UI communication path.

## UI/UX Behavior

### Window Behavior

- Single main window
- Opens directly into the PortWatch dashboard
- Close button exits the app
- No tray behavior in this phase
- No background-only mode in this phase

### UI Scope

Preserve the current interface structure:

- active ports table
- recent events panel
- search/filter controls
- Node-only toggle
- listening-only toggle
- process kill confirmation modal

The desktop conversion should not redesign the core monitor experience yet. First priority is shipping the same working tool in a native shell.

## Safety Model

Current safety constraints must survive the desktop conversion:

- local-only execution
- destructive process kill requires explicit confirmation
- kill requests must continue to be validated against current observed process state
- no remote/network exposure is added by the desktop shell

Removing browser-localhost transport should reduce attack surface, not enlarge it.

## Migration Strategy

### Phase 1 — Desktop shell bootstrap

- add Wails project structure
- create desktop entrypoint
- launch a native window successfully
- prove the existing frontend assets can render in the desktop host

### Phase 2 — Bridge backend to UI

- expose Go-side methods for current ports, recent events, and process kill
- move the UI off direct localhost HTTP assumptions
- preserve existing polling/refresh behavior until event-driven updates are stable

### Phase 3 — Simplify transport

- remove or demote `internal/httpapi` from primary UI transport
- keep only what is still useful for internal testing or compatibility, if any
- ensure no stale browser-only assumptions remain in the frontend

### Phase 4 — Packaging and verification

- produce a runnable native desktop build
- verify the app launches directly into the monitor window
- verify Node detection, IPv4/IPv6 visibility, recent events, and guarded kill behavior still work end-to-end

## Testing Strategy

### Keep Existing Coverage

Retain current Go tests for:

- collector parsing
- process service
- snapshot state
- HTTP/API behavior where still relevant
- integration tests for Node detection and kill flow

### Add Desktop-Specific Verification

- desktop startup smoke test
- bridge-method tests for current ports / events / kill invocation
- manual QA for window lifecycle and native launch flow

## Risks

### 1. Transport migration risk

The current frontend assumes polling HTTP endpoints. Moving that UI into Wails without introducing UI regressions will require careful adaptation of the data-fetching layer.

### 2. Double-runtime transition risk

If both Wails bindings and localhost HTTP stay active too long, the app can accumulate duplicate transport paths. The migration should have a clear endpoint where one path becomes primary.

### 3. Packaging/tooling complexity

Desktop bundling introduces build tooling that does not exist in the current pure-Go executable flow.

## Out of Scope for This Desktop Conversion

- tray icon mode
- minimize-to-tray
- startup-on-login
- auto-update system
- installer polish
- notifications
- multi-window workflows
- major visual redesign

## Recommendation

Proceed with a **Wails-based native desktop window** that reuses the existing Go core and migrates the current UI off localhost HTTP transport in stages. The first desktop version should prioritize shipping the same reliable monitor in a native shell, not adding new desktop behaviors.
