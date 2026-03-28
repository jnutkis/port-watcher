package snapshot

import (
	"sync"
	"testing"
	"time"

	"github.com/james/node-port-manager/internal/model"
)

func TestBuildNextSnapshotSetsFirstSeenForNewRecords(t *testing.T) {
	now := time.Unix(100, 0)
	service := NewService(10)

	updated, events := service.BuildNextSnapshot([]model.PortRecord{{
		Protocol:     "tcp",
		LocalAddress: "127.0.0.1",
		LocalPort:    3000,
		PID:          42,
	}}, now)

	if len(updated) != 1 {
		t.Fatalf("len(updated) = %d, want 1", len(updated))
	}
	if updated[0].FirstSeenUnix != now.Unix() {
		t.Fatalf("FirstSeenUnix = %d, want %d", updated[0].FirstSeenUnix, now.Unix())
	}
	if updated[0].LastSeenUnix != now.Unix() {
		t.Fatalf("LastSeenUnix = %d, want %d", updated[0].LastSeenUnix, now.Unix())
	}
	if len(events) != 1 {
		t.Fatalf("len(events) = %d, want 1", len(events))
	}
	if events[0].Type != EventTypeOpened {
		t.Fatalf("events[0].Type = %q, want %q", events[0].Type, EventTypeOpened)
	}
	if events[0].Record.FirstSeenUnix != now.Unix() {
		t.Fatalf("events[0].Record.FirstSeenUnix = %d, want %d", events[0].Record.FirstSeenUnix, now.Unix())
	}
}

func TestBuildNextSnapshotPreservesFirstSeenAndRefreshesLastSeen(t *testing.T) {
	now := time.Unix(100, 0)
	service := NewService(10)
	service.current = []model.PortRecord{{
		Protocol:      "tcp",
		LocalAddress:  "127.0.0.1",
		LocalPort:     3000,
		PID:           42,
		FirstSeenUnix: 80,
		LastSeenUnix:  90,
		State:         "LISTEN",
	}}

	updated, events := service.BuildNextSnapshot([]model.PortRecord{{
		Protocol:     "tcp",
		LocalAddress: "127.0.0.1",
		LocalPort:    3000,
		PID:          42,
		State:        "ESTABLISHED",
	}}, now)

	if len(events) != 0 {
		t.Fatalf("len(events) = %d, want 0", len(events))
	}
	if len(updated) != 1 {
		t.Fatalf("len(updated) = %d, want 1", len(updated))
	}
	if updated[0].FirstSeenUnix != 80 {
		t.Fatalf("FirstSeenUnix = %d, want 80", updated[0].FirstSeenUnix)
	}
	if updated[0].LastSeenUnix != now.Unix() {
		t.Fatalf("LastSeenUnix = %d, want %d", updated[0].LastSeenUnix, now.Unix())
	}
	if updated[0].State != "ESTABLISHED" {
		t.Fatalf("State = %q, want %q", updated[0].State, "ESTABLISHED")
	}
}

func TestBuildNextSnapshotCreatesOpenAndCloseEvents(t *testing.T) {
	now := time.Unix(100, 0)
	service := NewService(10)
	service.current = []model.PortRecord{{
		Protocol:      "tcp",
		LocalAddress:  "127.0.0.1",
		LocalPort:     3000,
		PID:           1,
		FirstSeenUnix: 90,
		LastSeenUnix:  99,
	}}

	updated, events := service.BuildNextSnapshot([]model.PortRecord{{
		Protocol:     "tcp",
		LocalAddress: "127.0.0.1",
		LocalPort:    5173,
		PID:          2,
	}}, now)

	if len(updated) != 1 {
		t.Fatalf("len(updated) = %d, want 1", len(updated))
	}
	if len(events) != 2 {
		t.Fatalf("len(events) = %d, want 2", len(events))
	}

	opened := findEvent(events, EventTypeOpened)
	closed := findEvent(events, EventTypeClosed)
	if opened == nil {
		t.Fatal("missing open event")
	}
	if closed == nil {
		t.Fatal("missing close event")
	}
	if opened.Record.LocalPort != 5173 || opened.Record.PID != 2 {
		t.Fatalf("unexpected open event record: %+v", opened.Record)
	}
	if closed.Record.LocalPort != 3000 || closed.Record.PID != 1 {
		t.Fatalf("unexpected close event record: %+v", closed.Record)
	}
}

func TestBuildNextSnapshotDeduplicatesIncomingRecordsByIdentity(t *testing.T) {
	now := time.Unix(100, 0)
	service := NewService(10)

	updated, events := service.BuildNextSnapshot([]model.PortRecord{
		{
			Protocol:      "tcp",
			LocalAddress:  "127.0.0.1",
			LocalPort:     3000,
			PID:           42,
			RemoteAddress: "10.0.0.1",
			RemotePort:    50000,
			State:         "LISTEN",
		},
		{
			Protocol:      "tcp",
			LocalAddress:  "127.0.0.1",
			LocalPort:     3000,
			PID:           42,
			RemoteAddress: "10.0.0.2",
			RemotePort:    50001,
			State:         "ESTABLISHED",
		},
	}, now)

	if len(updated) != 1 {
		t.Fatalf("len(updated) = %d, want 1", len(updated))
	}
	if len(events) != 1 {
		t.Fatalf("len(events) = %d, want 1", len(events))
	}
	if events[0].Type != EventTypeOpened {
		t.Fatalf("events[0].Type = %q, want %q", events[0].Type, EventTypeOpened)
	}
	if updated[0].RemoteAddress != "10.0.0.1" || updated[0].RemotePort != 50000 || updated[0].State != "LISTEN" {
		t.Fatalf("updated[0] = %+v, want first duplicate to win deterministically", updated[0])
	}
}

