package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/james/node-port-manager/internal/model"
	"github.com/james/node-port-manager/internal/process"
	"github.com/james/node-port-manager/internal/snapshot"
)

func TestAppStartupStoresContext(t *testing.T) {
	t.Parallel()

	app := NewApp(snapshot.NewService(10), &fakeAppProcessService{})
	ctx := context.WithValue(context.Background(), appContextKey("test"), "value")

	app.startup(ctx)

	if app.ctx != ctx {
		t.Fatalf("startup() context = %v, want %v", app.ctx, ctx)
	}
}

func TestAppGetPortsReturnsSnapshotState(t *testing.T) {
	t.Parallel()

	snapSvc := snapshot.NewService(10)
	snapSvc.BuildNextSnapshot([]model.PortRecord{{
		Protocol:     "tcp",
		LocalAddress: "127.0.0.1",
		LocalPort:    5173,
		PID:          42,
	}}, time.Unix(100, 0))
	app := NewApp(snapSvc, &fakeAppProcessService{})

	ports, err := app.GetPorts()
	if err != nil {
		t.Fatalf("GetPorts() error = %v", err)
	}
	if len(ports) != 1 {
		t.Fatalf("len(ports) = %d, want 1", len(ports))
	}
	if ports[0].LocalPort != 5173 || ports[0].PID != 42 {
		t.Fatalf("GetPorts() = %+v, want record for port 5173 pid 42", ports)
	}
}

func TestAppGetEventsReturnsRecentEvents(t *testing.T) {
	t.Parallel()

	snapSvc := snapshot.NewService(10)
	snapSvc.BuildNextSnapshot([]model.PortRecord{{
		Protocol:     "tcp",
		LocalAddress: "127.0.0.1",
		LocalPort:    3000,
		PID:          99,
	}}, time.Unix(123, 0))
	app := NewApp(snapSvc, &fakeAppProcessService{})

	events, err := app.GetEvents()
	if err != nil {
		t.Fatalf("GetEvents() error = %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("len(events) = %d, want 1", len(events))
	}
	if events[0].Type != snapshot.EventTypeOpened || events[0].Record.LocalPort != 3000 {
		t.Fatalf("GetEvents() = %+v, want opened event for port 3000", events)
	}
}

func TestAppKillProcessValidatesObservedIdentityBeforeDelegating(t *testing.T) {
	t.Parallel()

	record := model.PortRecord{
		Protocol:      "tcp",
		LocalAddress:  "127.0.0.1",
		LocalPort:     43117,
		PID:           4242,
		FirstSeenUnix: 777,
	}
	snapSvc := snapshot.NewService(10)
	snapSvc.BuildNextSnapshot([]model.PortRecord{record}, time.Unix(777, 0))
	procSvc := &fakeAppProcessService{
		killResult: process.KillResult{PID: 4242, Killed: true, Status: "terminated", Message: "process terminated"},
	}
	app := NewApp(snapSvc, procSvc)

	result, err := app.KillProcess(4242, observedIdentityForRecord(record))
	if err != nil {
		t.Fatalf("KillProcess() error = %v", err)
	}
	if procSvc.killCalls != 1 {
		t.Fatalf("killCalls = %d, want 1", procSvc.killCalls)
	}
	if result.Status != "terminated" || !result.Killed {
		t.Fatalf("KillProcess() result = %+v, want terminated kill result", result)
	}
	if procSvc.lastPID != 4242 {
		t.Fatalf("lastPID = %d, want 4242", procSvc.lastPID)
	}
}

func TestAppKillProcessRejectsStaleObservedIdentity(t *testing.T) {
	t.Parallel()

	record := model.PortRecord{
		Protocol:      "tcp",
		LocalAddress:  "127.0.0.1",
		LocalPort:     43117,
		PID:           4242,
		FirstSeenUnix: 999,
	}
	snapSvc := snapshot.NewService(10)
	snapSvc.BuildNextSnapshot([]model.PortRecord{record}, time.Unix(999, 0))
	procSvc := &fakeAppProcessService{}
	app := NewApp(snapSvc, procSvc)

	_, err := app.KillProcess(4242, "tcp|127.0.0.1|43117|4242|123")
	if !errors.Is(err, ErrStaleProcessObservation) {
		t.Fatalf("KillProcess() error = %v, want %v", err, ErrStaleProcessObservation)
	}
	if procSvc.killCalls != 0 {
		t.Fatalf("killCalls = %d, want 0", procSvc.killCalls)
	}
}

type appContextKey string

type fakeAppProcessService struct {
	killResult process.KillResult
	lastPID    int32
	killCalls  int
}

func (f *fakeAppProcessService) Kill(pid int32) process.KillResult {
	f.killCalls++
	f.lastPID = pid
	result := f.killResult
	if result.PID == 0 {
		result.PID = pid
	}
	return result
}

func (f fakeAppProcessService) Lookup(int32) (process.Info, error) {
	return process.Info{}, nil
}
