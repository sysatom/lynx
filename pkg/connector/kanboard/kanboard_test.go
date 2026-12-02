package kanboard

import (
	"context"
	"io"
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

type fakeKanboard struct {
	mu     sync.Mutex
	open   []map[string]any
	closed []map[string]any
}

func (f *fakeKanboard) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "jsonrpc" || pass != "test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var req struct {
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		if err := sonic.Unmarshal(readBody(r), &req); err != nil || req.Method != "getAllTasks" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		list := f.open
		if status, isFloat := req.Params["status_id"].(float64); isFloat && status == 0 {
			list = f.closed
		}
		w.Header().Set("Content-Type", "application/json")
		body, err := sonic.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "result": list})
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	}
}

func readBody(r *http.Request) []byte {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil
	}
	return body
}

func loadResult(t *testing.T, path string) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var decoded struct {
		Result []map[string]any `json:"result"`
	}
	require.NoError(t, sonic.Unmarshal(raw, &decoded))
	return decoded.Result
}

func loadFixture(t *testing.T) *fakeKanboard {
	t.Helper()
	return &fakeKanboard{
		open:   loadResult(t, "testdata/tasks_open.json"),
		closed: loadResult(t, "testdata/tasks_closed.json"),
	}
}

func TestConnector_Poll_BaselineSilentThenNewTask(t *testing.T) {
	fake := loadFixture(t)
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.KanboardConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
		Token:           "test-token",
		ProjectID:       3,
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items, "first poll only establishes the baseline")

	fake.mu.Lock()
	fake.open = append(fake.open, map[string]any{"id": 43, "title": "Third task", "date_creation": 1767232800, "project_id": 3, "is_active": true})
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 1)
	require.Equal(t, TypeTaskCreated, next.Items[0].Type)
	require.Equal(t, "task:43", next.Items[0].ExternalID)
	require.Equal(t, "Third task", next.Items[0].Title)
}

func TestConnector_Poll_BackfillEmitsOnlyRecentTasks(t *testing.T) {
	now := time.Now().UTC()
	fake := &fakeKanboard{
		open: []map[string]any{
			{"id": 51, "title": "Old task", "date_creation": now.Add(-72 * time.Hour).Unix(), "project_id": 3, "is_active": true},
			{"id": 52, "title": "Recent task", "date_creation": now.Add(-time.Hour).Unix(), "project_id": 3, "is_active": true},
		},
		closed: []map[string]any{},
	}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.KanboardConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m", Backfill: "24h"},
		Token:           "test-token",
		ProjectID:       3,
	})
	require.NoError(t, err)

	first, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, first.Items, 1, "backfill emits only records inside the window")
	require.Equal(t, "task:52", first.Items[0].ExternalID)
}

func TestNew_RequiresProjectID_Behavior(t *testing.T) {
	_, err := New(config.KanboardConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: "http://example"},
		Token:           "tok",
	})
	require.Error(t, err)
}

func TestConnector_Poll_CloseAndReopenAfterBaseline(t *testing.T) {
	fake := loadFixture(t)
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.KanboardConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
		Token:           "test-token",
		ProjectID:       3,
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)

	fake.mu.Lock()
	var moved map[string]any
	open := make([]map[string]any, 0, len(fake.open))
	for _, task := range fake.open {
		if task["id"] == float64(41) || task["id"] == 41 {
			task["is_active"] = false
			task["date_completed"] = 1767234000
			moved = task
			continue
		}
		open = append(open, task)
	}
	fake.open = open
	if moved != nil {
		fake.closed = append(fake.closed, moved)
	}
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 1)
	require.Equal(t, TypeTaskClosed, next.Items[0].Type)
	require.Equal(t, "task:41:closed", next.Items[0].ExternalID)

	fake.mu.Lock()
	moved["is_active"] = true
	moved["date_completed"] = nil
	closed := make([]map[string]any, 0, len(fake.closed))
	for _, task := range fake.closed {
		if task["id"] == float64(41) || task["id"] == 41 {
			continue
		}
		closed = append(closed, task)
	}
	fake.closed = closed
	fake.open = append(fake.open, moved)
	fake.mu.Unlock()

	reopened, err := c.Poll(context.Background(), next.NextCursor)
	require.NoError(t, err)
	require.Len(t, reopened.Items, 1)
	require.Equal(t, TypeTaskReopened, reopened.Items[0].Type)
	require.Equal(t, "task:41:reopened", reopened.Items[0].ExternalID)
}

func TestConnector_Poll_OldLastIDCursorDoesNotReplayCreated(t *testing.T) {
	fake := loadFixture(t)
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.KanboardConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
		Token:           "test-token",
		ProjectID:       3,
	})
	require.NoError(t, err)

	old, err := sonic.Marshal(map[string]any{"initialized": true, "last_id": 42})
	require.NoError(t, err)
	first, err := c.Poll(context.Background(), old)
	require.NoError(t, err)
	require.Empty(t, first.Items, "upgrade poll records current states silently")
}
