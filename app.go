package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/james/node-port-manager/internal/collector/windows"
	"github.com/james/node-port-manager/internal/detect"
	"github.com/james/node-port-manager/internal/model"
	"github.com/james/node-port-manager/internal/process"
	"github.com/james/node-port-manager/internal/snapshot"
)

const defaultPollInterval = 1500 * time.Millisecond

const defaultPollShutdownTimeout = 100 * time.Millisecond

var (
	ErrSnapshotServiceNotConfigured = errors.New("snapshot service not configured")
	ErrProcessServiceNotConfigured  = errors.New("process service not configured")
	ErrInvalidPID                   = errors.New("invalid pid")
	ErrMissingObservedIdentity      = errors.New("missing observed process identity")
	ErrStaleProcessObservation      = errors.New("process observation is no longer current")
)

type snapshotService interface {
	Current() []model.PortRecord
	RecentEvents() []snapshot.Event
	Refresh(now time.Time) ([]model.PortRecord, []snapshot.Event, error)
}

type processKiller interface {
	Kill(pid int32) process.KillResult
}

type App struct {
	ctx         context.Context
	snapshotSvc snapshotService
	processSvc  processKiller
	refreshFn   func(time.Time) ([]model.PortRecord, []snapshot.Event, error)
	pollEvery   time.Duration
	pollTimeout time.Duration
	now         func() time.Time
	logf        func(string, ...any)

	mu         sync.Mutex
	pollCancel context.CancelFunc
	pollDone   chan struct{}
}

func NewApp(snapshotSvc snapshotService, processSvc processKiller) *App {
	return &App{
		snapshotSvc: snapshotSvc,
		processSvc:  processSvc,
		now:         time.Now,
		pollTimeout: defaultPollShutdownTimeout,
		logf:        log.Printf,
	}
}

// newDesktopApp assembles the primary Wails runtime bridge and poller wiring.
func newDesktopApp() *App {
	procSvc := process.NewService()
	collector := &enrichingCollector{
		collector: windows.NewService(),
		lookupSvc: procSvc,
	}

	snapSvc := snapshot.NewService(100)
	snapSvc.Collector = collector

	app := NewApp(snapSvc, procSvc)
	app.refreshFn = snapSvc.Refresh
	app.pollEvery = defaultPollInterval
	return app
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.startPoller(ctx)
}

func (a *App) shutdown(context.Context) {
	a.stopPoller()
}

func (a *App) GetPorts() ([]model.PortRecord, error) {
	if a == nil || a.snapshotSvc == nil {
		return nil, ErrSnapshotServiceNotConfigured
	}
	return a.snapshotSvc.Current(), nil
}

func (a *App) GetEvents() ([]snapshot.Event, error) {
	if a == nil || a.snapshotSvc == nil {
		return nil, ErrSnapshotServiceNotConfigured
	}
	return a.snapshotSvc.RecentEvents(), nil
}

func (a *App) KillProcess(pid int32, observedIdentity string) (process.KillResult, error) {
	if a == nil || a.processSvc == nil {
		return process.KillResult{}, ErrProcessServiceNotConfigured
	}
	if a.snapshotSvc == nil {
		return process.KillResult{}, ErrSnapshotServiceNotConfigured
	}
	if pid <= 0 {
		return process.KillResult{}, ErrInvalidPID
	}
	if observedIdentity == "" {
		return process.KillResult{}, ErrMissingObservedIdentity
	}
	if !matchesCurrentObservation(a.snapshotSvc.Current(), pid, observedIdentity) {
		return process.KillResult{}, ErrStaleProcessObservation
	}
	return a.processSvc.Kill(pid), nil
}

func (a *App) startPoller(parent context.Context) {
	if a == nil || a.refreshFn == nil || a.pollEvery <= 0 {
		return
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.pollCancel != nil {
		return
	}

	if parent == nil {
		parent = context.Background()
	}

	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	a.pollCancel = cancel
	a.pollDone = done

	go a.runPoller(ctx, done)
}

func (a *App) stopPoller() {
	if a == nil {
		return
	}

	a.mu.Lock()
	cancel := a.pollCancel
	done := a.pollDone
	a.pollCancel = nil
	a.pollDone = nil
	a.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		timeout := a.pollTimeout
		if timeout <= 0 {
			timeout = defaultPollShutdownTimeout
		}

		timer := time.NewTimer(timeout)
		defer timer.Stop()

		select {
		case <-done:
		case <-timer.C:
			if a.logf != nil {
				a.logf("poller shutdown timed out after %s", timeout)
			}
		}
	}
}

func (a *App) runPoller(ctx context.Context, done chan struct{}) {
	defer close(done)

	a.refreshOnce()

	ticker := time.NewTicker(a.pollEvery)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.refreshOnce()
		}
	}
}

func (a *App) refreshOnce() {
	if a == nil || a.refreshFn == nil {
		return
	}

	clock := a.now
	if clock == nil {
		clock = time.Now
	}

	if _, _, err := a.refreshFn(clock()); err != nil && a.logf != nil {
		a.logf("refresh error: %v", err)
	}
}

func matchesCurrentObservation(records []model.PortRecord, pid int32, observedIdentity string) bool {
	for _, record := range records {
		if record.PID == pid && observedIdentityForRecord(record) == observedIdentity {
			return true
		}
	}
	return false
}

func observedIdentityForRecord(record model.PortRecord) string {
	return fmt.Sprintf("%s|%d", record.IdentityKey(), record.FirstSeenUnix)
}

type enrichingCollector struct {
	collector interface {
		Collect() ([]model.PortRecord, error)
	}
	lookupSvc interface {
		Lookup(pid int32) (process.Info, error)
	}
}

func (e *enrichingCollector) Collect() ([]model.PortRecord, error) {
	records, err := e.collector.Collect()
	if err != nil {
		return nil, err
	}

	for i := range records {
		e.enrich(&records[i])
	}

	return records, nil
}

func (e *enrichingCollector) enrich(record *model.PortRecord) {
	if e == nil || e.lookupSvc == nil {
		return
	}

	info, err := e.lookupSvc.Lookup(record.PID)
	if err != nil {
		record.ProcessName = fmt.Sprintf("PID %d", record.PID)
		return
	}

	record.ProcessName = info.ProcessName
	record.ExecutablePath = info.ExecutablePath
	record.CommandLine = info.CommandLine

	isNode, reason := detect.DetectNode(info.ProcessName, info.CommandLine)
	record.IsNode = isNode
	record.NodeReason = reason
}
