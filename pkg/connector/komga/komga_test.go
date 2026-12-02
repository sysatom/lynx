package komga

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

type fakeKomga struct {
	mu     sync.Mutex
	books  []map[string]any
	series []map[string]any
}

func (f *fakeKomga) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		var content []map[string]any
		switch r.URL.Path {
		case "/api/v1/books/list":
			content = f.books
		case "/api/v1/series/list":
			content = f.series
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		body, err := sonic.Marshal(map[string]any{
			"content":          content,
			"empty":            len(content) == 0,
			"first":            true,
			"last":             true,
			"number":           0,
			"numberOfElements": len(content),
			"size":             100,
			"totalElements":    len(content),
			"totalPages":       1,
		})
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	}
}

func loadPage(t *testing.T, name string) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	require.NoError(t, err)
	var decoded struct {
		Content []map[string]any `json:"content"`
	}
	require.NoError(t, sonic.Unmarshal(raw, &decoded))
	return decoded.Content
}

func newTestConnector(t *testing.T, url string) *Connector {
	t.Helper()
	c, err := New(config.KomgaConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: url, Interval: "1m"},
		APIKey:          "test-key",
	})
	require.NoError(t, err)
	return c
}

func TestConnector_Poll_BaselineSilentThenNewBookAndSeries(t *testing.T) {
	fake := &fakeKomga{books: loadPage(t, "books.json"), series: loadPage(t, "series.json")}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c := newTestConnector(t, srv.URL)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items, "first poll only establishes the baseline")

	fake.mu.Lock()
	fake.books = append([]map[string]any{{
		"id":          "b0000001-0000-4000-8000-000000000012",
		"seriesTitle": "Example Series",
		"name":        "Example Series 002.cbz",
		"created":     "2026-12-01T10:00:00Z",
		"metadata":    map[string]any{"title": "Issue 2"},
	}}, fake.books...)
	fake.series = append([]map[string]any{{
		"id":       "s0000001-0000-4000-8000-000000000002",
		"name":     "New Series",
		"created":  "2026-12-01T09:00:00Z",
		"metadata": map[string]any{"title": "New Series"},
	}}, fake.series...)
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 2)
	require.Equal(t, TypeSeriesCreated, next.Items[0].Type)
	require.Equal(t, "series:s0000001-0000-4000-8000-000000000002", next.Items[0].ExternalID)
	require.Equal(t, "New Series", next.Items[0].Title)
	require.Equal(t, TypeBookCreated, next.Items[1].Type)
	require.Equal(t, "book:b0000001-0000-4000-8000-000000000012", next.Items[1].ExternalID)
	require.Equal(t, "Example Series: Issue 2", next.Items[1].Title)
}

func TestConnector_Poll_BackfillEmitsOnlyRecent(t *testing.T) {
	fake := &fakeKomga{}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.KomgaConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m", Backfill: "24h"},
		APIKey:          "test-key",
	})
	require.NoError(t, err)

	now := time.Now().UTC()
	fake.mu.Lock()
	fake.books = []map[string]any{
		{"id": "recent-book", "name": "Recent", "created": now.Add(-time.Hour).Format(time.RFC3339), "metadata": map[string]any{"title": "Recent"}},
		{"id": "old-book", "name": "Old", "created": now.Add(-72 * time.Hour).Format(time.RFC3339), "metadata": map[string]any{"title": "Old"}},
	}
	fake.series = []map[string]any{}
	fake.mu.Unlock()

	first, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, first.Items, 1)
	require.Equal(t, "book:recent-book", first.Items[0].ExternalID)
}

func TestNew_RequiresAPIKey_Behavior(t *testing.T) {
	_, err := New(config.KomgaConfig{ConnectorConfig: config.ConnectorConfig{Endpoint: "http://example"}})
	require.Error(t, err)
}
