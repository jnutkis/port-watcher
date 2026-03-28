# Local Port Monitor Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a Windows-first, fully local app that shows which processes own which ports, highlights Node.js-related processes, and lets the user terminate a selected owning process from the UI.

**Architecture:** Use a single Go binary with three internal layers: a Windows collector for sockets and owning PIDs, an enrichment layer for process metadata and Node heuristics, and a localhost HTTP server that serves both JSON APIs and an embedded static UI. Keep the collector and process controller behind interfaces so the diff engine, API handlers, and UI flows can be tested without requiring live OS state.

**Tech Stack:** Go 1.22+, `golang.org/x/sys/windows` for Windows IP Helper API access, `github.com/shirou/gopsutil/v4/process` for process enrichment and termination, `net/http`, `html/template`, Server-Sent Events (or polling fallback), embedded HTML/CSS/JS via `embed`.

---

## File Structure

- Create: `go.mod` — module definition and dependencies
- Create: `cmd/portwatch/main.go` — app entrypoint, dependency wiring, localhost startup, optional browser open
- Create: `internal/model/port_record.go` — shared domain models for port rows, snapshots, process info, events, kill requests
- Create: `internal/detect/node.go` — Node.js detection heuristics
- Create: `internal/detect/node_test.go` — unit tests for Node detection
- Create: `internal/collector/windows/tables.go` — Windows TCP/UDP table access using IP Helper APIs
- Create: `internal/collector/windows/tables_test.go` — parser/adapter tests using fixtures
- Create: `internal/process/service.go` — process metadata lookup and kill abstraction
- Create: `internal/process/service_test.go` — tests with fake process accessor/controller
- Create: `internal/snapshot/service.go` — polling coordinator, latest snapshot, event ring buffer
- Create: `internal/snapshot/service_test.go` — diffing and event generation tests
- Create: `internal/httpapi/server.go` — router setup and shared dependencies
- Create: `internal/httpapi/ports_handler.go` — `GET /api/ports`
- Create: `internal/httpapi/events_handler.go` — `GET /api/events`
- Create: `internal/httpapi/process_handler.go` — `POST /api/processes/{pid}/kill`
- Create: `internal/httpapi/httpapi_test.go` — API-level tests with fake services
- Create: `web/static/index.html` — main UI
- Create: `web/static/app.js` — client rendering, filters, refresh, kill action
- Create: `web/static/styles.css` — local styles
- Create: `web/embed.go` — embeds static assets
- Create: `tests/integration/node_port_detection_test.go` — spawn Node server and verify detection
- Create: `tests/integration/kill_process_test.go` — spawn child process and verify termination flow
- Create: `README.md` — local usage, requirements, and safety notes

## Milestones

1. Bootstrap Go project and shared models
2. Implement and test Node detection heuristics
3. Implement Windows socket collection and process enrichment
4. Implement snapshot diffing and recent event tracking
5. Expose localhost APIs including process termination
6. Build embedded local UI with filtering and kill confirmation
7. Add integration tests, packaging, and documentation

### Task 1: Bootstrap the Go App Skeleton

**Files:**
- Create: `go.mod`
- Create: `cmd/portwatch/main.go`
- Create: `internal/model/port_record.go`
- Create: `README.md`

- [ ] **Step 1: Write the bootstrap expectations in the README**

Document the intended local-only behavior, Windows-first scope, and that the UI will bind to `127.0.0.1` only.

- [ ] **Step 2: Initialize the Go module**

Run: `go mod init github.com/james/node-port-manager`
Expected: a new `go.mod` file exists

- [ ] **Step 3: Add the initial domain model definitions**

```go
package model

type PortRecord struct {
	Protocol       string `json:"protocol"`
	LocalAddress   string `json:"localAddress"`
	LocalPort      uint32 `json:"localPort"`
	RemoteAddress  string `json:"remoteAddress,omitempty"`
	RemotePort     uint32 `json:"remotePort,omitempty"`
	State          string `json:"state,omitempty"`
	PID            int32  `json:"pid"`
	ProcessName    string `json:"processName"`
	ExecutablePath string `json:"executablePath,omitempty"`
	CommandLine    string `json:"commandLine,omitempty"`
	IsNode         bool   `json:"isNode"`
	NodeReason     string `json:"nodeReason,omitempty"`
	FirstSeenUnix  int64  `json:"firstSeenUnix"`
	LastSeenUnix   int64  `json:"lastSeenUnix"`
}
```

