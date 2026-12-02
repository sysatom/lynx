package wakapi

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/bytedance/sonic"
	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
)

type fakeWakapi struct {
	fixture []byte
}

func (f *fakeWakapi) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		want := "Basic " + base64.StdEncoding.EncodeToString([]byte("test-key"))
		if r.Header.Get("Authorization") != want {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		day := r.URL.Query().Get("start")
		var decoded map[string]any
		if err := sonic.Unmarshal(f.fixture, &decoded); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		decoded["data"].([]any)[0].(map[string]any)["range"].(map[string]any)["date"] = day
		w.Header().Set("Content-Type", "application/json")
		body, err := sonic.Marshal(decoded)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	}
}

func newTestConnector(t *testing.T, url string, backfill string) *Connector {
	t.Helper()
	c, err := New(config.WakapiConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: url, Interval: "1m", Backfill: backfill},
		APIKey:          "test-key",
	})
	require.NoError(t, err)
	return c
}

func TestConnector_Poll_BaselineSilentThenSummarizesYesterday(t *testing.T) {
	fixture, err := os.ReadFile("testdata/summary.json")
	require.NoError(t, err)
	fake := &fakeWakapi{fixture: fixture}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c := newTestConnector(t, srv.URL, "")

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items, "first poll only establishes the baseline")

	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format(dateLayout)
	dayBefore := time.Now().UTC().AddDate(0, 0, -2).Format(dateLayout)
	saved, err := connector.EncodeCursor(cursor{Initialized: true, Through: dayBefore})
	require.NoError(t, err)

	next, err := c.Poll(context.Background(), saved)
	require.NoError(t, err)
	require.Len(t, next.Items, 1, "the newly finished day is summarized exactly once")
	require.Equal(t, TypeDaySummarized, next.Items[0].Type)
	require.Equal(t, "summary:"+yesterday, next.Items[0].ExternalID)
	require.Contains(t, next.Items[0].Title, yesterday)
	require.Contains(t, string(next.Items[0].Payload), `"categories"`, "payload keeps the vendor's raw day record")
	require.Contains(t, string(next.Items[0].Payload), `"languages"`)

	again, err := c.Poll(context.Background(), next.NextCursor)
	require.NoError(t, err)
	require.Empty(t, again.Items)
}

func TestConnector_Poll_BackfillSummarizesRecentDays(t *testing.T) {
	fixture, err := os.ReadFile("testdata/summary.json")
	require.NoError(t, err)
	fake := &fakeWakapi{fixture: fixture}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c := newTestConnector(t, srv.URL, "48h")

	first, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.NotEmpty(t, first.Items, "backfill summarizes days inside the window")
	for _, item := range first.Items {
		require.Equal(t, TypeDaySummarized, item.Type)
	}
}

func TestNew_RequiresAPIKey_Behavior(t *testing.T) {
	_, err := New(config.WakapiConfig{ConnectorConfig: config.ConnectorConfig{Endpoint: "http://example"}})
	require.Error(t, err)
}
