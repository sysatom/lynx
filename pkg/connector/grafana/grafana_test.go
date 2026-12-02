package grafana

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"github.com/bytedance/sonic"
	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/config"
)

type fakeGrafana struct {
	mu     sync.Mutex
	alerts []map[string]any
}

func (f *fakeGrafana) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/api/alertmanager/grafana/api/v2/alerts" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		body, err := sonic.Marshal(f.alerts)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	}
}

func loadAlerts(t *testing.T) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile("testdata/alerts.json")
	require.NoError(t, err)
	var decoded []map[string]any
	require.NoError(t, sonic.Unmarshal(raw, &decoded))
	return decoded
}

func TestConnector_Poll_BaselineSilentThenFiringThenResolved(t *testing.T) {
	fake := &fakeGrafana{alerts: loadAlerts(t)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.GrafanaConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
		Token:           "test-token",
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items, "first sighting of an already-active alert is silent")

	unchanged, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Empty(t, unchanged.Items)

	fake.mu.Lock()
	fake.alerts = []map[string]any{}
	fake.mu.Unlock()
	resolved, err := c.Poll(context.Background(), unchanged.NextCursor)
	require.NoError(t, err)
	require.Len(t, resolved.Items, 1)
	require.Equal(t, TypeAlertResolved, resolved.Items[0].Type)
	require.Contains(t, resolved.Items[0].ExternalID, "alert:a1b2c3d4e5f6a7b8:resolved:")

	fake.mu.Lock()
	fake.alerts = loadAlerts(t)
	// A new firing starts now.
	fake.alerts[0]["startsAt"] = "2026-12-01T10:00:00.000Z"
	fake.mu.Unlock()
	firing, err := c.Poll(context.Background(), resolved.NextCursor)
	require.NoError(t, err)
	require.Len(t, firing.Items, 1)
	require.Equal(t, TypeAlertFiring, firing.Items[0].Type)
	require.Equal(t, "HighCPU", firing.Items[0].Title)
}

func TestNew_RequiresToken_Behavior(t *testing.T) {
	_, err := New(config.GrafanaConfig{ConnectorConfig: config.ConnectorConfig{Endpoint: "http://example"}})
	require.Error(t, err)
}
