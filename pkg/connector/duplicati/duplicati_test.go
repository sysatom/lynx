package duplicati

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

type fakeDuplicati struct {
	mu      sync.Mutex
	backups []map[string]any
}

func (f *fakeDuplicati) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/auth/login":
			var body struct {
				Password string `json:"Password"`
			}
			_ = sonic.ConfigDefault.NewDecoder(r.Body).Decode(&body)
			if body.Password != "test-password" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"AccessToken":"test-access","RefreshToken":"test-refresh"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/backups":
			if r.Header.Get("Authorization") != "Bearer test-access" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			body, err := sonic.Marshal(f.backups)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = w.Write(body)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
}

func loadBackups(t *testing.T) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile("testdata/backups.json")
	require.NoError(t, err)
	var decoded []map[string]any
	require.NoError(t, sonic.Unmarshal(raw, &decoded))
	return decoded
}

func TestConnector_Poll_BaselineSilentThenCompletedAndFailed(t *testing.T) {
	fake := &fakeDuplicati{backups: loadBackups(t)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.DuplicatiConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
		Password:        "test-password",
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)

	fake.mu.Lock()
	for _, row := range fake.backups {
		backup := row["Backup"].(map[string]any)
		if backup["ID"] == "1" {
			backup["Metadata"] = map[string]any{
				"LastBackupStarted":  "2026-12-01T01:00:00Z",
				"LastBackupFinished": "2026-12-01T01:04:00Z",
				"LastBackupDuration": "00:04:00.000",
			}
		}
		if backup["ID"] == "2" {
			backup["Metadata"] = map[string]any{
				"LastBackupStarted":  "2026-12-01T02:00:00Z",
				"LastBackupFinished": "2026-12-01T02:01:00Z",
				"LastErrorDate":      "2026-12-01T02:01:00Z",
				"LastErrorMessage":   "Destination folder is missing",
			}
		}
	}
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 2)
	got := map[string]string{}
	for _, it := range next.Items {
		got[it.Title] = it.Type
	}
	require.Equal(t, TypeBackupCompleted, got["Documents"])
	require.Equal(t, TypeBackupFailed, got["Photos"])
}

func TestConnector_Poll_BackfillEmitsOnlyRecent(t *testing.T) {
	fake := &fakeDuplicati{}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.DuplicatiConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m", Backfill: "24h"},
		Password:        "test-password",
	})
	require.NoError(t, err)
	now := time.Now().UTC()
	fake.mu.Lock()
	fake.backups = []map[string]any{
		{"Backup": map[string]any{"ID": "1", "Name": "Recent", "Metadata": map[string]any{"LastBackupFinished": now.Add(-time.Hour).Format(time.RFC3339)}}},
		{"Backup": map[string]any{"ID": "2", "Name": "Old", "Metadata": map[string]any{"LastBackupFinished": now.Add(-72 * time.Hour).Format(time.RFC3339)}}},
	}
	fake.mu.Unlock()
	first, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, first.Items, 1)
	require.Equal(t, "Recent", first.Items[0].Title)
}

func TestNew_RequiresPassword_Behavior(t *testing.T) {
	_, err := New(config.DuplicatiConfig{ConnectorConfig: config.ConnectorConfig{Endpoint: "http://example"}})
	require.Error(t, err)
}
