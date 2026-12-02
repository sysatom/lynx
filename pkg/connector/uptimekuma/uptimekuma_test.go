package uptimekuma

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

type fakeKuma struct {
	mu         sync.Mutex
	statusPage map[string]any
	heartbeats map[string]any
}

func (f *fakeKuma) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		payload := f.heartbeats
		if r.URL.Path == "/api/status-page/default" {
			payload = f.statusPage
		}
		body, err := sonic.Marshal(payload)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	}
}

func loadJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, sonic.Unmarshal(raw, &decoded))
	return decoded
}

func loadFixture(t *testing.T) *fakeKuma {
	t.Helper()
	return &fakeKuma{
		statusPage: loadJSON(t, "testdata/status_page.json"),
		heartbeats: loadJSON(t, "testdata/heartbeats.json"),
	}
}

func (f *fakeKuma) setStatus(id string, status int, at string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	list := f.heartbeats["heartbeatList"].(map[string]any)
	list[id] = []map[string]any{{"monitorID": 1, "status": status, "time": at, "msg": "", "ping": 10, "important": true, "duration": 60}}
}

func TestConnector_Poll_DownThenUpTransitions(t *testing.T) {
	fake := loadFixture(t)
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.UptimeKumaConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items, "first poll only establishes the baseline")

	fake.setStatus("1", 0, "2026-12-01 12:00:00.000")
	down, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, down.Items, 1)
	require.Equal(t, TypeMonitorWentDown, down.Items[0].Type)
	require.Contains(t, down.Items[0].ExternalID, "monitor:1:went_down:")
	require.Equal(t, "Web is down", down.Items[0].Title)

	steady, err := c.Poll(context.Background(), down.NextCursor)
	require.NoError(t, err)
	require.Empty(t, steady.Items, "staying down emits nothing new")

	fake.setStatus("1", 1, "2026-12-01 12:30:00.000")
	up, err := c.Poll(context.Background(), steady.NextCursor)
	require.NoError(t, err)
	require.Len(t, up.Items, 1)
	require.Equal(t, TypeMonitorRecovered, up.Items[0].Type)
}

func TestConnector_Poll_BackfillReportsCurrentlyDownMonitor(t *testing.T) {
	fake := loadFixture(t)
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.UptimeKumaConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m", Backfill: "24h"},
	})
	require.NoError(t, err)

	at := time.Now().UTC().Format("2006-01-02 15:04:05")
	fake.setStatus("1", 0, at)
	first, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, first.Items, 1, "backfill reports a monitor currently down inside the window")
	require.Equal(t, TypeMonitorWentDown, first.Items[0].Type)

	again, err := c.Poll(context.Background(), first.NextCursor)
	require.NoError(t, err)
	require.Empty(t, again.Items, "staying down after the backfill report emits nothing new")
}

func TestConnector_Poll_FirstSeenDownAfterBaselineEmitsNothing(t *testing.T) {
	fake := loadFixture(t)
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.UptimeKumaConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)

	// A monitor that appears already down was never observed going
	// down, so no edge is fabricated for it.
	fake.setStatus("3", 0, "2026-12-01 12:00:00")
	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Empty(t, next.Items)
}

func TestNew_RequiresEndpoint_Behavior(t *testing.T) {
	_, err := New(config.UptimeKumaConfig{})
	require.Error(t, err)
}

func payloadMap(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var out map[string]any
	require.NoError(t, sonic.Unmarshal(raw, &out))
	return out
}

func (f *fakeKuma) loadHeartbeats(t *testing.T, path string) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.heartbeats = loadJSON(t, path)
}

func TestConnector_Poll_MaintenanceTransitionsFromFixtures(t *testing.T) {
	// Each poll after the baseline serves a full status-page heartbeat
	// envelope derived from testdata/heartbeats.json. Maintenance beats
	// use documented status 3, msg "Monitor under maintenance", and a
	// null ping (Uptime Kuma wiki heartbeat object / public heartbeat feed).
	fake := loadFixture(t)
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.UptimeKumaConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)

	fake.loadHeartbeats(t, "testdata/heartbeats_maintenance.json")
	entered, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, entered.Items, 1)
	require.Equal(t, TypeMonitorEnteredMaintenance, entered.Items[0].Type)
	require.Contains(t, entered.Items[0].ExternalID, "monitor:1:entered_maintenance:")
	got := payloadMap(t, entered.Items[0].Payload)
	require.Equal(t, 3, int(got["status"].(float64)))
	require.Equal(t, "Monitor under maintenance", got["msg"])
	require.Nil(t, got["ping"])
	require.Equal(t, true, got["important"])
	require.Equal(t, 1, int(got["monitorID"].(float64)))
	require.Contains(t, got, "retries")
	require.Contains(t, got, "downCount")
	require.Equal(t, "Web is in maintenance", entered.Items[0].Title)

	fake.loadHeartbeats(t, "testdata/heartbeats_up_after_maintenance.json")
	left, err := c.Poll(context.Background(), entered.NextCursor)
	require.NoError(t, err)
	require.Len(t, left.Items, 1)
	require.Equal(t, TypeMonitorLeftMaintenance, left.Items[0].Type)
	got = payloadMap(t, left.Items[0].Payload)
	require.Equal(t, 1, int(got["status"].(float64)))
	require.Equal(t, "200 - OK", got["msg"])

	// maintenance -> down is the down edge only.
	fake.loadHeartbeats(t, "testdata/heartbeats_maintenance_again.json")
	again, err := c.Poll(context.Background(), left.NextCursor)
	require.NoError(t, err)
	require.Len(t, again.Items, 1)
	require.Equal(t, TypeMonitorEnteredMaintenance, again.Items[0].Type)
	fake.loadHeartbeats(t, "testdata/heartbeats_down_after_maintenance.json")
	down, err := c.Poll(context.Background(), again.NextCursor)
	require.NoError(t, err)
	require.Len(t, down.Items, 1)
	require.Equal(t, TypeMonitorWentDown, down.Items[0].Type)
	got = payloadMap(t, down.Items[0].Payload)
	require.Equal(t, 0, int(got["status"].(float64)))
	require.Nil(t, got["ping"])
}
