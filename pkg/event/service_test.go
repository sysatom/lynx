package event

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/redact"
)

// json.RawMessage is allowed; tests do not Marshal/Unmarshal via encoding/json.

type memRaw struct {
	mu    sync.Mutex
	byID  map[string]RawEvent
	byKey map[string]string
}

func newMemRaw() *memRaw {
	return &memRaw{byID: map[string]RawEvent{}, byKey: map[string]string{}}
}

func (m *memRaw) InsertRawEvent(_ context.Context, re RawEvent) (RawEvent, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := re.Source + "\x00" + re.ExternalID
	if id, ok := m.byKey[key]; ok {
		return m.byID[id], false, nil
	}
	m.byID[re.ID] = re
	m.byKey[key] = re.ID
	return re, true, nil
}

func (m *memRaw) GetRawEvent(_ context.Context, id string) (*RawEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	re, ok := m.byID[id]
	if !ok {
		return nil, nil
	}
	cp := re
	return &cp, nil
}

func (m *memRaw) CountRawEvents(context.Context) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return int64(len(m.byID)), nil
}

type memEvents struct {
	mu    sync.Mutex
	byID  map[string]Event
	byRaw map[string]string
}

func newMemEvents() *memEvents {
	return &memEvents{byID: map[string]Event{}, byRaw: map[string]string{}}
}

func (m *memEvents) InsertEvent(_ context.Context, ev Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.byID[ev.ID] = ev
	m.byRaw[ev.RawEventID] = ev.ID
	return nil
}

func (m *memEvents) GetEvent(_ context.Context, id string) (*Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ev, ok := m.byID[id]
	if !ok {
		return nil, nil
	}
	cp := ev
	return &cp, nil
}

func (m *memEvents) GetEventByRawID(_ context.Context, rawID string) (*Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.byRaw[rawID]
	if !ok {
		return nil, nil
	}
	ev := m.byID[id]
	cp := ev
	return &cp, nil
}

func (*memEvents) ListEvents(context.Context, ListEventsQuery) ([]Event, error) {
	return nil, nil
}
func (*memEvents) CountEventsMatching(context.Context, ListEventsQuery) (int64, error) {
	return 0, nil
}
func (*memEvents) ListEventTypes(context.Context, time.Time, time.Time) ([]string, error) {
	return nil, nil
}
func (*memEvents) ListEventSources(context.Context, time.Time, time.Time) ([]string, error) {
	return nil, nil
}
func (*memEvents) UpdateEventStatus(context.Context, string, EventStatus) error { return nil }
func (*memEvents) DeleteEventsOlderThan(context.Context, time.Time) (int64, error) {
	return 0, nil
}
func (m *memEvents) CountEvents(context.Context) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return int64(len(m.byID)), nil
}

func TestService_WriteRawEvent_RedactsPayloadBeforePersist(t *testing.T) {
	raw := newMemRaw()
	evs := newMemEvents()
	svc := NewService(raw, evs, nil, DefaultCatalog(), 0)
	svc.SetRedaction(redact.Config{Enabled: true})
	r, err := svc.WriteRawEvent(context.Background(), IngestItem{
		Source: "test", ExternalID: "secret-1", Type: "demo.ping",
		Payload: json.RawMessage(`{"Authorization":"Bearer super-secret","ok":true}`),
		Title:   "hi",
	})
	require.NoError(t, err)
	require.True(t, r.Created)
	stored, err := raw.GetRawEvent(context.Background(), r.RawEventID)
	require.NoError(t, err)
	require.NotNil(t, stored)
	require.NotContains(t, string(stored.Payload), "super-secret")
	require.Contains(t, string(stored.Payload), `"Authorization":"***"`)
	require.Contains(t, string(stored.Payload), `"ok":true`)
}

func TestService_WriteRawEvent_Idempotent(t *testing.T) {
	raw := newMemRaw()
	evs := newMemEvents()
	svc := NewService(raw, evs, nil, DefaultCatalog(), 0)
	item := IngestItem{
		Source:     "test",
		ExternalID: "1",
		Type:       "demo.ping",
		Payload:    json.RawMessage(`{}`),
		Title:      "hi",
	}
	r1, err := svc.WriteRawEvent(context.Background(), item)
	require.NoError(t, err)
	require.True(t, r1.Created)
	r2, err := svc.WriteRawEvent(context.Background(), item)
	require.NoError(t, err)
	require.False(t, r2.Created)
	require.Equal(t, r1.RawEventID, r2.RawEventID)
	n, err := evs.CountEvents(context.Background())
	require.NoError(t, err)
	require.Equal(t, int64(1), n)
}

func TestService_ProjectEvent_UsesSourceIcon(t *testing.T) {
	raw := newMemRaw()
	events := newMemEvents()
	svc := NewService(raw, events, nil, DefaultCatalog(), 0)
	_, err := svc.WriteRawEvent(context.Background(), IngestItem{
		Source: "docker", ExternalID: "ext-1", Type: "docker.container.started",
		Payload: json.RawMessage(`{"Action":"start","Name":"nginx"}`),
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), mustCountEvents(t, events))
	var ev Event
	for _, item := range events.byID {
		ev = item
	}
	require.Equal(t, "docker", ev.Source)
	require.Equal(t, IconDocker, ev.Icon)
	require.Equal(t, "Container start: nginx", ev.Title)
}

func mustCountEvents(t *testing.T, events *memEvents) int64 {
	t.Helper()
	n, err := events.CountEvents(context.Background())
	require.NoError(t, err)
	return n
}
