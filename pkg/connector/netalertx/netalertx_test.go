package netalertx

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

type fakeNetAlertX struct {
	mu      sync.Mutex
	devices []map[string]any
}

func (f *fakeNetAlertX) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		body, err := sonic.Marshal(map[string]any{"success": true, "devices": f.devices})
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	}
}

func loadFixture(t *testing.T) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile("testdata/devices.json")
	require.NoError(t, err)
	var decoded struct {
		Devices []map[string]any `json:"devices"`
	}
	require.NoError(t, sonic.Unmarshal(raw, &decoded))
	return decoded.Devices
}

func (f *fakeNetAlertX) setStatus(mac string, status string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, d := range f.devices {
		if d["devMAC"] == mac {
			d["devStatus"] = status
			if status == "online" {
				d["devLastConnection"] = time.Now().UTC().Format("2006-01-02 15:04:05")
			}
		}
	}
}

func TestConnector_Poll_PresenceTransitions(t *testing.T) {
	fake := &fakeNetAlertX{devices: loadFixture(t)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.NetAlertXConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
		Token:           "test-token",
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items, "first poll only establishes the baseline")

	fake.setStatus("AA:BB:CC:DD:EE:02", "online")
	connected, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, connected.Items, 1)
	require.Equal(t, TypeDeviceConnected, connected.Items[0].Type)
	require.Contains(t, connected.Items[0].ExternalID, "device:AA:BB:CC:DD:EE:02:connected:")

	fake.setStatus("AA:BB:CC:DD:EE:01", "offline")
	disconnected, err := c.Poll(context.Background(), connected.NextCursor)
	require.NoError(t, err)
	require.Len(t, disconnected.Items, 1)
	require.Equal(t, TypeDeviceDisconnected, disconnected.Items[0].Type)

	fake.setStatus("AA:BB:CC:DD:EE:01", "online")
	reconnected, err := c.Poll(context.Background(), disconnected.NextCursor)
	require.NoError(t, err)
	require.Len(t, reconnected.Items, 1)
	require.Equal(t, TypeDeviceConnected, reconnected.Items[0].Type)
	require.NotNil(t, reconnected.Items[0].OccurredAt)
	require.WithinDuration(t, time.Now().UTC(), *reconnected.Items[0].OccurredAt, 5*time.Second)
}

func TestConnector_Poll_BackfillReportsCurrentlyPresentDevice(t *testing.T) {
	now := time.Now().UTC()
	layout := "2006-01-02 15:04:05"
	fake := &fakeNetAlertX{devices: []map[string]any{
		{"devName": "Phone", "devMAC": "AA:BB:CC:DD:EE:01", "devStatus": "online", "devLastConnection": now.Add(-time.Hour).Format(layout)},
		{"devName": "Laptop", "devMAC": "AA:BB:CC:DD:EE:02", "devStatus": "offline", "devLastConnection": now.Add(-time.Hour).Format(layout)},
	}}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.NetAlertXConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m", Backfill: "24h"},
		Token:           "test-token",
	})
	require.NoError(t, err)

	first, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, first.Items, 1, "backfill reports a device currently present inside the window")
	require.Equal(t, TypeDeviceConnected, first.Items[0].Type)
	require.Contains(t, first.Items[0].ExternalID, "device:AA:BB:CC:DD:EE:01:connected:")
}

func TestConnector_Poll_FirstSeenPresentAfterBaselineEmitsNothing(t *testing.T) {
	fake := &fakeNetAlertX{devices: loadFixture(t)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.NetAlertXConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
		Token:           "test-token",
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)

	// A device that appears already present was never observed
	// arriving, so no edge is fabricated for it.
	fake.mu.Lock()
	fake.devices = append(fake.devices, map[string]any{
		"devName": "Tablet", "devMAC": "AA:BB:CC:DD:EE:03", "devStatus": "online", "devLastConnection": "2026-12-01 12:00:00",
	})
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Empty(t, next.Items)
}

func TestNew_RequiresEndpoint_Behavior(t *testing.T) {
	_, err := New(config.NetAlertXConfig{})
	require.Error(t, err)
}
