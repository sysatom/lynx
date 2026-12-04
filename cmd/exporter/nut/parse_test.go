package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/exporter"
)

const upscOnline = "" +
	"battery.charge: 100\n" +
	"battery.runtime: 2400\n" +
	"ups.status: OL CHRG\n" +
	"ups.load: 12\n"

const upscOnBattery = "" +
	"battery.charge: 40\n" +
	"battery.runtime: 120\n" +
	"ups.status: OB DISCHRG\n" +
	"ups.load: 20\n"

const upscLow = "" +
	"battery.charge: 8\n" +
	"battery.runtime: 60\n" +
	"ups.status: OB LB DISCHRG\n" +
	"ups.load: 20\n"

func TestParseUpsc_FlagsAndRuntime(t *testing.T) {
	u := parseUpsc("ups", upscOnline)
	require.Equal(t, "OL CHRG", u.Status)
	require.True(t, u.online())
	require.False(t, u.onBattery())
	sec, ok := u.runtimeSeconds()
	require.True(t, ok)
	require.Equal(t, 2400, sec)
}

func TestClassifyUPS_TransitionsAndReminder(t *testing.T) {
	online := parseUpsc("ups", upscOnline)
	battery := parseUpsc("ups", upscOnBattery)
	low := parseUpsc("ups", upscLow)
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

	ev, _ := classifyUPS(false, upsSnapshot{}, online, 300, 15*time.Minute, time.Time{}, now)
	require.Empty(t, ev)

	ev, at := classifyUPS(true, online, battery, 300, 15*time.Minute, time.Time{}, now)
	types := eventTypes(ev)
	require.Contains(t, types, "nut.ups.on_battery")
	require.Contains(t, types, "nut.ups.runtime_low")
	require.Equal(t, now, at)

	ev, _ = classifyUPS(true, battery, low, 300, 15*time.Minute, now, now.Add(time.Minute))
	require.Equal(t, []string{"nut.ups.low_battery"}, eventTypes(ev))

	ev, _ = classifyUPS(true, low, online, 300, 15*time.Minute, now, now.Add(time.Minute))
	require.Equal(t, []string{"nut.ups.online"}, eventTypes(ev))

	ev, _ = classifyUPS(true, battery, battery, 300, 15*time.Minute, now, now.Add(15*time.Minute))
	require.Equal(t, []string{"nut.ups.on_battery"}, eventTypes(ev))
	require.Contains(t, ev[0].Title, "still on battery")
}

func eventTypes(ev []upsEvent) []string {
	var out []string
	for _, e := range ev {
		out = append(out, e.Type)
	}
	return out
}

func TestPoller_BaselinesThenIngestsOnBattery(t *testing.T) {
	var posts []event.IngestItem
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Events []event.IngestItem `json:"events"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		posts = append(posts, req.Events...)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"raw_event_id":"re-1","created":true}]}`))
	}))
	t.Cleanup(srv.Close)

	out := upscOnline
	p := &Poller{
		Exec:       func(context.Context, string, ...string) (string, error) { return out, nil },
		Client:     exporter.NewClient(srv.URL, "tok"),
		Names:      []string{"ups"},
		Host:       "homelab",
		RuntimeLow: 300,
		Reminder:   15 * time.Minute,
	}
	require.NoError(t, p.Poll(context.Background()))
	require.Empty(t, posts)
	out = upscOnBattery
	require.NoError(t, p.Poll(context.Background()))
	var types []string
	for _, it := range posts {
		types = append(types, it.Type)
		require.Equal(t, "nut", it.Source)
		require.Contains(t, it.Title, "on homelab")
	}
	require.Contains(t, types, "nut.ups.on_battery")
	require.Contains(t, types, "nut.ups.runtime_low")
}