- [ ] **Step 4: Wire a minimal `main.go` that starts and logs a localhost address**

```go
func main() {
	log.Println("portwatch starting on http://127.0.0.1:43117")
}
```

- [ ] **Step 5: Run formatting and compile check**

Run: `gofmt -w cmd/portwatch/main.go internal/model/port_record.go && go test ./...`
Expected: formatting succeeds and tests/build pass with no packages failing

- [ ] **Step 6: Commit**

```bash
git add go.mod cmd/portwatch/main.go internal/model/port_record.go README.md
git commit -m "chore: bootstrap local port monitor app"
```

### Task 2: Implement Node.js Detection Heuristics

**Files:**
- Create: `internal/detect/node.go`
- Create: `internal/detect/node_test.go`
- Modify: `internal/model/port_record.go`

- [ ] **Step 1: Write failing tests for Node detection cases**

```go
func TestDetectNodeProcess(t *testing.T) {
	tests := []struct {
		name        string
		processName string
		commandLine string
		wantNode    bool
	}{
		{name: "node exe", processName: "node.exe", wantNode: true},
		{name: "next dev", processName: "node.exe", commandLine: "node node_modules/next/dist/bin/next dev", wantNode: true},
		{name: "vite via pnpm", processName: "pnpm.exe", commandLine: "pnpm vite", wantNode: true},
		{name: "python", processName: "python.exe", commandLine: "python -m http.server", wantNode: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := DetectNode(tt.processName, tt.commandLine)
			if got != tt.wantNode {
				t.Fatalf("DetectNode() = %v, want %v", got, tt.wantNode)
			}
		})
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/detect -run TestDetectNodeProcess -v`
Expected: FAIL because `DetectNode` is not implemented yet

- [ ] **Step 3: Implement minimal detection logic**

```go
func DetectNode(processName, commandLine string) (bool, string) {
	name := strings.ToLower(processName)
	cmd := strings.ToLower(commandLine)

	switch {
	case strings.Contains(name, "node"):
		return true, "process-name"
	case strings.Contains(cmd, "node ") || strings.Contains(cmd, "node.exe"):
		return true, "command-line-node"
	case strings.Contains(cmd, "npm ") || strings.Contains(cmd, "pnpm ") || strings.Contains(cmd, "yarn "):
		return true, "node-tooling"
	case strings.Contains(cmd, "next dev") || strings.Contains(cmd, "vite") || strings.Contains(cmd, "tsx") || strings.Contains(cmd, "nodemon"):
		return true, "js-dev-server"
	default:
		return false, ""
	}
}
```

- [ ] **Step 4: Re-run the detection tests**

Run: `go test ./internal/detect -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/detect/node.go internal/detect/node_test.go internal/model/port_record.go
git commit -m "feat: detect node-related processes"
```

### Task 3: Implement Windows Socket Collection and Process Enrichment

**Files:**
- Create: `internal/collector/windows/tables.go`
- Create: `internal/collector/windows/tables_test.go`
- Create: `internal/process/service.go`
- Create: `internal/process/service_test.go`

- [ ] **Step 1: Write parser tests for table-to-model conversion using fixture rows**

Focus on turning raw Windows table entries into normalized address/port/state records without requiring live kernel calls.

```go
func TestNormalizeTCPRow(t *testing.T) {
	row := tcpRowFixture(3000, "0.0.0.0", 5173, "LISTEN")
	record := normalizeTCPRow(row)
	if record.PID != 3000 || record.LocalPort != 5173 || record.State != "LISTEN" {
		t.Fatalf("unexpected record: %+v", record)
	}
}
```

- [ ] **Step 2: Run the collector tests to verify they fail**

Run: `go test ./internal/collector/windows -run TestNormalizeTCPRow -v`
Expected: FAIL because collector helpers are not implemented yet

- [ ] **Step 3: Implement Windows table access behind a collector interface**

