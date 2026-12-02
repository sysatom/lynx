package navidrome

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

type fakeNavidrome struct {
	mu     sync.Mutex
	albums []map[string]any
}

func (f *fakeNavidrome) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/getAlbumList2.view" && r.URL.Path != "/rest/getAlbumList2" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		q := r.URL.Query()
		if q.Get("u") != "tester" || q.Get("apiKey") != "test-key" || q.Get("f") != "json" || q.Get("type") != "newest" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		body, err := sonic.Marshal(map[string]any{
			"subsonic-response": map[string]any{
				"status":     "ok",
				"version":    "1.16.1",
				"type":       "navidrome",
				"albumList2": map[string]any{"album": f.albums},
			},
		})
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	}
}

func loadAlbums(t *testing.T) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile("testdata/albumlist2.json")
	require.NoError(t, err)
	var decoded struct {
		Subsonic struct {
			AlbumList2 struct {
				Album []map[string]any `json:"album"`
			} `json:"albumList2"`
		} `json:"subsonic-response"`
	}
	require.NoError(t, sonic.Unmarshal(raw, &decoded))
	return decoded.Subsonic.AlbumList2.Album
}

func TestConnector_Poll_BaselineSilentThenNewAlbum(t *testing.T) {
	fake := &fakeNavidrome{albums: loadAlbums(t)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.NavidromeConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
		Username:        "tester",
		APIKey:          "test-key",
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)

	fake.mu.Lock()
	fake.albums = append([]map[string]any{{
		"id": "al-101", "name": "Brand New", "artist": "Example Artist",
		"created": "2026-12-01T12:00:00Z",
	}}, fake.albums...)
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 1)
	require.Equal(t, TypeAlbumAdded, next.Items[0].Type)
	require.Equal(t, "album:al-101", next.Items[0].ExternalID)
	require.Equal(t, "Example Artist – Brand New", next.Items[0].Title)
}

func TestConnector_Poll_BackfillEmitsOnlyRecent(t *testing.T) {
	fake := &fakeNavidrome{}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.NavidromeConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m", Backfill: "24h"},
		Username:        "tester",
		APIKey:          "test-key",
	})
	require.NoError(t, err)
	now := time.Now().UTC()
	fake.mu.Lock()
	fake.albums = []map[string]any{
		{"id": "recent", "name": "Recent", "artist": "A", "created": now.Add(-time.Hour).Format(time.RFC3339)},
		{"id": "old", "name": "Old", "artist": "A", "created": now.Add(-72 * time.Hour).Format(time.RFC3339)},
	}
	fake.mu.Unlock()
	first, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, first.Items, 1)
	require.Equal(t, "album:recent", first.Items[0].ExternalID)
}

func TestNew_RequiresCredentials_Behavior(t *testing.T) {
	_, err := New(config.NavidromeConfig{ConnectorConfig: config.ConnectorConfig{Endpoint: "http://example"}, Username: "u"})
	require.Error(t, err)
}