func TestBuildNextSnapshotDeduplicatesCurrentStateBeforeIdentityDiff(t *testing.T) {
	now := time.Unix(100, 0)
	service := NewService(10)
	service.current = []model.PortRecord{
		{
			Protocol:      "tcp",
			LocalAddress:  "127.0.0.1",
			LocalPort:     3000,
			PID:           42,
			RemoteAddress: "10.0.0.1",
			RemotePort:    50000,
			State:         "LISTEN",
			FirstSeenUnix: 80,
			LastSeenUnix:  90,
		},
		{
			Protocol:      "tcp",
			LocalAddress:  "127.0.0.1",
			LocalPort:     3000,
			PID:           42,
			RemoteAddress: "10.0.0.2",
			RemotePort:    50001,
			State:         "ESTABLISHED",
			FirstSeenUnix: 80,
			LastSeenUnix:  90,
		},
	}

	updated, events := service.BuildNextSnapshot([]model.PortRecord{{
		Protocol:      "tcp",
		LocalAddress:  "127.0.0.1",
		LocalPort:     3000,
		PID:           42,
		RemoteAddress: "10.0.0.3",
		RemotePort:    50002,
		State:         "CLOSE_WAIT",
	}}, now)

	if len(updated) != 1 {
		t.Fatalf("len(updated) = %d, want 1", len(updated))
	}
	if len(events) != 0 {
		t.Fatalf("len(events) = %d, want 0", len(events))
	}
	if updated[0].FirstSeenUnix != 80 {
		t.Fatalf("FirstSeenUnix = %d, want 80", updated[0].FirstSeenUnix)
	}
	if updated[0].LastSeenUnix != now.Unix() {
		t.Fatalf("LastSeenUnix = %d, want %d", updated[0].LastSeenUnix, now.Unix())
	}
}

func TestRefreshStoresRecentEventsInRingBuffer(t *testing.T) {
	collector := fakeCollector{snapshots: [][]model.PortRecord{
		{{Protocol: "tcp", LocalAddress: "127.0.0.1", LocalPort: 3000, PID: 1}},
		{{Protocol: "tcp", LocalAddress: "127.0.0.1", LocalPort: 5173, PID: 2}},
	}}
	service := NewService(2)
	service.Collector = &collector

	if _, _, err := service.Refresh(time.Unix(100, 0)); err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	if _, _, err := service.Refresh(time.Unix(200, 0)); err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}

	recent := service.RecentEvents()
	if len(recent) != 2 {
		t.Fatalf("len(recent) = %d, want 2", len(recent))
	}
	if recent[0].Type != EventTypeClosed || recent[1].Type != EventTypeOpened {
		t.Fatalf("unexpected recent events: %+v", recent)
	}
	current := service.Current()
	if len(current) != 1 || current[0].LocalPort != 5173 || current[0].PID != 2 {
		t.Fatalf("unexpected current snapshot: %+v", current)
	}
}

func TestServiceSupportsConcurrentReadsDuringSnapshotUpdates(t *testing.T) {
	service := NewService(8)
	service.BuildNextSnapshot([]model.PortRecord{{
		Protocol:     "tcp",
		LocalAddress: "127.0.0.1",
		LocalPort:    3000,
		PID:          41,
	}}, time.Unix(99, 0))

	const (
		writerIterations = 200
		readerCount      = 4
	)

	start := make(chan struct{})
	done := make(chan struct{})
	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < writerIterations; i++ {
			records := []model.PortRecord{{
				Protocol:     "tcp",
				LocalAddress: "127.0.0.1",
				LocalPort:    uint32(3000 + (i % 3)),
				PID:          int32(41 + (i % 2)),
			}}
			updated, events := service.BuildNextSnapshot(records, time.Unix(int64(100+i), 0))
			if len(updated) > 0 {
				updated[0].LocalPort = 65535
			}
			if len(events) > 0 {
				events[0].Type = "tampered"
			}
		}
		close(done)
	}()

	for i := 0; i < readerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for {
				select {
				case <-done:
					return
				default:
				}

				current := service.Current()
				if len(current) > 0 {
					_ = current[0].IdentityKey()
					current[0].LocalPort = 65535
				}

				recent := service.RecentEvents()
				if len(recent) > 0 {
					_ = recent[0].Record.IdentityKey()
					recent[0].Type = "tampered"
					recent[0].Record.LocalPort = 65535
				}
			}
		}()
	}

	close(start)
	wg.Wait()

	current := service.Current()
	if len(current) == 0 {
		t.Fatal("Current() returned no records after concurrent updates")
	}
	for _, record := range current {
		if record.LocalPort == 65535 {
			t.Fatalf("Current() exposed internal state to caller mutation: %+v", current)
		}
	}

	recent := service.RecentEvents()
	for _, event := range recent {
		if event.Type == "tampered" || event.Record.LocalPort == 65535 {
			t.Fatalf("RecentEvents() exposed internal state to caller mutation: %+v", recent)
		}
	}
}

func findEvent(events []Event, wantType string) *Event {
	for i := range events {
		if events[i].Type == wantType {
			return &events[i]
		}
	}
	return nil
}

type fakeCollector struct {
	snapshots [][]model.PortRecord
	index     int
}

func (f *fakeCollector) Collect() ([]model.PortRecord, error) {
	if f.index >= len(f.snapshots) {
		return nil, nil
	}
	snapshot := f.snapshots[f.index]
	f.index++
	return snapshot, nil
}