Use `GetExtendedTcpTable` and `GetExtendedUdpTable` via `golang.org/x/sys/windows`. Keep syscall wrappers isolated so parsing stays testable.

- [ ] **Step 4: Write failing tests for process enrichment and kill abstraction**

```go
func TestLookupProcessInfo(t *testing.T) {
	fake := fakeAccessor{
		name: "node.exe",
		exe:  `C:\Program Files\nodejs\node.exe`,
		cmd:  `node server.js`,
	}
	svc := Service{Accessor: fake}
	info, err := svc.Lookup(4242)
	if err != nil || info.ProcessName != "node.exe" {
		t.Fatalf("Lookup() error=%v info=%+v", err, info)
	}
}
```

- [ ] **Step 5: Implement `Lookup` and `Kill` on the process service**

Use `gopsutil/process` in the real accessor. For `Kill`, terminate the owning PID and return a structured result with status and message. Do not add tree-kill behavior in v1.

- [ ] **Step 6: Re-run collector and process tests**

Run: `go test ./internal/collector/windows ./internal/process -v`
Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add internal/collector/windows/tables.go internal/collector/windows/tables_test.go internal/process/service.go internal/process/service_test.go go.mod go.sum
git commit -m "feat: collect windows ports and enrich processes"
```

### Task 4: Add Snapshot Polling and Event Diffing

**Files:**
- Create: `internal/snapshot/service.go`
- Create: `internal/snapshot/service_test.go`
- Modify: `internal/model/port_record.go`

- [ ] **Step 1: Write failing tests for first-seen, last-seen, and open/close events**

```go
func TestBuildNextSnapshotCreatesOpenAndCloseEvents(t *testing.T) {
	prev := []model.PortRecord{{PID: 1, LocalPort: 3000, Protocol: "tcp"}}
	next := []model.PortRecord{{PID: 2, LocalPort: 5173, Protocol: "tcp"}}

	state := NewService(10)
	state.current = prev
	updated, events := state.BuildNextSnapshot(next, time.Unix(100, 0))

	if len(updated) != 1 || len(events) != 2 {
		t.Fatalf("updated=%d events=%d", len(updated), len(events))
	}
}
```

- [ ] **Step 2: Run the snapshot tests to verify failure**

Run: `go test ./internal/snapshot -run TestBuildNextSnapshotCreatesOpenAndCloseEvents -v`
Expected: FAIL because snapshot service is not implemented yet

- [ ] **Step 3: Implement snapshot state, record identity, and event ring buffer**

Identity key should be protocol + local address + local port + pid. Preserve `FirstSeenUnix` for surviving records and update `LastSeenUnix` on every refresh.

- [ ] **Step 4: Re-run the snapshot tests**

Run: `go test ./internal/snapshot -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/snapshot/service.go internal/snapshot/service_test.go internal/model/port_record.go
git commit -m "feat: track port snapshots and events"
```

### Task 5: Build the Local API, Including Process Kill

**Files:**
- Create: `internal/httpapi/server.go`
- Create: `internal/httpapi/ports_handler.go`
- Create: `internal/httpapi/events_handler.go`
- Create: `internal/httpapi/process_handler.go`
- Create: `internal/httpapi/httpapi_test.go`

- [ ] **Step 1: Write failing API tests for the three core routes**

```go
func TestKillProcessHandler(t *testing.T) {
	proc := fakeProcessService{killResult: KillResult{PID: 4242, Killed: true}}
	srv := NewServer(fakeSnapshotService{}, proc)
	req := httptest.NewRequest(http.MethodPost, "/api/processes/4242/kill", nil)
	rr := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
}
```

- [ ] **Step 2: Run the API tests to verify failure**

Run: `go test ./internal/httpapi -run TestKillProcessHandler -v`
Expected: FAIL because server and handlers are not implemented yet

- [ ] **Step 3: Implement the router and read-only endpoints**

Expose:
- `GET /api/ports`
- `GET /api/events`

Bind the server to `127.0.0.1` only.

- [ ] **Step 4: Implement `POST /api/processes/{pid}/kill`**

Return JSON in this shape:

```json
{
  "pid": 4242,
  "killed": true,
  "message": "process terminated"
}
```

If the process no longer exists, return `404`. If termination is denied by the OS, return `403` or `500` with a clear message.

- [ ] **Step 5: Re-run the API tests**

Run: `go test ./internal/httpapi -v`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add internal/httpapi/server.go internal/httpapi/ports_handler.go internal/httpapi/events_handler.go internal/httpapi/process_handler.go internal/httpapi/httpapi_test.go
git commit -m "feat: expose local monitoring and process control api"
```

