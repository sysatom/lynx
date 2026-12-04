package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/exporter"
)

const showFixture = "" +
	"Id=docker.service\n" +
	"ActiveState=active\n" +
	"SubState=running\n" +
	"Result=success\n" +
	"Description=Docker Application Container Engine\n" +
	"LoadState=loaded\n" +
	"NRestarts=0\n" +
	"\n" +
	"Id=caddy.service\n" +
	"ActiveState=active\n" +
	"SubState=running\n" +
	"Result=success\n" +
	"Description=Caddy\n" +
	"LoadState=loaded\n" +
	"NRestarts=0\n"

func TestParseSystemctlShow_SplitsUnits(t *testing.T) {
	units := parseSystemctlShow(showFixture)
	require.Len(t, units, 2)
	require.Equal(t, "docker.service", units[0].ID)
	require.Equal(t, "active", units[0].ActiveState)
	require.Equal(t, "running", units[0].SubState)
	require.Equal(t, "caddy.service", units[1].ID)
}

func TestClassifyUnit_BaselineThenFailedAndRecovered(t *testing.T) {
	cur := unitSnapshot{ID: "docker.service", ActiveState: "active", SubState: "running", Result: "success"}
	typ, remember := classifyUnit(false, unitSnapshot{}, cur)
	require.Empty(t, typ)
	require.True(t, remember)

	failed := unitSnapshot{ID: "docker.service", ActiveState: "failed", SubState: "failed", Result: "failed"}
	typ, remember = classifyUnit(true, cur, failed)
	require.Equal(t, "systemd.unit.failed", typ)
	require.True(t, remember)

	typ, remember = classifyUnit(true, failed, cur)
	require.Equal(t, "systemd.unit.recovered", typ)
	require.True(t, remember)

	stopped := unitSnapshot{ID: "docker.service", ActiveState: "inactive", SubState: "dead", Result: "success"}
	typ, remember = classifyUnit(true, cur, stopped)
	require.Equal(t, "systemd.unit.changed", typ)
	require.True(t, remember)

	activating := unitSnapshot{ID: "docker.service", ActiveState: "activating", SubState: "start"}
	typ, remember = classifyUnit(true, cur, activating)
	require.Empty(t, typ)
	require.False(t, remember)
}

func TestPoller_BaselinesThenIngestsFailure(t *testing.T) {
	var posts []event.IngestItem
	var keys []string
	srv := startIngestRecorder(t, func(key string, items []event.IngestItem) {
		keys = append(keys, key)
		posts = append(posts, items...)
	})
	cli := exporter.NewClient(srv, "tok")

	show := showFixture
	p := &Poller{
		Exec: func(_ context.Context, name string, args ...string) (string, error) {
			require.Equal(t, "systemctl", name)
			require.Contains(t, strings.Join(args, " "), "docker.service")
			return show, nil
		},
		Client: cli,
		Bin:    "systemctl",
		Units:  []string{"docker.service", "caddy.service"},
		Host:   "homelab",
	}
	require.NoError(t, p.Poll(context.Background()))
	require.Empty(t, posts, "first poll is a silent baseline")

	show = strings.Replace(show, "Id=docker.service\nActiveState=active\nSubState=running\nResult=success",
		"Id=docker.service\nActiveState=failed\nSubState=failed\nResult=failed", 1)
	require.NoError(t, p.Poll(context.Background()))
	require.Len(t, posts, 1)
	require.Equal(t, "systemd", posts[0].Source)
	require.Equal(t, "systemd.unit.failed", posts[0].Type)
	require.Contains(t, posts[0].Title, "docker.service failed on homelab")
	require.Equal(t, posts[0].ExternalID, keys[0])
	require.Contains(t, posts[0].ExternalID, "homelab:docker.service:systemd.unit.failed")
}

type ingestReq struct {
	Events []event.IngestItem `json:"events"`
}

func startIngestRecorder(t *testing.T, fn func(key string, items []event.IngestItem)) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req ingestReq
		if err := json.Unmarshal(body, &req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		fn(r.Header.Get("Idempotency-Key"), req.Events)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"raw_event_id":"re-1","created":true}]}`))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}
