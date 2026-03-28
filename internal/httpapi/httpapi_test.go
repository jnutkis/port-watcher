package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/james/node-port-manager/internal/model"
	"github.com/james/node-port-manager/internal/process"
	"github.com/james/node-port-manager/internal/snapshot"
)

func TestGetPortsHandler(t *testing.T) {
	t.Parallel()

	snapshots := fakeSnapshotService{
		current: []model.PortRecord{{
			Protocol:     "tcp",
			LocalAddress: "127.0.0.1",
			LocalPort:    3000,
			PID:          4242,
			ProcessName:  "node.exe",
			IsNode:       true,
		}},
	}
	srv := NewServer(snapshots, &fakeProcessService{})
	req := httptest.NewRequest(http.MethodGet, "/api/ports", nil)
	rr := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}
	if contentType := rr.Header().Get("Content-Type"); contentType != "application/json" {
		t.Fatalf("Content-Type = %q, want %q", contentType, "application/json")
	}

	var got []model.PortRecord
	decodeJSON(t, rr, &got)

	if len(got) != 1 {
		t.Fatalf("len(got) = %d, want 1", len(got))
	}
	if got[0].LocalPort != 3000 || got[0].PID != 4242 || !got[0].IsNode {
		t.Fatalf("unexpected ports payload: %+v", got)
	}
}

func TestGetPortsHandlerReturnsInternalServerErrorWhenSnapshotServiceMissing(t *testing.T) {
	t.Parallel()

	srv := NewServer(nil, &fakeProcessService{})
	req := httptest.NewRequest(http.MethodGet, "/api/ports", nil)
	rr := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d, body=%s", rr.Code, http.StatusInternalServerError, rr.Body.String())
	}

	var got map[string]string
	decodeJSON(t, rr, &got)
	if got["message"] == "" {
		t.Fatalf("message = empty, want JSON error body: %+v", got)
	}
}

func TestGetEventsHandler(t *testing.T) {
	t.Parallel()

	snapshots := fakeSnapshotService{
		recent: []snapshot.Event{{
			Type:     snapshot.EventTypeOpened,
			SeenUnix: 123,
			Record: model.PortRecord{
				Protocol:     "tcp",
				LocalAddress: "127.0.0.1",
				LocalPort:    5173,
				PID:          100,
			},
		}},
	}
	srv := NewServer(snapshots, &fakeProcessService{})
	req := httptest.NewRequest(http.MethodGet, "/api/events", nil)
	rr := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}

	var got []snapshot.Event
	decodeJSON(t, rr, &got)

	if len(got) != 1 {
		t.Fatalf("len(got) = %d, want 1", len(got))
	}
	if got[0].Type != snapshot.EventTypeOpened || got[0].Record.LocalPort != 5173 {
		t.Fatalf("unexpected events payload: %+v", got)
	}
}

func TestGetEventsHandlerReturnsInternalServerErrorWhenSnapshotServiceMissing(t *testing.T) {
	t.Parallel()

	srv := NewServer(nil, &fakeProcessService{})
	req := httptest.NewRequest(http.MethodGet, "/api/events", nil)
	rr := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d, body=%s", rr.Code, http.StatusInternalServerError, rr.Body.String())
	}

	var got map[string]string
	decodeJSON(t, rr, &got)
	if got["message"] == "" {
		t.Fatalf("message = empty, want JSON error body: %+v", got)
	}
}

func TestKillProcessHandler(t *testing.T) {
	t.Parallel()

	record := model.PortRecord{Protocol: "tcp", LocalAddress: "127.0.0.1", LocalPort: 3000, PID: 4242, FirstSeenUnix: 111}
	proc := &fakeProcessService{
		killResult: process.KillResult{PID: 4242, Killed: true, Status: "terminated", Message: "process terminated"},
	}
	srv := NewServer(fakeSnapshotService{current: []model.PortRecord{record}}, proc)
	req := newKillRequest("/api/processes/4242/kill", observedIdentityForRecord(record), "http://127.0.0.1:43117")
	rr := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}
	if proc.lastPID != 4242 {
		t.Fatalf("lastPID = %d, want 4242", proc.lastPID)
	}

	var got process.KillResult
	decodeJSON(t, rr, &got)

	if !got.Killed || got.Status != "terminated" || got.Message != "process terminated" {
		t.Fatalf("unexpected kill payload: %+v", got)
	}
}

func TestKillProcessHandlerMapsFailures(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		killResult process.KillResult
		wantStatus int
	}{
		{
			name:       "not found becomes 404",
			killResult: process.KillResult{PID: 99, Status: "not-found", Message: "process not found or already exited"},
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "denied becomes 403",
			killResult: process.KillResult{PID: 99, Status: "denied", Message: "access denied while terminating process"},
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "generic error becomes 500",
			killResult: process.KillResult{PID: 99, Status: "error", Message: "boom"},
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			record := model.PortRecord{Protocol: "tcp", LocalAddress: "127.0.0.1", LocalPort: 3000, PID: 99, FirstSeenUnix: 222}
			proc := &fakeProcessService{killResult: tt.killResult}
			srv := NewServer(fakeSnapshotService{current: []model.PortRecord{record}}, proc)
			req := newKillRequest("/api/processes/99/kill", observedIdentityForRecord(record), "http://127.0.0.1:43117")
			rr := httptest.NewRecorder()

			srv.Handler().ServeHTTP(rr, req)

			if rr.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d, body=%s", rr.Code, tt.wantStatus, rr.Body.String())
			}

			var got process.KillResult
			decodeJSON(t, rr, &got)
			if got.Status != tt.killResult.Status {
				t.Fatalf("Status = %q, want %q", got.Status, tt.killResult.Status)
			}
		})
	}
}

