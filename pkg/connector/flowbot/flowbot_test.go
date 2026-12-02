package flowbot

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

type fakeFlowbot struct {
	mu           sync.Mutex
	pipelines    []map[string]any
	pipelineRuns []map[string]any
	workflows    []map[string]any
	workflowRuns []map[string]any
}

func (f *fakeFlowbot) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		var data any
		switch r.URL.Path {
		case "/service/automate/pipeline/list":
			data = map[string]any{"pipelines": f.pipelines}
		case "/service/automate/pipeline/runs/notify-disk":
			data = map[string]any{"runs": f.pipelineRuns}
		case "/service/automate/workflow/list":
			data = map[string]any{"workflows": f.workflows}
		case "/service/automate/workflow/runs/nightly":
			data = map[string]any{"runs": f.workflowRuns}
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		body, err := sonic.Marshal(map[string]any{"status": "ok", "data": data})
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	}
}

func loadJSON(t *testing.T, name string, dest any) {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	require.NoError(t, err)
	require.NoError(t, sonic.Unmarshal(raw, dest))
}

func TestConnector_Poll_BaselineSilentThenNewTerminalRuns(t *testing.T) {
	var pipes, pipeRuns, wfs, wfRuns struct {
		Data map[string][]map[string]any `json:"data"`
	}
	loadJSON(t, "pipelines.json", &pipes)
	loadJSON(t, "pipeline_runs.json", &pipeRuns)
	loadJSON(t, "workflows.json", &wfs)
	loadJSON(t, "workflow_runs.json", &wfRuns)
	fake := &fakeFlowbot{
		pipelines:    pipes.Data["pipelines"],
		pipelineRuns: pipeRuns.Data["runs"],
		workflows:    wfs.Data["workflows"],
		workflowRuns: wfRuns.Data["runs"],
	}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.FlowbotConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
		Token:           "test-token",
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)

	fake.mu.Lock()
	fake.pipelineRuns = append(fake.pipelineRuns, map[string]any{
		"id": 12, "pipeline_name": "notify-disk", "status": 4,
		"created_at": "2026-12-01T10:00:00Z", "started_at": "2026-12-01T10:00:00Z",
		"completed_at": "2026-12-01T10:00:02Z", "error": "step failed",
	})
	fake.workflowRuns = append(fake.workflowRuns, map[string]any{
		"id": 4, "workflow_name": "nightly", "status": 3,
		"created_at": "2026-12-01T02:00:00Z", "started_at": "2026-12-01T02:00:00Z",
		"completed_at": "2026-12-01T02:01:00Z", "error": "cancelled by user",
	})
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 2)
	got := map[string]string{}
	for _, it := range next.Items {
		got[it.ExternalID] = it.Type
	}
	require.Equal(t, TypePipelineFailed, got["pipeline-run:12"])
	require.Equal(t, TypeWorkflowFailed, got["workflow-run:4"])
}

func TestConnector_Poll_BackfillEmitsOnlyRecent(t *testing.T) {
	fake := &fakeFlowbot{
		pipelines: []map[string]any{{"name": "notify-disk"}},
		workflows: []map[string]any{},
	}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.FlowbotConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m", Backfill: "24h"},
		Token:           "test-token",
	})
	require.NoError(t, err)
	now := time.Now().UTC()
	fake.mu.Lock()
	fake.pipelineRuns = []map[string]any{
		{"id": 20, "pipeline_name": "notify-disk", "status": 2, "created_at": now.Add(-time.Hour).Format(time.RFC3339), "started_at": now.Add(-time.Hour).Format(time.RFC3339), "completed_at": now.Add(-time.Hour).Format(time.RFC3339)},
		{"id": 19, "pipeline_name": "notify-disk", "status": 2, "created_at": now.Add(-72 * time.Hour).Format(time.RFC3339), "started_at": now.Add(-72 * time.Hour).Format(time.RFC3339), "completed_at": now.Add(-72 * time.Hour).Format(time.RFC3339)},
	}
	fake.mu.Unlock()
	first, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, first.Items, 1)
	require.Equal(t, "pipeline-run:20", first.Items[0].ExternalID)
}

func TestNew_RequiresToken_Behavior(t *testing.T) {
	_, err := New(config.FlowbotConfig{ConnectorConfig: config.ConnectorConfig{Endpoint: "http://example"}})
	require.Error(t, err)
}