### Task 6: Build the Embedded Web UI

**Files:**
- Create: `web/static/index.html`
- Create: `web/static/app.js`
- Create: `web/static/styles.css`
- Create: `web/embed.go`
- Modify: `cmd/portwatch/main.go`

- [ ] **Step 1: Write the static shell with filter controls and a results table**

Include:
- search input
- Node-only toggle
- listening-only toggle
- refresh indicator
- events panel
- row-level `Kill` button

- [ ] **Step 2: Write the client-side rendering tests or fixture-driven DOM assertions if a JS test runner is added**

If you avoid a JS test runner in v1, document that the UI will be validated through API tests plus manual QA.

- [ ] **Step 3: Implement polling and rendering in `app.js`**

Behavior:
- refresh `/api/ports` every 1500 ms
- refresh `/api/events` every 3000 ms
- filter in-memory rows by search term and toggles
- on `Kill` click, show a confirmation dialog with PID and process name
- on confirm, call `POST /api/processes/{pid}/kill`, then refresh data

- [ ] **Step 4: Embed static files into the Go binary and serve them**

```go
//go:embed static/*
var staticFS embed.FS
```

- [ ] **Step 5: Manually verify the UI flow**

Run:
- `go run ./cmd/portwatch`
- open `http://127.0.0.1:43117`
- start a sample Node server on another terminal
- verify it appears with a Node badge
- use `Kill` and verify the process exits and disappears on refresh

- [ ] **Step 6: Commit**

```bash
git add web/static/index.html web/static/app.js web/static/styles.css web/embed.go cmd/portwatch/main.go
git commit -m "feat: add embedded local ui for port monitoring"
```

### Task 7: Add Integration Tests and Packaging

**Files:**
- Create: `tests/integration/node_port_detection_test.go`
- Create: `tests/integration/kill_process_test.go`
- Modify: `README.md`

- [ ] **Step 1: Write the Node integration test**

Spawn a short-lived Node HTTP server, wait for the collector to observe it, and assert that at least one port row has `IsNode == true` for the spawned PID.

- [ ] **Step 2: Write the process kill integration test**

Spawn a harmless long-running child process, call the process service `Kill`, and verify the child exits within a timeout.

- [ ] **Step 3: Run integration tests**

Run: `go test ./tests/integration -v`
Expected: PASS on Windows with Node installed for the Node-specific test

- [ ] **Step 4: Add build and run instructions to the README**

Include:
- Go installation requirement for building from source
- Node installation requirement only for the optional Node integration test
- `go build -o portwatch.exe ./cmd/portwatch`
- how to run the produced executable

- [ ] **Step 5: Run full verification**

Run: `go test ./... && go build -o portwatch.exe ./cmd/portwatch`
Expected: all tests pass and `portwatch.exe` is produced

- [ ] **Step 6: Commit**

```bash
git add tests/integration/node_port_detection_test.go tests/integration/kill_process_test.go README.md
git commit -m "test: verify node detection and process termination flows"
```

## Notes and Constraints

- Bind HTTP only to `127.0.0.1`; do not expose this on the LAN.
- Do not add remote telemetry, authentication, or a database in v1.
- Keep process termination explicit and user-confirmed. Never auto-kill.
- If a process exits between selection and kill request, surface that cleanly instead of retrying.
- Avoid elevated-only features in v1. If admin rights are required for some system processes, show an explanatory error.

## Execution Order

Implement tasks in order. Do not start the UI before the collector, process service, and API contracts are stable.

## Definition of Done

- The app runs locally as a Windows executable or via `go run`
- The UI lists current ports and owning processes
- Node-related processes are clearly identified
- Recent port open/close events are visible
- The user can terminate a selected process from the UI with confirmation
- `go test ./...` passes
- `go build -o portwatch.exe ./cmd/portwatch` succeeds
