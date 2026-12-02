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

func cloneMap(t *testing.T, v map[string]any) map[string]any {
	t.Helper()
	raw, err := sonic.Marshal(v)
	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, sonic.Unmarshal(raw, &out))
	return out
}

// fixtureBuild returns a deep copy of one build from testdata/builds.json,
// which mirrors the documented Drone Build object (https://docs.drone.io/api/builds/build_info/).
func fixtureBuild(t *testing.T, id int) map[string]any {
	t.Helper()
	for _, b := range loadFixture(t) {
		switch v := b["id"].(type) {
		case float64:
			if int(v) == id {
				return cloneMap(t, b)
			}
		case int:
			if v == id {
				return cloneMap(t, b)
			}
		}
	}
	t.Fatalf("build %d not in testdata/builds.json", id)
	return nil
}

// applyBuildStatus updates documented Build and Stage status fields on a
// fixture object. errMsg is the documented `error` string and is only set
// when status is "error".
func applyBuildStatus(build map[string]any, status string, started, finished int64, errMsg string) {
	build["status"] = status
	build["started"] = started
	build["finished"] = finished
	if finished > 0 {
		build["updated"] = finished
	} else {
		build["updated"] = started
	}
	if status == "error" {
		build["error"] = errMsg
	}
	if stages, ok := build["stages"].([]any); ok {
		for _, raw := range stages {
			stage, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			stage["status"] = status
			stage["started"] = started
			if finished > 0 {
				stage["finished"] = finished
				stage["updated"] = finished
			} else {
				stage["finished"] = finished
				stage["updated"] = started
			}
		}
	}
}

func payloadMap(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var out map[string]any
	require.NoError(t, sonic.Unmarshal(raw, &out))
	return out
}

func TestConnector_Poll_StartedAndKilledFromFixtureBuild(t *testing.T) {
	// testdata/builds.json id 71 is a documented running Build. Derive
	// pending -> running -> killed from that object instead of a stub.
	pending := fixtureBuild(t, 71)
	applyBuildStatus(pending, "pending", 0, 0, "")
	fake := &fakeDrone{builds: []map[string]any{pending}}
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

	running := fixtureBuild(t, 71)
	fake.mu.Lock()
	fake.builds = []map[string]any{running}
	fake.mu.Unlock()
	started, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, started.Items, 1)
	require.Equal(t, TypeBuildStarted, started.Items[0].Type)
	require.Equal(t, "build:o/r:71:started", started.Items[0].ExternalID)
	got := payloadMap(t, started.Items[0].Payload)
	require.Equal(t, "running", got["status"])
	require.Equal(t, "fix bug", got["message"])
	require.Equal(t, "octocat", got["author_login"])
	require.NotEmpty(t, got["stages"])
	require.NotContains(t, got, "access_token")

	killed := fixtureBuild(t, 71)
	applyBuildStatus(killed, "killed", 1767225660, 1767228000, "")
	fake.mu.Lock()
	fake.builds = []map[string]any{killed}
	fake.mu.Unlock()
	killedRes, err := c.Poll(context.Background(), started.NextCursor)
	require.NoError(t, err)
	require.Len(t, killedRes.Items, 1)
	require.Equal(t, TypeBuildKilled, killedRes.Items[0].Type)
	require.Equal(t, "build:o/r:71:killed", killedRes.Items[0].ExternalID)
	require.NotEqual(t, TypeBuildFailed, killedRes.Items[0].Type)
	require.Equal(t, "killed", payloadMap(t, killedRes.Items[0].Payload)["status"])
}

func TestConnector_Poll_DistinctOutcomesFromFixtureBuild_Behavior(t *testing.T) {
	cases := []struct {
		status string
		typ    string
		ext    string
		errMsg string
	}{
		{"failure", TypeBuildFailed, "build:o/r:71:failed", ""},
		{"error", TypeBuildErrored, "build:o/r:71:errored", "agent unavailable"},
		{"killed", TypeBuildKilled, "build:o/r:71:killed", ""},
		{"skipped", TypeBuildSkipped, "build:o/r:71:skipped", ""},
		{"declined", TypeBuildDeclined, "build:o/r:71:declined", ""},
	}
	for _, tc := range cases {
		t.Run(tc.status, func(t *testing.T) {
			running := fixtureBuild(t, 71)
			fake := &fakeDrone{builds: []map[string]any{running}}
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

			nextBuild := fixtureBuild(t, 71)
			applyBuildStatus(nextBuild, tc.status, 1767225660, 1767228000, tc.errMsg)
			fake.mu.Lock()
			fake.builds = []map[string]any{nextBuild}
			fake.mu.Unlock()
			next, err := c.Poll(context.Background(), baseline.NextCursor)
			require.NoError(t, err)
			require.Len(t, next.Items, 1)
			require.Equal(t, tc.typ, next.Items[0].Type)
			require.Equal(t, tc.ext, next.Items[0].ExternalID)
			got := payloadMap(t, next.Items[0].Payload)
			require.Equal(t, tc.status, got["status"])
			require.Equal(t, "fix bug", got["message"])
			require.NotEmpty(t, got["stages"])
			if tc.status == "error" {
				require.Equal(t, "agent unavailable", got["error"])
			}
			if tc.status != "failure" {
				require.NotEqual(t, TypeBuildFailed, next.Items[0].Type)
			}
		})
	}
}
