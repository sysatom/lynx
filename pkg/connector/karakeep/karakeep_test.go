package karakeep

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

type fakeKarakeep struct {
	mu        sync.Mutex
	bookmarks []map[string]any
}

func (f *fakeKarakeep) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		body, err := sonic.Marshal(map[string]any{"bookmarks": f.bookmarks, "nextCursor": nil})
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	}
}

func loadFixture(t *testing.T) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile("testdata/bookmarks.json")
	require.NoError(t, err)
	var decoded struct {
		Bookmarks []map[string]any `json:"bookmarks"`
	}
	require.NoError(t, sonic.Unmarshal(raw, &decoded))
	return decoded.Bookmarks
}

func TestConnector_Poll_BaselineSilentThenNewBookmark(t *testing.T) {
	fake := &fakeKarakeep{bookmarks: loadFixture(t)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.KarakeepConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
		APIKey:          "test-key",
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items, "first poll only establishes the baseline")

	fake.mu.Lock()
	fake.bookmarks = append([]map[string]any{
		{"id": "bm3", "createdAt": "2026-12-01T12:00:00Z", "title": "Third bookmark", "content": map[string]any{"type": "link", "url": "https://example.com/c"}},
	}, fake.bookmarks...)
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 1)
	require.Equal(t, TypeBookmarkCreated, next.Items[0].Type)
	require.Equal(t, "bookmark:bm3", next.Items[0].ExternalID)
	require.Equal(t, "Third bookmark", next.Items[0].Title)

	again, err := c.Poll(context.Background(), next.NextCursor)
	require.NoError(t, err)
	require.Empty(t, again.Items)
}

func TestConnector_Poll_BackfillEmitsOnlyRecentBookmarks(t *testing.T) {
	now := time.Now().UTC()
	fake := &fakeKarakeep{bookmarks: []map[string]any{
		{"id": "bm-recent", "createdAt": now.Add(-time.Hour).Format(time.RFC3339), "title": "Recent bookmark", "content": map[string]any{"type": "link", "url": "https://example.com/recent"}},
		{"id": "bm-old", "createdAt": now.Add(-72 * time.Hour).Format(time.RFC3339), "title": "Old bookmark", "content": map[string]any{"type": "link", "url": "https://example.com/old"}},
	}}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.KarakeepConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m", Backfill: "24h"},
		APIKey:          "test-key",
	})
	require.NoError(t, err)

	first, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, first.Items, 1, "backfill emits only records inside the window")
	require.Equal(t, "bookmark:bm-recent", first.Items[0].ExternalID)
}

func TestConnector_Poll_SameTimestampBookmarksEmittedOnce(t *testing.T) {
	fake := &fakeKarakeep{bookmarks: loadFixture(t)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.KarakeepConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
		APIKey:          "test-key",
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)

	fake.mu.Lock()
	fake.bookmarks = append([]map[string]any{
		{"id": "bm4", "createdAt": "2026-12-01T12:00:00Z", "title": "Fourth bookmark", "content": map[string]any{"type": "link", "url": "https://example.com/d"}},
		{"id": "bm3", "createdAt": "2026-12-01T12:00:00Z", "title": "Third bookmark", "content": map[string]any{"type": "link", "url": "https://example.com/c"}},
	}, fake.bookmarks...)
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 2, "both bookmarks at the shared timestamp are emitted")

	again, err := c.Poll(context.Background(), next.NextCursor)
	require.NoError(t, err)
	require.Empty(t, again.Items, "the cursor converges: same-timestamp bookmarks are not re-emitted")
}

func TestNew_RequiresAPIKey_Behavior(t *testing.T) {
	_, err := New(config.KarakeepConfig{ConnectorConfig: config.ConnectorConfig{Endpoint: "http://example"}})
	require.Error(t, err)
}
