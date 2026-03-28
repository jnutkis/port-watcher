package main

import (
	"context"
	"errors"
	"sync/atomic"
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

func TestAppStartupUsesStartupContextForPollerLifecycle(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	app := NewApp(snapshot.NewService(10), &fakeAppProcessService{})
	app.pollEvery = time.Hour
	app.logf = func(string, ...any) {}
	firstRefresh := make(chan struct{})
	var refreshCalls atomic.Int32
	app.refreshFn = func(time.Time) ([]model.PortRecord, []snapshot.Event, error) {
		if refreshCalls.Add(1) == 1 {
			close(firstRefresh)
		}
		return nil, nil, nil
	}

	app.startup(ctx)
	defer app.shutdown(context.Background())
	pollDone := app.pollDone
	if pollDone == nil {
		t.Fatal("startup did not register poller completion channel")
	}

	select {
	case <-firstRefresh:
	case <-time.After(250 * time.Millisecond):
		t.Fatal("poller did not perform initial refresh")
	}

	cancel()
	select {
	case <-pollDone:
	case <-time.After(250 * time.Millisecond):
		t.Fatal("poller did not stop after startup context cancel")
	}

	if got := refreshCalls.Load(); got != 1 {
		t.Fatalf("refresh call count after startup context cancel = %d, want 1", got)
	}
}

func TestAppShutdownDoesNotBlockForeverOnStalledRefresh(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	app := NewApp(snapshot.NewService(10), &fakeAppProcessService{})
	app.pollEvery = time.Hour
	app.logf = func(string, ...any) {}
	refreshEntered := make(chan struct{})
	refreshRelease := make(chan struct{})
	refreshExited := make(chan struct{})
	app.refreshFn = func(time.Time) ([]model.PortRecord, []snapshot.Event, error) {
		close(refreshEntered)
		defer close(refreshExited)
		<-refreshRelease
		return nil, nil, nil
	}

	app.startup(ctx)

	select {
	case <-refreshEntered:
	case <-time.After(250 * time.Millisecond):
		t.Fatal("poller did not enter refresh")
	}

	shutdownDone := make(chan struct{})
	go func() {
		app.shutdown(context.Background())
		close(shutdownDone)
	}()

	select {
	case <-shutdownDone:
	case <-time.After(250 * time.Millisecond):
		close(refreshRelease)
		<-shutdownDone
		t.Fatal("shutdown blocked while refresh was stalled")
	}

	close(refreshRelease)
	select {
	case <-refreshExited:
	case <-time.After(250 * time.Millisecond):
		t.Fatal("stalled refresh did not exit after release")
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

func TestAppGetPortsReturnsLiveEnoughDataAfterRefresh(t *testing.T) {
	t.Parallel()

	now := time.Unix(200, 0)
	record := model.PortRecord{
		Protocol:     "tcp",
		LocalAddress: "127.0.0.1",
		LocalPort:    43117,
		PID:          4242,
	}
	collector := &fakeAppCollector{records: []model.PortRecord{record}}
	snapSvc := snapshot.NewService(10)
	snapSvc.Collector = collector
	app := NewApp(snapSvc, &fakeAppProcessService{})
	app.now = func() time.Time { return now }
	app.refreshFn = snapSvc.Refresh

	ports, err := app.GetPorts()
	if err != nil {
		t.Fatalf("GetPorts() before refresh error = %v", err)
	}
	if len(ports) != 0 {
		t.Fatalf("len(ports) before refresh = %d, want 0", len(ports))
	}

	app.refreshOnce()

	ports, err = app.GetPorts()
	if err != nil {
		t.Fatalf("GetPorts() after refresh error = %v", err)
	}
	if collector.calls != 1 {
		t.Fatalf("collector calls = %d, want 1", collector.calls)
	}
	if len(ports) != 1 {
		t.Fatalf("len(ports) after refresh = %d, want 1", len(ports))
	}
	if ports[0].LocalPort != record.LocalPort || ports[0].PID != record.PID {
		t.Fatalf("GetPorts() after refresh = %+v, want refreshed record %+v", ports, record)
	}
	if ports[0].LastSeenUnix != now.Unix() {
		t.Fatalf("GetPorts() after refresh last seen = %d, want %d", ports[0].LastSeenUnix, now.Unix())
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

func TestAppGetEventsReturnsRecentEventsInExpectedOrder(t *testing.T) {
	t.Parallel()

	closedRecord := model.PortRecord{
		Protocol:     "tcp",
		LocalAddress: "127.0.0.1",
		LocalPort:    3000,
		PID:          99,
	}
	openedRecord := model.PortRecord{
		Protocol:     "tcp",
		LocalAddress: "127.0.0.1",
		LocalPort:    5173,
		PID:          42,
	}
	snapSvc := snapshot.NewService(2)
	snapSvc.BuildNextSnapshot([]model.PortRecord{closedRecord}, time.Unix(100, 0))
	snapSvc.BuildNextSnapshot([]model.PortRecord{openedRecord}, time.Unix(200, 0))
	app := NewApp(snapSvc, &fakeAppProcessService{})

	events, err := app.GetEvents()
	if err != nil {
		t.Fatalf("GetEvents() error = %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("len(events) = %d, want 2", len(events))
	}
	if events[0].Type != snapshot.EventTypeClosed || events[0].Record.LocalPort != closedRecord.LocalPort || events[0].SeenUnix != 200 {
		t.Fatalf("GetEvents() first event = %+v, want closed event for port %d at 200", events[0], closedRecord.LocalPort)
	}
	if events[1].Type != snapshot.EventTypeOpened || events[1].Record.LocalPort != openedRecord.LocalPort || events[1].SeenUnix != 200 {
		t.Fatalf("GetEvents() second event = %+v, want opened event for port %d at 200", events[1], openedRecord.LocalPort)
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

type fakeAppCollector struct {
	records []model.PortRecord
	err     error
	calls   int
}

func (f *fakeAppCollector) Collect() ([]model.PortRecord, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	records := make([]model.PortRecord, len(f.records))
	copy(records, f.records)
	return records, nil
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
