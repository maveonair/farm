package web_test

import (
	"context"
	"database/sql"
	"time"

	"github.com/maveonair/farm/internal/instance"
	"github.com/maveonair/farm/internal/reconcile"
	"github.com/maveonair/farm/internal/store"
)

// fakeStore is an in-memory store. It applies filters and paging like the
// SQLite store so tests can observe results instead of calls.
type fakeStore struct {
	err       error
	pools     []store.PoolData
	instances []instance.Instance
	events    []store.Event
	incidents []store.PoolIncident
}

func (s *fakeStore) Get(_ context.Context, id string) (instance.Instance, error) {
	if s.err != nil {
		return instance.Instance{}, s.err
	}
	for _, item := range s.instances {
		if item.ID == id {
			return item, nil
		}
	}
	return instance.Instance{}, sql.ErrNoRows
}

func (s *fakeStore) ListInstances(_ context.Context, filter store.InstanceFilter) ([]instance.Instance, error) {
	var matches []instance.Instance
	for _, item := range s.instances {
		if filter.Pool != "" && item.Pool != filter.Pool {
			continue
		}
		if filter.State != "" && item.State != filter.State {
			continue
		}
		matches = append(matches, item)
	}
	return window(matches, filter.Offset, filter.Limit), s.err
}

func (s *fakeStore) ListEvents(_ context.Context, filter store.EventFilter) ([]store.Event, error) {
	var matches []store.Event
	for _, event := range s.events {
		if filter.Pool != "" && event.Pool != filter.Pool {
			continue
		}
		if filter.InstanceID != "" && event.InstanceID != filter.InstanceID {
			continue
		}
		matches = append(matches, event)
	}
	return window(matches, filter.Offset, filter.Limit), s.err
}

func (s *fakeStore) ListPoolData(context.Context) ([]store.PoolData, error) {
	return s.pools, s.err
}

func (s *fakeStore) ListIncidents(_ context.Context, filter store.IncidentFilter) ([]store.PoolIncident, error) {
	var matches []store.PoolIncident
	for _, incident := range s.incidents {
		if filter.Pool != "" && incident.Pool != filter.Pool {
			continue
		}
		if filter.Open != nil && *filter.Open != incident.ResolvedAt.IsZero() {
			continue
		}
		matches = append(matches, incident)
	}
	return window(matches, filter.Offset, filter.Limit), s.err
}

func window[T any](items []T, offset, limit int) []T {
	if offset >= len(items) {
		return nil
	}
	items = items[offset:]
	if limit > 0 && limit < len(items) {
		items = items[:limit]
	}
	return items
}

type fakeMonitor struct {
	snapshot reconcile.Snapshot
}

func (m fakeMonitor) Snapshot(time.Time) reconcile.Snapshot {
	return m.snapshot
}
