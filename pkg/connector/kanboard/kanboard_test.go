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

func cloneMap(t *testing.T, v map[string]any) map[string]any {
	t.Helper()
	raw, err := sonic.Marshal(v)
	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, sonic.Unmarshal(raw, &out))
	return out
}

func payloadMap(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var out map[string]any
	require.NoError(t, sonic.Unmarshal(raw, &out))
	return out
}

func taskByID(t *testing.T, tasks []map[string]any, id int) map[string]any {
	t.Helper()
	for _, task := range tasks {
		switch v := task["id"].(type) {
		case float64:
			if int(v) == id {
				return task
			}
		case int:
			if v == id {
				return task
			}
		}
	}
	t.Fatalf("task %d not in fixture list", id)
	return nil
}

// closeTask copies the documented closed-task shape from
// testdata/tasks_closed.json (is_active false, date_completed and
// date_modification set) onto an open task from testdata/tasks_open.json.
func closeTask(task map[string]any, completed int64) {
	task["is_active"] = false
	task["date_completed"] = completed
	task["date_modification"] = completed
}

func reopenTask(task map[string]any, modified int64) {
	task["is_active"] = true
	task["date_completed"] = nil
	task["date_modification"] = modified
}

func withoutTask(tasks []map[string]any, id int) []map[string]any {
	out := make([]map[string]any, 0, len(tasks))
	for _, task := range tasks {
		switch v := task["id"].(type) {
		case float64:
			if int(v) == id {
				continue
			}
		case int:
			if v == id {
				continue
			}
		}
		out = append(out, task)
	}
	return out
}

func TestConnector_Poll_CloseAndReopenFromFixture(t *testing.T) {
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
	closed := cloneMap(t, taskByID(t, fake.open, 41))
	closeTask(closed, 1767234000)
	fake.open = withoutTask(fake.open, 41)
	fake.closed = append(fake.closed, closed)
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 1)
	require.Equal(t, TypeTaskClosed, next.Items[0].Type)
	require.Equal(t, "task:41:closed", next.Items[0].ExternalID)
	got := payloadMap(t, next.Items[0].Payload)
	require.Equal(t, false, got["is_active"])
	require.Equal(t, int64(1767234000), int64(got["date_completed"].(float64)))
	require.Equal(t, "First task", got["title"])
	require.Equal(t, int64(3), int64(got["project_id"].(float64)))
	require.Contains(t, got, "column_id")
	require.Contains(t, got, "date_creation")

	fake.mu.Lock()
	reopenedTask := cloneMap(t, closed)
	reopenTask(reopenedTask, 1767235000)
	fake.closed = withoutTask(fake.closed, 41)
	fake.open = append(fake.open, reopenedTask)
	fake.mu.Unlock()

	reopened, err := c.Poll(context.Background(), next.NextCursor)
	require.NoError(t, err)
	require.Len(t, reopened.Items, 1)
	require.Equal(t, TypeTaskReopened, reopened.Items[0].Type)
	require.Equal(t, "task:41:reopened", reopened.Items[0].ExternalID)
	got = payloadMap(t, reopened.Items[0].Payload)
	require.Equal(t, true, got["is_active"])
	require.Nil(t, got["date_completed"])
	require.Equal(t, "First task", got["title"])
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

func TestApplyTasks_CreatesAllNewIDsRegardlessOfFetchOrder(t *testing.T) {
	c := &Connector{}
	now := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	cur := cursor{Initialized: true, LastID: 10, States: map[string]string{"10": "open"}}
	items := c.applyTasks(&cur, []task{
		{ID: 12, Title: "Newest", Active: true, DateCreation: now},
		{ID: 10, Title: "Old", Active: true, DateCreation: now.Add(-time.Hour)},
		{ID: 11, Title: "Also new", Active: true, DateCreation: now},
	}, now)
	require.Len(t, items, 2)
	got := map[string]string{}
	for _, it := range items {
		got[it.ExternalID] = it.Type
	}
	require.Equal(t, TypeTaskCreated, got["task:11"])
	require.Equal(t, TypeTaskCreated, got["task:12"])
	require.Equal(t, int64(12), cur.LastID)
}
