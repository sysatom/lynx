package gitea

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

type fakeGitea struct {
	mu     sync.Mutex
	issues []map[string]any
	pulls  []map[string]any
}

func (f *fakeGitea) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "token test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		list := f.issues
		if r.URL.Query().Get("type") == "pulls" {
			list = f.pulls
		}
		w.Header().Set("Content-Type", "application/json")
		body, err := sonic.Marshal(list)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	}
}

func loadList(t *testing.T, path string) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var decoded []map[string]any
	require.NoError(t, sonic.Unmarshal(raw, &decoded))
	return decoded
}

func loadFixture(t *testing.T) *fakeGitea {
	t.Helper()
	return &fakeGitea{
		issues: loadList(t, "testdata/issues.json"),
		pulls:  loadList(t, "testdata/pulls.json"),
	}
}

func newTestConnector(t *testing.T, url string) *Connector {
	t.Helper()
	c, err := New(config.GiteaConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: url, Interval: "1m"},
		Token:           "test-token",
		Repos:           []string{"o/r"},
	})
	require.NoError(t, err)
	return c
}

func TestConnector_Poll_BaselineSilentThenNewIssueAndPull(t *testing.T) {
	fake := loadFixture(t)
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c := newTestConnector(t, srv.URL)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items, "first poll only establishes the baseline")

	fake.mu.Lock()
	// Gitea issue and pull request ids share one instance-wide sequence,
	// so a record created after the baseline pull (id 21) has a higher id.
	fake.issues = append(fake.issues, map[string]any{"id": 22, "title": "Bug three", "created_at": "2026-12-01T12:00:00Z"})
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 1)
	require.Equal(t, TypeIssueCreated, next.Items[0].Type)
	require.Equal(t, "issue:o/r:22", next.Items[0].ExternalID)
	require.Equal(t, "Bug three", next.Items[0].Title)

	again, err := c.Poll(context.Background(), next.NextCursor)
	require.NoError(t, err)
	require.Empty(t, again.Items)
}

func TestConnector_Poll_BackfillEmitsOnlyRecentIssues(t *testing.T) {
	now := time.Now().UTC()
	fake := &fakeGitea{
		issues: []map[string]any{
			{"id": 51, "title": "Old issue", "created_at": now.Add(-72 * time.Hour).Format(time.RFC3339)},
			{"id": 52, "title": "Recent issue", "created_at": now.Add(-time.Hour).Format(time.RFC3339)},
		},
		pulls: []map[string]any{},
	}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.GiteaConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m", Backfill: "24h"},
		Token:           "test-token",
		Repos:           []string{"o/r"},
	})
	require.NoError(t, err)

	first, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, first.Items, 1, "backfill emits only records inside the window")
	require.Equal(t, "issue:o/r:52", first.Items[0].ExternalID)
}

func TestNew_RequiresTokenAndRepos_Behavior(t *testing.T) {
	_, err := New(config.GiteaConfig{ConnectorConfig: config.ConnectorConfig{Endpoint: "http://example"}})
	require.Error(t, err)
	_, err = New(config.GiteaConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: "http://example"},
		Token:           "tok",
	})
	require.Error(t, err)
}

func TestConnector_Poll_CloseReopenAndMergeAfterBaseline(t *testing.T) {
	fake := loadFixture(t)
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c := newTestConnector(t, srv.URL)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)

	fake.mu.Lock()
	for _, issue := range fake.issues {
		if issue["id"] == float64(11) || issue["id"] == 11 {
			issue["state"] = "closed"
			issue["closed_at"] = "2026-12-01T13:00:00Z"
		}
	}
	fake.pulls[0]["state"] = "closed"
	fake.pulls[0]["closed_at"] = "2026-12-01T13:05:00Z"
	pr, _ := fake.pulls[0]["pull_request"].(map[string]any)
	if pr == nil {
		pr = map[string]any{}
		fake.pulls[0]["pull_request"] = pr
	}
	pr["merged"] = true
	pr["merged_at"] = "2026-12-01T13:05:00Z"
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	byExternalID := map[string]string{}
	for _, item := range next.Items {
		byExternalID[item.ExternalID] = item.Type
	}
	require.Equal(t, TypeIssueClosed, byExternalID["issue:o/r:11:closed"])
	require.Equal(t, TypePullRequestMerged, byExternalID["pull:o/r:21:merged"])
	require.NotContains(t, byExternalID, "issue:o/r:12:closed", "already-closed issue has no fabricated close edge")
	require.Len(t, next.Items, 2)

	fake.mu.Lock()
	for _, issue := range fake.issues {
		if issue["id"] == float64(11) || issue["id"] == 11 {
			issue["state"] = "open"
			issue["closed_at"] = nil
			issue["updated_at"] = "2026-12-01T14:00:00Z"
		}
	}
	fake.mu.Unlock()
	reopened, err := c.Poll(context.Background(), next.NextCursor)
	require.NoError(t, err)
	require.Len(t, reopened.Items, 1)
	require.Equal(t, TypeIssueReopened, reopened.Items[0].Type)
	require.Equal(t, "issue:o/r:11:reopened", reopened.Items[0].ExternalID)
}

func TestConnector_Poll_OldLastIDCursorDoesNotReplayCreated(t *testing.T) {
	fake := loadFixture(t)
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c := newTestConnector(t, srv.URL)

	// Pre-upgrade cursor: watermark only, no states map.
	old, err := sonic.Marshal(map[string]any{"initialized": true, "last_id": 21})
	require.NoError(t, err)
	first, err := c.Poll(context.Background(), old)
	require.NoError(t, err)
	require.Empty(t, first.Items, "upgrade poll records current states silently")

	fake.mu.Lock()
	for _, issue := range fake.issues {
		if issue["id"] == float64(11) || issue["id"] == 11 {
			issue["state"] = "closed"
			issue["closed_at"] = "2026-12-01T13:00:00Z"
		}
	}
	fake.mu.Unlock()
	next, err := c.Poll(context.Background(), first.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 1)
	require.Equal(t, TypeIssueClosed, next.Items[0].Type)
	require.Equal(t, "issue:o/r:11:closed", next.Items[0].ExternalID)
}
