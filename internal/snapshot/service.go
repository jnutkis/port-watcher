package snapshot

import (
	"errors"
	"sync"
	"time"

	"github.com/james/node-port-manager/internal/model"
)

const (
	EventTypeOpened = "opened"
	EventTypeClosed = "closed"
)

var ErrCollectorNotConfigured = errors.New("snapshot collector not configured")

type Collector interface {
	Collect() ([]model.PortRecord, error)
}

type Event struct {
	Type     string           `json:"type"`
	Record   model.PortRecord `json:"record"`
	SeenUnix int64            `json:"seenUnix"`
}

type Service struct {
	Collector  Collector
	mu         sync.RWMutex
	current    []model.PortRecord
	recent     []Event
	eventLimit int
}

func NewService(eventLimit int) *Service {
	if eventLimit < 0 {
		eventLimit = 0
	}
	return &Service{eventLimit: eventLimit}
}

func (s *Service) BuildNextSnapshot(next []model.PortRecord, now time.Time) ([]model.PortRecord, []Event) {
	nowUnix := now.Unix()
	s.mu.Lock()
	defer s.mu.Unlock()

	previous := normalizeRecords(s.current)
	incoming := normalizeRecords(next)

	previousByKey := make(map[string]model.PortRecord, len(previous))
	for _, record := range previous {
		previousByKey[record.IdentityKey()] = record
	}

	updated := make([]model.PortRecord, 0, len(incoming))
	nextByKey := make(map[string]model.PortRecord, len(incoming))
	for _, record := range incoming {
		key := record.IdentityKey()
		if previous, ok := previousByKey[key]; ok && previous.FirstSeenUnix != 0 {
			record.FirstSeenUnix = previous.FirstSeenUnix
		} else if record.FirstSeenUnix == 0 {
			record.FirstSeenUnix = nowUnix
		}
		record.LastSeenUnix = nowUnix
		updated = append(updated, record)
		nextByKey[key] = record
	}

	events := make([]Event, 0)
	for _, record := range previous {
		if _, ok := nextByKey[record.IdentityKey()]; !ok {
			events = append(events, Event{Type: EventTypeClosed, Record: record, SeenUnix: nowUnix})
		}
	}
	for _, record := range updated {
		if _, ok := previousByKey[record.IdentityKey()]; !ok {
			events = append(events, Event{Type: EventTypeOpened, Record: record, SeenUnix: nowUnix})
		}
	}

	s.current = cloneRecords(updated)
	s.appendEventsLocked(events)

	return cloneRecords(updated), cloneEvents(events)
}

func (s *Service) Refresh(now time.Time) ([]model.PortRecord, []Event, error) {
	collector := s.collector()
	if collector == nil {
		return nil, nil, ErrCollectorNotConfigured
	}

	records, err := collector.Collect()
	if err != nil {
		return nil, nil, err
	}

	updated, events := s.BuildNextSnapshot(records, now)
	return updated, events, nil
}

func (s *Service) Current() []model.PortRecord {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneRecords(s.current)
}

func (s *Service) RecentEvents() []Event {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneEvents(s.recent)
}

func (s *Service) collector() Collector {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.Collector
}

func (s *Service) appendEventsLocked(events []Event) {
	if s == nil || s.eventLimit <= 0 || len(events) == 0 {
		return
	}

	s.recent = append(s.recent, cloneEvents(events)...)
	if overflow := len(s.recent) - s.eventLimit; overflow > 0 {
		s.recent = append([]Event(nil), s.recent[overflow:]...)
	}
}

func cloneRecords(records []model.PortRecord) []model.PortRecord {
	if len(records) == 0 {
		return nil
	}
	cloned := make([]model.PortRecord, len(records))
	copy(cloned, records)
	return cloned
}

func cloneEvents(events []Event) []Event {
	if len(events) == 0 {
		return nil
	}
	cloned := make([]Event, len(events))
	copy(cloned, events)
	return cloned
}

func normalizeRecords(records []model.PortRecord) []model.PortRecord {
	if len(records) == 0 {
		return nil
	}

	normalized := make([]model.PortRecord, 0, len(records))
	seen := make(map[string]struct{}, len(records))
	for _, record := range records {
		key := record.IdentityKey()
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		normalized = append(normalized, record)
	}
	return normalized
}
