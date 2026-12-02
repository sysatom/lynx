package n8n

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

type fakeN8n struct {
	mu         sync.Mutex
	executions []map[string]any
}

func (f *fakeN8n) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-N8N-API-KEY") != "test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/api/v1/executions" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		body, err := sonic.Marshal(map[string]any{"data": f.executions, "nextCursor": nil})
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	}
}

func loadExecutions(t *testing.T) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile("testdata/executions.json")
	require.NoError(t, err)
	var decoded struct {
		Data []map[string]any `json:"data"`
	}
	require.NoError(t, sonic.Unmarshal(raw, &decoded))
	return decoded.Data
}

func TestConnector_Poll_BaselineSilentThenNewTerminalExecutions(t *testing.T) {
	fake := &fakeN8n{executions: loadExecutions(t)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.N8nConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
		APIKey:          "test-key",
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)

	fake.mu.Lock()
	fake.executions = append([]map[string]any{
		{"id": "1003", "finished": true, "mode": "webhook", "status": "success", "startedAt": "2026-12-01T10:00:00.000Z", "stoppedAt": "2026-12-01T10:00:03.000Z", "workflowId": "wf-1"},
		{"id": "1002", "finished": true, "mode": "manual", "status": "error", "startedAt": "2026-12-01T09:00:00.000Z", "stoppedAt": "2026-12-01T09:00:01.000Z", "workflowId": "wf-1"},
		{"id": "1004", "finished": false, "mode": "webhook", "status": "running", "startedAt": "2026-12-01T11:00:00.000Z", "workflowId": "wf-1"},
	}, fake.executions...)
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 2)
	require.Equal(t, TypeExecutionFailed, next.Items[0].Type)
	require.Equal(t, "execution:1002", next.Items[0].ExternalID)
	require.Equal(t, TypeExecutionSucceeded, next.Items[1].Type)
	require.Equal(t, "execution:1003", next.Items[1].ExternalID)
}

func TestConnector_Poll_BackfillEmitsOnlyRecent(t *testing.T) {
	fake := &fakeN8n{}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.N8nConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m", Backfill: "24h"},
		APIKey:          "test-key",
	})
	require.NoError(t, err)
	now := time.Now().UTC()
	fake.mu.Lock()
	fake.executions = []map[string]any{
		{"id": "recent", "finished": true, "status": "success", "startedAt": now.Add(-time.Hour).Format(time.RFC3339), "stoppedAt": now.Add(-time.Hour).Format(time.RFC3339)},
		{"id": "old", "finished": true, "status": "error", "startedAt": now.Add(-72 * time.Hour).Format(time.RFC3339), "stoppedAt": now.Add(-72 * time.Hour).Format(time.RFC3339)},
	}
	fake.mu.Unlock()
	first, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, first.Items, 1)
	require.Equal(t, "execution:recent", first.Items[0].ExternalID)
}

func TestNew_RequiresAPIKey_Behavior(t *testing.T) {
	_, err := New(config.N8nConfig{ConnectorConfig: config.ConnectorConfig{Endpoint: "http://example"}})
	require.Error(t, err)
}
