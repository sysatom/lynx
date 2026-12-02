package memos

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

type fakeMemos struct {
	mu    sync.Mutex
	memos []map[string]any
}

func (f *fakeMemos) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		body, err := sonic.Marshal(map[string]any{"memos": f.memos, "nextPageToken": ""})
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	}
}

func loadFixture(t *testing.T) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile("testdata/memos.json")
	require.NoError(t, err)
	var decoded struct {
		Memos []map[string]any `json:"memos"`
	}
	require.NoError(t, sonic.Unmarshal(raw, &decoded))
	return decoded.Memos
}

func TestConnector_Poll_BaselineSilentThenNewMemo(t *testing.T) {
	fake := &fakeMemos{memos: loadFixture(t)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.MemosConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
		Token:           "test-token",
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items, "first poll only establishes the baseline")

	fake.mu.Lock()
	fake.memos = append([]map[string]any{
		{"name": "memos/uid4", "content": "Fourth memo", "createTime": "2026-12-01T12:30:00Z"},
		{"name": "memos/uid3", "content": "Third memo", "createTime": "2026-12-01T12:00:00Z"},
	}, fake.memos...)
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 2, "every memo newer than the cursor is emitted, oldest first")
	require.Equal(t, TypeMemoCreated, next.Items[0].Type)
	require.Equal(t, "memo:memos/uid3", next.Items[0].ExternalID)
	require.Equal(t, "Third memo", next.Items[0].Title)
	require.Equal(t, "memo:memos/uid4", next.Items[1].ExternalID)
}

func TestConnector_Poll_SameTimestampMemosEmittedOnce(t *testing.T) {
	fake := &fakeMemos{memos: loadFixture(t)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.MemosConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
		Token:           "test-token",
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)

	// Two memos share one createTime, newer than the cursor.
	fake.mu.Lock()
	fake.memos = append([]map[string]any{
		{"name": "memos/uid5", "content": "Fifth memo", "createTime": "2026-12-01T12:00:00Z"},
		{"name": "memos/uid6", "content": "Sixth memo", "createTime": "2026-12-01T12:00:00Z"},
	}, fake.memos...)
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 2, "both memos at the shared timestamp are emitted")

	again, err := c.Poll(context.Background(), next.NextCursor)
	require.NoError(t, err)
	require.Empty(t, again.Items, "the cursor converges: same-timestamp memos are not re-emitted")
}

func TestConnector_Poll_BackfillEmitsOnlyRecentMemos(t *testing.T) {
	fake := &fakeMemos{}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.MemosConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m", Backfill: "24h"},
		Token:           "test-token",
	})
	require.NoError(t, err)

	now := time.Now().UTC()
	fake.mu.Lock()
	fake.memos = []map[string]any{
		{"name": "memos/recent", "content": "Recent memo", "createTime": now.Add(-time.Hour).Format(time.RFC3339)},
		{"name": "memos/old", "content": "Old memo", "createTime": now.Add(-72 * time.Hour).Format(time.RFC3339)},
	}
	fake.mu.Unlock()

	first, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, first.Items, 1, "backfill emits only memos inside the window")
	require.Equal(t, "memo:memos/recent", first.Items[0].ExternalID)
}

func TestNew_RequiresToken_Behavior(t *testing.T) {
	_, err := New(config.MemosConfig{ConnectorConfig: config.ConnectorConfig{Endpoint: "http://example"}})
	require.Error(t, err)
}
