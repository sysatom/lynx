package drone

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

type fakeDrone struct {
	mu     sync.Mutex
	builds []map[string]any
}

func (f *fakeDrone) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		body, err := sonic.Marshal(f.builds)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	}
}

// setBuild updates one build by id, as the fixture is ordered
// newest first like the real API response.
func (f *fakeDrone) setBuild(id int, status string, finished int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, b := range f.builds {
		// Fixture builds carry float64 ids (decoded JSON) while
		// builds appended by tests carry int ids.
		matches := false
		switch v := b["id"].(type) {
		case float64:
			matches = int(v) == id
		case int:
			matches = v == id
		}
		if matches {
			b["status"] = status
			b["finished"] = finished
		}
	}
}

func loadFixture(t *testing.T) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile("testdata/builds.json")
	require.NoError(t, err)
	var decoded []map[string]any
	require.NoError(t, sonic.Unmarshal(raw, &decoded))
	return decoded
}

func TestConnector_Poll_BaselineSilentThenSucceededAndCreated(t *testing.T) {
	fake := &fakeDrone{builds: loadFixture(t)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.DroneConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
		Token:           "test-token",
		Repos:           []string{"o/r"},
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items, "first poll only establishes the baseline")

	fake.setBuild(71, "success", 1767234000)
	fake.mu.Lock()
	fake.builds = append(fake.builds, map[string]any{"id": 73, "number": 7, "status": "running", "created": 1767237600, "finished": 0})
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 2)
	byExternalID := map[string]string{}
	for _, item := range next.Items {
		byExternalID[item.ExternalID] = item.Type
	}
	require.Equal(t, TypeBuildSucceeded, byExternalID["build:o/r:71:succeeded"])
	require.Equal(t, TypeBuildCreated, byExternalID["build:o/r:73:created"])

	fake.setBuild(73, "failure", 1767241200)

	failed, err := c.Poll(context.Background(), next.NextCursor)
	require.NoError(t, err)
	require.Len(t, failed.Items, 1)
	require.Equal(t, TypeBuildFailed, failed.Items[0].Type)
}

func TestConnector_Poll_BackfillEmitsOnlyRecentCreations(t *testing.T) {
	now := time.Now().UTC()
	fake := &fakeDrone{builds: []map[string]any{
		{"id": 81, "number": 11, "status": "running", "created": now.Add(-time.Hour).Unix(), "finished": 0},
		{"id": 80, "number": 10, "status": "success", "created": now.Add(-72 * time.Hour).Unix(), "finished": now.Add(-71 * time.Hour).Unix()},
	}}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.DroneConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m", Backfill: "24h"},
		Token:           "test-token",
		Repos:           []string{"o/r"},
	})
	require.NoError(t, err)

	first, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, first.Items, 1, "backfill replays recent creations, not outcomes never observed in transition")
	require.Equal(t, TypeBuildCreated, first.Items[0].Type)
	require.Equal(t, "build:o/r:81:created", first.Items[0].ExternalID)
}

func TestNew_RequiresRepos_Behavior(t *testing.T) {
	_, err := New(config.DroneConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: "http://example"},
		Token:           "tok",
	})
	require.Error(t, err)
}

func TestConnector_Poll_StartedAndDistinctOutcomes(t *testing.T) {
	fake := &fakeDrone{builds: []map[string]any{
		{"id": 90, "number": 20, "status": "pending", "created": 1767237600, "started": 0, "finished": 0},
	}}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.DroneConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
		Token:           "test-token",
		Repos:           []string{"o/r"},
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)

	fake.setBuild(90, "running", 0)
	fake.mu.Lock()
	fake.builds[0]["started"] = 1767237660
	fake.mu.Unlock()
	started, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, started.Items, 1)
	require.Equal(t, TypeBuildStarted, started.Items[0].Type)
	require.Equal(t, "build:o/r:90:started", started.Items[0].ExternalID)

	fake.setBuild(90, "killed", 1767238000)
	killed, err := c.Poll(context.Background(), started.NextCursor)
	require.NoError(t, err)
	require.Len(t, killed.Items, 1)
	require.Equal(t, TypeBuildKilled, killed.Items[0].Type)
	require.Equal(t, "build:o/r:90:killed", killed.Items[0].ExternalID)
}

func TestConnector_Poll_ErroredSkippedDeclined_Behavior(t *testing.T) {
	cases := []struct {
		status string
		typ    string
		ext    string
	}{
		{"error", TypeBuildErrored, "build:o/r:91:errored"},
		{"skipped", TypeBuildSkipped, "build:o/r:91:skipped"},
		{"declined", TypeBuildDeclined, "build:o/r:91:declined"},
	}
	for _, tc := range cases {
		t.Run(tc.status, func(t *testing.T) {
			fake := &fakeDrone{builds: []map[string]any{
				{"id": 91, "number": 21, "status": "running", "created": 1767237600, "started": 1767237660, "finished": 0},
			}}
			srv := httptest.NewServer(fake.handler())
			defer srv.Close()
			c, err := New(config.DroneConfig{
				ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
				Token:           "test-token",
				Repos:           []string{"o/r"},
			})
			require.NoError(t, err)
			baseline, err := c.Poll(context.Background(), nil)
			require.NoError(t, err)
			fake.setBuild(91, tc.status, 1767238000)
			next, err := c.Poll(context.Background(), baseline.NextCursor)
			require.NoError(t, err)
			require.Len(t, next.Items, 1)
			require.Equal(t, tc.typ, next.Items[0].Type)
			require.Equal(t, tc.ext, next.Items[0].ExternalID)
		})
	}
}
