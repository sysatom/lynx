package nocodb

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

type fakeNocoDB struct {
	mu   sync.Mutex
	list []map[string]any
}

func (f *fakeNocoDB) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("xc-token") != "test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		body, err := sonic.Marshal(map[string]any{
			"list":     f.list,
			"pageInfo": map[string]any{"isLastPage": true},
		})
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	}
}

func loadFixture(t *testing.T) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile("testdata/records.json")
	require.NoError(t, err)
	var decoded struct {
		List []map[string]any `json:"list"`
	}
	require.NoError(t, sonic.Unmarshal(raw, &decoded))
	return decoded.List
}

func TestConnector_Poll_BaselineSilentThenNewRecord(t *testing.T) {
	fake := &fakeNocoDB{list: loadFixture(t)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.NocoDBConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
		Token:           "test-token",
		TableID:         "tbl1",
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items, "first poll only establishes the baseline")

	fake.mu.Lock()
	fake.list = append([]map[string]any{
		{"Id": 3, "Title": "Third row", "CreatedAt": "2026-12-01T12:00:00Z"},
	}, fake.list...)
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 1)
	require.Equal(t, TypeRecordCreated, next.Items[0].Type)
	require.Equal(t, "record:tbl1:3", next.Items[0].ExternalID)
	require.Equal(t, "Third row", next.Items[0].Title)
}

func TestConnector_Poll_BackfillEmitsOnlyRecentRecords(t *testing.T) {
	now := time.Now().UTC()
	fake := &fakeNocoDB{list: []map[string]any{
		{"Id": 52, "Title": "Recent row", "CreatedAt": now.Add(-time.Hour).Format(time.RFC3339)},
		{"Id": 51, "Title": "Old row", "CreatedAt": now.Add(-72 * time.Hour).Format(time.RFC3339)},
	}}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.NocoDBConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m", Backfill: "24h"},
		Token:           "test-token",
		TableID:         "tbl1",
	})
	require.NoError(t, err)

	first, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, first.Items, 1, "backfill emits only records inside the window")
	require.Equal(t, "record:tbl1:52", first.Items[0].ExternalID)
}

func TestConnector_Poll_SameTimestampRecordsEmittedOnce(t *testing.T) {
	fake := &fakeNocoDB{list: loadFixture(t)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.NocoDBConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
		Token:           "test-token",
		TableID:         "tbl1",
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items, "first poll only establishes the baseline")

	fake.mu.Lock()
	fake.list = append([]map[string]any{
		{"Id": 4, "Title": "Fourth row", "CreatedAt": "2026-12-01T12:00:00Z"},
		{"Id": 3, "Title": "Third row", "CreatedAt": "2026-12-01T12:00:00Z"},
	}, fake.list...)
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 2, "both records at the shared timestamp are emitted")

	again, err := c.Poll(context.Background(), next.NextCursor)
	require.NoError(t, err)
	require.Empty(t, again.Items, "the cursor converges: same-timestamp records are not re-emitted")
}

func TestNew_RequiresTableID_Behavior(t *testing.T) {
	_, err := New(config.NocoDBConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: "http://example"},
		Token:           "tok",
	})
	require.Error(t, err)
}
