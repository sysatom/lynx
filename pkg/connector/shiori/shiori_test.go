package shiori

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

type fakeShiori struct {
	mu        sync.Mutex
	bookmarks []map[string]any
	loggedIn  bool
}

func (f *fakeShiori) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/login" {
			f.mu.Lock()
			f.loggedIn = true
			f.mu.Unlock()
			_, _ = w.Write([]byte(`{"session":"sess-1","account":{"id":1,"username":"admin","owner":true}}`))
			return
		}
		if r.Header.Get("X-Session-Id") != "sess-1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		body, err := sonic.Marshal(map[string]any{"bookmarks": f.bookmarks, "maxPage": 1, "page": 1})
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
	fake := &fakeShiori{bookmarks: loadFixture(t)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.ShioriConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
		Username:        "admin",
		Password:        "test-pass",
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items, "first poll only establishes the baseline")
	require.True(t, fake.loggedIn, "client performed the session login")

	fake.mu.Lock()
	fake.bookmarks = append(fake.bookmarks, map[string]any{"id": 33, "url": "https://example.com/c", "title": "Third bookmark", "modified": "2026-12-01 12:00:00"})
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 1)
	require.Equal(t, TypeBookmarkCreated, next.Items[0].Type)
	require.Equal(t, "bookmark:33", next.Items[0].ExternalID)
	require.Equal(t, "Third bookmark", next.Items[0].Title)
}

func TestConnector_Poll_BackfillEmitsOnlyRecentBookmarks(t *testing.T) {
	now := time.Now().UTC()
	layout := "2006-01-02 15:04:05"
	fake := &fakeShiori{bookmarks: []map[string]any{
		{"id": 51, "url": "https://example.com/old", "title": "Old bookmark", "modified": now.Add(-72 * time.Hour).Format(layout)},
		{"id": 52, "url": "https://example.com/recent", "title": "Recent bookmark", "modified": now.Add(-time.Hour).Format(layout)},
	}}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.ShioriConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m", Backfill: "24h"},
		Username:        "admin",
		Password:        "test-pass",
	})
	require.NoError(t, err)

	first, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, first.Items, 1, "backfill emits only records inside the window")
	require.Equal(t, "bookmark:52", first.Items[0].ExternalID)
}

func TestNew_RequiresPassword_Behavior(t *testing.T) {
	_, err := New(config.ShioriConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: "http://example"},
		Username:        "admin",
	})
	require.Error(t, err)
}