func TestKillProcessHandlerRejectsNonLocalOrigin(t *testing.T) {
	t.Parallel()

	record := model.PortRecord{Protocol: "tcp", LocalAddress: "127.0.0.1", LocalPort: 3000, PID: 4242, FirstSeenUnix: 333}
	proc := &fakeProcessService{}
	srv := NewServer(fakeSnapshotService{current: []model.PortRecord{record}}, proc)
	req := newKillRequest("/api/processes/4242/kill", observedIdentityForRecord(record), "http://evil.example")
	rr := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d, body=%s", rr.Code, http.StatusForbidden, rr.Body.String())
	}
	if proc.killCalls != 0 {
		t.Fatalf("killCalls = %d, want 0", proc.killCalls)
	}
}

func TestKillProcessHandlerRejectsMissingObservedIdentity(t *testing.T) {
	t.Parallel()

	record := model.PortRecord{Protocol: "tcp", LocalAddress: "127.0.0.1", LocalPort: 3000, PID: 4242, FirstSeenUnix: 444}
	proc := &fakeProcessService{}
	srv := NewServer(fakeSnapshotService{current: []model.PortRecord{record}}, proc)
	req := newKillRequest("/api/processes/4242/kill", "", "http://127.0.0.1:43117")
	rr := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d, body=%s", rr.Code, http.StatusBadRequest, rr.Body.String())
	}
	if proc.killCalls != 0 {
		t.Fatalf("killCalls = %d, want 0", proc.killCalls)
	}
}

func TestKillProcessHandlerRejectsStaleObservedIdentity(t *testing.T) {
	t.Parallel()

	record := model.PortRecord{Protocol: "tcp", LocalAddress: "127.0.0.1", LocalPort: 3000, PID: 4242, FirstSeenUnix: 555}
	proc := &fakeProcessService{}
	srv := NewServer(fakeSnapshotService{current: []model.PortRecord{record}}, proc)
	req := newKillRequest("/api/processes/4242/kill", "tcp|127.0.0.1|9999|4242", "http://127.0.0.1:43117")
	rr := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d, body=%s", rr.Code, http.StatusConflict, rr.Body.String())
	}
	if proc.killCalls != 0 {
		t.Fatalf("killCalls = %d, want 0", proc.killCalls)
	}
}

func TestKillProcessHandlerRejectsStaleObservedInstance(t *testing.T) {
	t.Parallel()

	record := model.PortRecord{Protocol: "tcp", LocalAddress: "127.0.0.1", LocalPort: 3000, PID: 4242, FirstSeenUnix: 777}
	proc := &fakeProcessService{}
	srv := NewServer(fakeSnapshotService{current: []model.PortRecord{record}}, proc)
	req := newKillRequest("/api/processes/4242/kill", "tcp|127.0.0.1|3000|4242|123", "http://127.0.0.1:43117")
	rr := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d, body=%s", rr.Code, http.StatusConflict, rr.Body.String())
	}
	if proc.killCalls != 0 {
		t.Fatalf("killCalls = %d, want 0", proc.killCalls)
	}
}

func TestKillProcessHandlerRejectsInvalidPIDs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		path string
	}{
		{name: "zero pid", path: "/api/processes/0/kill"},
		{name: "negative pid", path: "/api/processes/-1/kill"},
		{name: "non numeric pid", path: "/api/processes/not-a-number/kill"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			proc := &fakeProcessService{}
			srv := NewServer(fakeSnapshotService{}, proc)
			req := httptest.NewRequest(http.MethodPost, tt.path, nil)
			rr := httptest.NewRecorder()

			srv.Handler().ServeHTTP(rr, req)

			if rr.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d, body=%s", rr.Code, http.StatusBadRequest, rr.Body.String())
			}
			if proc.killCalls != 0 {
				t.Fatalf("killCalls = %d, want 0", proc.killCalls)
			}

			var got map[string]string
			decodeJSON(t, rr, &got)
			if got["message"] == "" {
				t.Fatalf("message = empty, want JSON error body: %+v", got)
			}
		})
	}
}

func decodeJSON(t *testing.T, rr *httptest.ResponseRecorder, target any) {
	t.Helper()

	if err := json.Unmarshal(rr.Body.Bytes(), target); err != nil {
		t.Fatalf("json.Unmarshal() error = %v; body=%s", err, rr.Body.String())
	}
}

func newKillRequest(path string, observedIdentity string, origin string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, path, nil)
	if observedIdentity != "" {
		req.Header.Set("X-Portwatch-Observed-Identity", observedIdentity)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	return req
}

type fakeSnapshotService struct {
	current []model.PortRecord
	recent  []snapshot.Event
}

func (f fakeSnapshotService) Current() []model.PortRecord {
	return append([]model.PortRecord(nil), f.current...)
}

func (f fakeSnapshotService) RecentEvents() []snapshot.Event {
	return append([]snapshot.Event(nil), f.recent...)
}

type fakeProcessService struct {
	killResult process.KillResult
	killErr    error
	lastPID    int32
	killCalls  int
}

func (f *fakeProcessService) Kill(pid int32) process.KillResult {
	f.killCalls++
	f.lastPID = pid
	if f.killErr != nil {
		return process.KillResult{PID: pid, Status: "error", Message: f.killErr.Error()}
	}
	result := f.killResult
	if result.PID == 0 {
		result.PID = pid
	}
	return result
}
