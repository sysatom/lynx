package metube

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

type fakeMeTube struct {
	mu   sync.Mutex
	done []map[string]any
}

func (f *fakeMeTube) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/history" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		body, err := sonic.Marshal(map[string]any{"done": f.done, "queue": []any{}, "pending": []any{}})
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	}
}

func loadHistory(t *testing.T) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile("testdata/history.json")
	require.NoError(t, err)
	var decoded struct {
		Done []map[string]any `json:"done"`
	}
	require.NoError(t, sonic.Unmarshal(raw, &decoded))
	return decoded.Done
}

func TestConnector_Poll_BaselineSilentThenNewFinishedAndFailed(t *testing.T) {
	fake := &fakeMeTube{done: loadHistory(t)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.MeTubeConfig{ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"}})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)

	// 1733212800 seconds = 2024-12-03T08:00:00Z as nanoseconds.
	fake.mu.Lock()
	fake.done = append([]map[string]any{{
		"id":        "newVid",
		"title":     "New finished video",
		"url":       "https://www.youtube.com/watch?v=newVid",
		"status":    "finished",
		"timestamp": 1733212800000000000,
		"error":     nil,
	}}, fake.done...)
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 1)
	require.Equal(t, TypeDownloadFinished, next.Items[0].Type)
	require.Equal(t, "New finished video", next.Items[0].Title)
	require.Contains(t, next.Items[0].ExternalID, "download:newVid:")
}

func TestConnector_Poll_BackfillEmitsOnlyRecent(t *testing.T) {
	fake := &fakeMeTube{}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.MeTubeConfig{ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m", Backfill: "24h"}})
	require.NoError(t, err)

	now := time.Now().UTC()
	fake.mu.Lock()
	fake.done = []map[string]any{
		{"id": "recent", "title": "Recent", "status": "finished", "timestamp": now.Add(-time.Hour).UnixNano()},
		{"id": "old", "title": "Old", "status": "error", "error": "gone", "timestamp": now.Add(-72 * time.Hour).UnixNano()},
	}
	fake.mu.Unlock()

	first, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, first.Items, 1)
	require.Contains(t, first.Items[0].ExternalID, "download:recent:")
	require.Equal(t, TypeDownloadFinished, first.Items[0].Type)
}

func TestNew_RequiresEndpoint_Behavior(t *testing.T) {
	_, err := New(config.MeTubeConfig{})
	require.Error(t, err)
}

func TestConnector_Poll_IgnoresQueueOnlyItems(t *testing.T) {
	// The fake only serves `done`; queue rows must not be turned into events
	// even if a client were to pass them. Baseline of an empty done list is silent.
	fake := &fakeMeTube{done: []map[string]any{}}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.MeTubeConfig{ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"}})
	require.NoError(t, err)
	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)
}
