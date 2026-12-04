package uptimekuma

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync"
	"testing"

	"github.com/bytedance/sonic"
	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/config"
)

type fakeKuma struct {
	mu      sync.Mutex
	body    []byte
	wantTok string
}

func (f *fakeKuma) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.wantTok != "" {
			user, pass, ok := r.BasicAuth()
			if !ok || user != "" || pass != f.wantTok {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
		}
		if r.URL.Path != "/metrics" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		_, _ = w.Write(f.body)
	}
}

func (f *fakeKuma) load(t *testing.T, path string) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	f.body = raw
}

func (f *fakeKuma) setStatus(id string, status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	monitors, err := parseMonitorStatus(f.body)
	if err != nil {
		panic(err)
	}
	found := false
	for i := range monitors {
		if monitors[i].ID == id {
			monitors[i].Status = status
			found = true
			break
		}
	}
	if !found {
		monitors = append(monitors, monitor{ID: id, Name: "Monitor " + id, Status: status})
	}
	f.body = renderMetrics(monitors)
}

func renderMetrics(monitors []monitor) []byte {
	var b []byte
	b = append(b, []byte("# TYPE monitor_status gauge\n")...)
	for _, m := range monitors {
		name := m.Name
		if name == "" {
			name = "Monitor " + m.ID
		}
		line := `monitor_status{monitor_id="` + m.ID + `",monitor_name="` + name + `",monitor_type="http",monitor_url="https://example.com",monitor_hostname="null",monitor_port="null"} ` + strconv.Itoa(m.Status) + "\n"
		b = append(b, []byte(line)...)
	}
	return b
}

func TestConnector_Poll_DownThenUpTransitions(t *testing.T) {
	fake := &fakeKuma{}
	fake.load(t, "testdata/metrics_up.txt")
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.UptimeKumaConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items, "first poll only establishes the baseline")

	fake.setStatus("1", 0)
	down, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, down.Items, 1)
	require.Equal(t, TypeMonitorWentDown, down.Items[0].Type)
	require.Contains(t, down.Items[0].ExternalID, "monitor:1:went_down:")
	require.Equal(t, "Web is down", down.Items[0].Title)

	steady, err := c.Poll(context.Background(), down.NextCursor)
	require.NoError(t, err)
	require.Empty(t, steady.Items, "staying down emits nothing new")

	fake.setStatus("1", 1)
	up, err := c.Poll(context.Background(), steady.NextCursor)
	require.NoError(t, err)
	require.Len(t, up.Items, 1)
	require.Equal(t, TypeMonitorRecovered, up.Items[0].Type)
}

func TestConnector_Poll_BackfillReportsCurrentlyDownMonitor(t *testing.T) {
	fake := &fakeKuma{}
	fake.load(t, "testdata/metrics_down.txt")
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.UptimeKumaConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m", Backfill: "24h"},
	})
	require.NoError(t, err)

	first, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, first.Items, 1, "backfill reports a monitor currently down")
	require.Equal(t, TypeMonitorWentDown, first.Items[0].Type)

	again, err := c.Poll(context.Background(), first.NextCursor)
	require.NoError(t, err)
	require.Empty(t, again.Items, "staying down after the backfill report emits nothing new")
}

func TestConnector_Poll_FirstSeenDownAfterBaselineEmitsNothing(t *testing.T) {
	fake := &fakeKuma{}
	fake.load(t, "testdata/metrics_up.txt")
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.UptimeKumaConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)

	fake.load(t, "testdata/metrics_first_seen_down.txt")
	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Empty(t, next.Items)
}

func TestNew_RequiresEndpoint_Behavior(t *testing.T) {
	_, err := New(config.UptimeKumaConfig{})
	require.Error(t, err)
}

func TestConnector_Poll_UsesBasicAuthToken(t *testing.T) {
	fake := &fakeKuma{wantTok: "uk-secret"}
	fake.load(t, "testdata/metrics_up.txt")
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()

	_, err := New(config.UptimeKumaConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
	})
	require.NoError(t, err)
	unauth := newClient(srv.URL, "")
	_, err = unauth.fetchMonitors(context.Background())
	require.Error(t, err)

	c, err := New(config.UptimeKumaConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
		Token:           "uk-secret",
	})
	require.NoError(t, err)
	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)
}

func payloadMap(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var out map[string]any
	require.NoError(t, sonic.Unmarshal(raw, &out))
	return out
}

func TestConnector_Poll_MaintenanceTransitionsFromFixtures(t *testing.T) {
	fake := &fakeKuma{}
	fake.load(t, "testdata/metrics_up.txt")
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.UptimeKumaConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)

	fake.load(t, "testdata/metrics_maintenance.txt")
	entered, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, entered.Items, 1)
	require.Equal(t, TypeMonitorEnteredMaintenance, entered.Items[0].Type)
	require.Contains(t, entered.Items[0].ExternalID, "monitor:1:entered_maintenance:")
	got := payloadMap(t, entered.Items[0].Payload)
	require.Equal(t, 3, int(got["status"].(float64)))
	require.Equal(t, "1", got["monitor_id"])
	require.Equal(t, "Web", got["monitor_name"])
	require.Equal(t, "Web is in maintenance", entered.Items[0].Title)

	fake.load(t, "testdata/metrics_up_after_maintenance.txt")
	left, err := c.Poll(context.Background(), entered.NextCursor)
	require.NoError(t, err)
	require.Len(t, left.Items, 1)
	require.Equal(t, TypeMonitorLeftMaintenance, left.Items[0].Type)
	got = payloadMap(t, left.Items[0].Payload)
	require.Equal(t, 1, int(got["status"].(float64)))

	fake.load(t, "testdata/metrics_maintenance_again.txt")
	again, err := c.Poll(context.Background(), left.NextCursor)
	require.NoError(t, err)
	require.Len(t, again.Items, 1)
	require.Equal(t, TypeMonitorEnteredMaintenance, again.Items[0].Type)
	fake.load(t, "testdata/metrics_down_after_maintenance.txt")
	down, err := c.Poll(context.Background(), again.NextCursor)
	require.NoError(t, err)
	require.Len(t, down.Items, 1)
	require.Equal(t, TypeMonitorWentDown, down.Items[0].Type)
	got = payloadMap(t, down.Items[0].Payload)
	require.Equal(t, 0, int(got["status"].(float64)))
}

func TestParseMonitorStatus_CompositeKeyWithoutMonitorID(t *testing.T) {
	body := []byte(`monitor_status{monitor_name="Web",monitor_type="http",monitor_url="https://example.com",monitor_hostname="null",monitor_port="null"} 1
`)
	monitors, err := parseMonitorStatus(body)
	require.NoError(t, err)
	require.Len(t, monitors, 1)
	require.Equal(t, "Web|http|https://example.com||", monitors[0].ID)
}
