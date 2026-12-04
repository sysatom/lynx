package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/exporter"
)

const smartOK = `{"smart_status":{"passed":true},"temperature":{"current":35},"ata_smart_attributes":{"table":[{"id":5,"name":"Reallocated_Sector_Ct","when_failed":""}]}}`

const smartFail = `{"smart_status":{"passed":false},"temperature":{"current":71},"ata_smart_attributes":{"table":[{"id":5,"name":"Reallocated_Sector_Ct","when_failed":"FAILING_NOW"}]}}`

const smartCool = `{"smart_status":{"passed":true},"temperature":{"current":40},"ata_smart_attributes":{"table":[{"id":5,"name":"Reallocated_Sector_Ct","when_failed":""}]}}`

func TestParseSmartctlJSON_PassedTempAndPrefail(t *testing.T) {
	ok, err := parseSmartctlJSON("/dev/sda", smartOK)
	require.NoError(t, err)
	require.NotNil(t, ok.Passed)
	require.True(t, *ok.Passed)
	require.True(t, ok.HasTemp)
	require.Equal(t, 35, ok.Temp)
	require.Empty(t, ok.Prefails)

	bad, err := parseSmartctlJSON("/dev/sda", smartFail)
	require.NoError(t, err)
	require.True(t, bad.failed())
	require.Equal(t, 71, bad.Temp)
	require.Len(t, bad.Prefails, 1)
	require.Equal(t, 5, bad.Prefails[0].ID)
}

func TestClassifyDisk_FailedPrefailTempAndRecover(t *testing.T) {
	ok, err := parseSmartctlJSON("/dev/sda", smartOK)
	require.NoError(t, err)
	bad, err := parseSmartctlJSON("/dev/sda", smartFail)
	require.NoError(t, err)
	cool, err := parseSmartctlJSON("/dev/sda", smartCool)
	require.NoError(t, err)

	require.Empty(t, classifyDisk(false, diskSnapshot{}, ok, 60))

	ev := classifyDisk(true, ok, bad, 60)
	types := diskTypes(ev)
	require.Contains(t, types, "smart.disk.failed")
	require.Contains(t, types, "smart.disk.prefail")
	require.Contains(t, types, "smart.disk.temperature_high")

	ev = classifyDisk(true, bad, cool, 60)
	types = diskTypes(ev)
	require.Contains(t, types, "smart.disk.recovered")
	require.Contains(t, types, "smart.disk.temperature_recovered")
}

func diskTypes(ev []diskEvent) []string {
	var out []string
	for _, e := range ev {
		out = append(out, e.Type)
	}
	return out
}

func TestPoller_BaselinesThenIngestsFailure(t *testing.T) {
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

	out := smartOK
	p := &Poller{
		Exec: func(_ context.Context, name string, args ...string) (string, error) {
			require.Equal(t, "smartctl", name)
			require.Contains(t, args, "/dev/sda")
			require.Contains(t, args, "--json=c")
			return out, nil
		},
		Client:    exporter.NewClient(srv.URL, "tok"),
		Bin:       "smartctl",
		Devices:   []string{"/dev/sda"},
		Host:      "homelab",
		TempLimit: 60,
	}
	require.NoError(t, p.Poll(context.Background()))
	require.Empty(t, posts)
	out = smartFail
	require.NoError(t, p.Poll(context.Background()))
	require.NotEmpty(t, posts)
	for _, it := range posts {
		require.Equal(t, "smart", it.Source)
		require.Contains(t, it.ExternalID, "homelab:/dev/sda:")
	}
}

func TestPoller_SudoPrefixesCommand(t *testing.T) {
	p := &Poller{
		Exec: func(_ context.Context, name string, args ...string) (string, error) {
			require.Equal(t, "sudo", name)
			require.Equal(t, []string{"-n", "smartctl", "--json=c", "-H", "-A", "/dev/nvme0n1"}, args)
			return smartOK, nil
		},
		Sudo:    true,
		Bin:     "smartctl",
		Devices: []string{"/dev/nvme0n1"},
		Host:    "homelab",
		seen:    map[string]diskSnapshot{},
	}
	require.NoError(t, p.Poll(context.Background()))
}
