package trilium

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/bytedance/sonic"
	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/config"
)

type fakeTrilium struct {
	mu      sync.Mutex
	results []map[string]any
}

func (f *fakeTrilium) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		body, err := sonic.Marshal(map[string]any{"results": f.results})
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	}
}

func loadFixture(t *testing.T) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile("testdata/notes.json")
	require.NoError(t, err)
	var decoded struct {
		Results []map[string]any `json:"results"`
	}
	require.NoError(t, sonic.Unmarshal(raw, &decoded))
	return decoded.Results
}

func TestConnector_Poll_BaselineSilentThenNewNote(t *testing.T) {
	fake := &fakeTrilium{results: loadFixture(t)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.TriliumConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
		Token:           "test-token",
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items, "first poll only establishes the baseline")

	fake.mu.Lock()
	fake.results = append([]map[string]any{
		{"noteId": "note3", "title": "Third note", "type": "text", "utcDateCreated": "2026-12-01 12:00:00.000Z"},
	}, fake.results...)
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 1)
	require.Equal(t, TypeNoteCreated, next.Items[0].Type)
	require.Equal(t, "note:note3", next.Items[0].ExternalID)
	require.Equal(t, "Third note", next.Items[0].Title)
}

func TestConnector_Poll_BackfillEmitsOnlyRecentNotes(t *testing.T) {
	now := time.Now().UTC()
	stamp := func(at time.Time) string { return at.Format("2006-01-02 15:04:05.000") + "Z" }
	fake := &fakeTrilium{results: []map[string]any{
		{"noteId": "noteRecent", "title": "Recent note", "type": "text", "utcDateCreated": stamp(now.Add(-time.Hour))},
		{"noteId": "noteOld", "title": "Old note", "type": "text", "utcDateCreated": stamp(now.Add(-72 * time.Hour))},
	}}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.TriliumConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m", Backfill: "24h"},
		Token:           "test-token",
	})
	require.NoError(t, err)

	first, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, first.Items, 1, "backfill emits only records inside the window")
	require.Equal(t, "note:noteRecent", first.Items[0].ExternalID)
}

func TestConnector_Poll_SameTimestampNotesEmittedOnce(t *testing.T) {
	fake := &fakeTrilium{results: loadFixture(t)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.TriliumConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
		Token:           "test-token",
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)

	fake.mu.Lock()
	fake.results = append([]map[string]any{
		{"noteId": "note4", "title": "Fourth note", "type": "text", "utcDateCreated": "2026-12-01 12:00:00.000Z"},
		{"noteId": "note3b", "title": "Third note B", "type": "text", "utcDateCreated": "2026-12-01 12:00:00.000Z"},
	}, fake.results...)
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 2, "both notes at the shared timestamp are emitted")

	again, err := c.Poll(context.Background(), next.NextCursor)
	require.NoError(t, err)
	require.Empty(t, again.Items, "the cursor converges: same-timestamp notes are not re-emitted")
}

func TestNew_RequiresToken_Behavior(t *testing.T) {
	_, err := New(config.TriliumConfig{ConnectorConfig: config.ConnectorConfig{Endpoint: "http://example"}})
	require.Error(t, err)
}
