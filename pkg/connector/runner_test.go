package connector

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/event"
)

type fakeStore struct {
	mu       sync.Mutex
	state    State
	saved    int
	failures int
	loadErr  error
	saveErr  error
}

func (s *fakeStore) LoadConnectorState(context.Context, string) (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != nil {
		return State{}, s.loadErr
	}
	return s.state, nil
}

func (s *fakeStore) SaveConnectorCursor(_ context.Context, _ string, cursor json.RawMessage, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.saveErr != nil {
		return s.saveErr
	}
	s.saved++
	s.state.Cursor = cursor
	s.state.LastSuccessAt = at
	s.state.LastError = ""
	s.state.ConsecutiveFailures = 0
	return nil
}

func (s *fakeStore) RecordConnectorFailure(_ context.Context, _ string, errMsg string, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failures++
	s.state.LastError = errMsg
	s.state.ConsecutiveFailures++
	return nil
}

type fakeWriter struct {
	mu    sync.Mutex
	items []event.IngestItem
	err   error
}

func (w *fakeWriter) WriteRawEventBatch(_ context.Context, items []event.IngestItem) ([]event.WriteResult, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.err != nil {
		return nil, w.err
	}
	w.items = append(w.items, items...)
	out := make([]event.WriteResult, len(items))
	for i := range items {
		out[i] = event.WriteResult{Created: true}
	}
	return out, nil
}

type fakeConnector struct {
	result Result
	err    error
}

func (fakeConnector) Name() string                             { return "fake" }
func (fakeConnector) Interval() time.Duration                  { return time.Minute }
func (fakeConnector) CatalogEntries() []event.TypeCatalogEntry { return nil }
func (f fakeConnector) Poll(context.Context, json.RawMessage) (Result, error) {
	return f.result, f.err
}

func TestRunner_PollConnector_WritesThenAdvancesCursor(t *testing.T) {
	store := &fakeStore{}
	writer := &fakeWriter{}
	item := event.IngestItem{Source: "fake", ExternalID: "1", Type: "fake.thing.created"}
	r := NewRunner(store, writer, fakeConnector{result: Result{Items: []event.IngestItem{item}, NextCursor: json.RawMessage(`{"n":1}`)}})
	require.NoError(t, r.PollAll(context.Background()))
	require.Equal(t, []event.IngestItem{item}, writer.items)
	require.JSONEq(t, `{"n":1}`, string(store.state.Cursor))
	require.Equal(t, 1, store.saved)
}

func TestRunner_PollConnector_PollErrorLeavesCursor(t *testing.T) {
	store := &fakeStore{state: State{Cursor: json.RawMessage(`{"n":1}`)}}
	r := NewRunner(store, &fakeWriter{}, fakeConnector{err: errors.New("boom")})
	require.Error(t, r.PollAll(context.Background()))
	require.JSONEq(t, `{"n":1}`, string(store.state.Cursor))
	require.Equal(t, 0, store.saved)
	require.Equal(t, 1, store.failures)
}

func TestRunner_PollConnector_WriteErrorLeavesCursor(t *testing.T) {
	store := &fakeStore{state: State{Cursor: json.RawMessage(`{"n":1}`)}}
	writer := &fakeWriter{err: errors.New("db down")}
	item := event.IngestItem{Source: "fake", ExternalID: "1", Type: "fake.thing.created"}
	r := NewRunner(store, writer, fakeConnector{result: Result{Items: []event.IngestItem{item}, NextCursor: json.RawMessage(`{"n":2}`)}})
	require.Error(t, r.PollAll(context.Background()))
	require.JSONEq(t, `{"n":1}`, string(store.state.Cursor), "cursor must not advance when the write fails")
	require.Equal(t, 1, store.failures)
}

func TestRunner_PollConnector_LoadErrorRecordsFailure(t *testing.T) {
	store := &fakeStore{loadErr: errors.New("db down")}
	r := NewRunner(store, &fakeWriter{}, fakeConnector{})
	require.Error(t, r.PollAll(context.Background()))
	require.Equal(t, 1, store.failures, "load failures are recorded like poll failures")
	require.Equal(t, 0, store.saved)
}

func TestRunner_PollConnector_SaveErrorRecordsFailure(t *testing.T) {
	store := &fakeStore{saveErr: errors.New("db down")}
	r := NewRunner(store, &fakeWriter{}, fakeConnector{result: Result{NextCursor: json.RawMessage(`{"n":1}`)}})
	require.Error(t, r.PollAll(context.Background()))
	require.Equal(t, 1, store.failures, "save failures are recorded like poll failures")
}

func TestRunner_PollConnector_StoredErrorIsSanitized(t *testing.T) {
	store := &fakeStore{}
	r := NewRunner(store, &fakeWriter{}, fakeConnector{err: errors.New("auth failed: Bearer abc123token api_key=xyz789")})
	require.Error(t, r.PollAll(context.Background()))
	require.NotContains(t, store.state.LastError, "abc123token")
	require.NotContains(t, store.state.LastError, "xyz789")
	require.Contains(t, store.state.LastError, "[redacted]")
}

func TestBackoffDelay_DoublesAndCaps(t *testing.T) {
	require.Equal(t, time.Minute, backoffDelay(time.Minute, 0))
	require.Equal(t, 4*time.Minute, backoffDelay(time.Minute, 2))
	require.Equal(t, maxBackoff, backoffDelay(time.Minute, 20))
}
