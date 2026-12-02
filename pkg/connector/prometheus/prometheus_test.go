package prometheus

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

type fakePrometheus struct {
	mu     sync.Mutex
	alerts []map[string]any
}

func (f *fakePrometheus) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/alerts" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		body, err := sonic.Marshal(map[string]any{
			"status": "success",
			"data":   map[string]any{"alerts": f.alerts},
		})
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
	var decoded struct {
		Data struct {
			Alerts []map[string]any `json:"alerts"`
		} `json:"data"`
	}
	require.NoError(t, sonic.Unmarshal(raw, &decoded))
	return decoded.Data.Alerts
}

func TestConnector_Poll_BaselineSilentThenFiringThenResolved(t *testing.T) {
	fake := &fakePrometheus{alerts: loadAlerts(t)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.PrometheusConfig{ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"}})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)

	fake.mu.Lock()
	fake.alerts = []map[string]any{}
	fake.mu.Unlock()
	resolved, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, resolved.Items, 1)
	require.Equal(t, TypeAlertResolved, resolved.Items[0].Type)
	require.Contains(t, resolved.Items[0].ExternalID, "alert:alertname=HighRequestLatency,")

	fake.mu.Lock()
	fake.alerts = loadAlerts(t)
	fake.alerts[0]["activeAt"] = "2026-12-01T10:00:00.000Z"
	fake.mu.Unlock()
	firing, err := c.Poll(context.Background(), resolved.NextCursor)
	require.NoError(t, err)
	require.Len(t, firing.Items, 1)
	require.Equal(t, TypeAlertFiring, firing.Items[0].Type)
	require.Equal(t, "HighRequestLatency", firing.Items[0].Title)
}

func TestNew_RequiresEndpoint_Behavior(t *testing.T) {
	_, err := New(config.PrometheusConfig{})
	require.Error(t, err)
}
