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
	mu             sync.Mutex
	issues         []map[string]any
	pulls          []map[string]any
	issuesDisabled bool
	pullsDisabled  bool
}

func (f *fakeGitea) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "token test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		kind := r.URL.Query().Get("type")
		if kind == "pulls" {
			if f.pullsDisabled {
				w.WriteHeader(http.StatusNotFound)
				return
			}
		} else if f.issuesDisabled {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		list := f.issues
		if kind == "pulls" {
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

func issueByID(t *testing.T, issues []map[string]any, id int) map[string]any {
	t.Helper()
	for _, issue := range issues {
		switch v := issue["id"].(type) {
		case float64:
			if int(v) == id {
				return issue
			}
		case int:
			if v == id {
				return issue
			}
		}
	}
	t.Fatalf("issue %d not in fixture list", id)
	return nil
}

// closeIssue applies the documented Gitea Issue closed shape
// (state, closed_at, updated_at) used by testdata/issues.json id 12.
func closeIssue(issue map[string]any, at string) {
	issue["state"] = "closed"
	issue["closed_at"] = at
	issue["updated_at"] = at
}

func reopenIssue(issue map[string]any, at string) {
	issue["state"] = "open"
	issue["closed_at"] = nil
	issue["updated_at"] = at
}

func closePull(pull map[string]any, at string, merged bool) {
	pull["state"] = "closed"
	pull["closed_at"] = at
	pull["updated_at"] = at
	pr, _ := pull["pull_request"].(map[string]any)
	if pr == nil {
		return
	}
	pr["merged"] = merged
	if merged {
		pr["merged_at"] = at
	} else {
		pr["merged_at"] = nil
	}
}

func reopenPull(pull map[string]any, at string) {
	pull["state"] = "open"
	pull["closed_at"] = nil
	pull["updated_at"] = at
	if pr, ok := pull["pull_request"].(map[string]any); ok {
		pr["merged"] = false
		pr["merged_at"] = nil
	}
}

func TestConnector_Poll_IssueCloseAndReopenFromFixture(t *testing.T) {
	fake := loadFixture(t)
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c := newTestConnector(t, srv.URL)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)

	fake.mu.Lock()
	closed := cloneMap(t, issueByID(t, fake.issues, 11))
	closeIssue(closed, "2026-12-01T13:00:00Z")
	fake.issues = []map[string]any{closed, cloneMap(t, issueByID(t, fake.issues, 12))}
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 1)
	require.Equal(t, TypeIssueClosed, next.Items[0].Type)
	require.Equal(t, "issue:o/r:11:closed", next.Items[0].ExternalID)
	got := payloadMap(t, next.Items[0].Payload)
	require.Equal(t, "closed", got["state"])
	require.Equal(t, "2026-12-01T13:00:00Z", got["closed_at"])
	require.Equal(t, "Bug one", got["title"])
	require.NotEmpty(t, got["user"])
	require.NotEmpty(t, got["repository"])
	require.Nil(t, got["pull_request"])

	fake.mu.Lock()
	reopenedIssue := cloneMap(t, closed)
	reopenIssue(reopenedIssue, "2026-12-01T14:00:00Z")
	fake.issues = []map[string]any{reopenedIssue, cloneMap(t, issueByID(t, fake.issues, 12))}
	fake.mu.Unlock()
	reopened, err := c.Poll(context.Background(), next.NextCursor)
	require.NoError(t, err)
	require.Len(t, reopened.Items, 1)
	require.Equal(t, TypeIssueReopened, reopened.Items[0].Type)
	require.Equal(t, "issue:o/r:11:reopened", reopened.Items[0].ExternalID)
	got = payloadMap(t, reopened.Items[0].Payload)
	require.Equal(t, "open", got["state"])
	require.Nil(t, got["closed_at"])
	require.Equal(t, "2026-12-01T14:00:00Z", got["updated_at"])
}

func TestConnector_Poll_PullMergedFromFixture(t *testing.T) {
	fake := loadFixture(t)
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c := newTestConnector(t, srv.URL)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)

	fake.mu.Lock()
	merged := cloneMap(t, fake.pulls[0])
	closePull(merged, "2026-12-01T13:05:00Z", true)
	fake.pulls = []map[string]any{merged}
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 1)
	require.Equal(t, TypePullRequestMerged, next.Items[0].Type)
	require.Equal(t, "pull:o/r:21:merged", next.Items[0].ExternalID)
	got := payloadMap(t, next.Items[0].Payload)
	require.Equal(t, "closed", got["state"])
	require.Equal(t, "2026-12-01T13:05:00Z", got["closed_at"])
	pr, ok := got["pull_request"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, true, pr["merged"])
	require.Equal(t, "2026-12-01T13:05:00Z", pr["merged_at"])
	require.Equal(t, "https://git.example.com/o/r/pulls/3", pr["html_url"])
}

func TestConnector_Poll_PullClosedAndReopenedFromFixture(t *testing.T) {
	fake := loadFixture(t)
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c := newTestConnector(t, srv.URL)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)

	fake.mu.Lock()
	closed := cloneMap(t, fake.pulls[0])
	closePull(closed, "2026-12-01T13:10:00Z", false)
	fake.pulls = []map[string]any{closed}
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 1)
	require.Equal(t, TypePullRequestClosed, next.Items[0].Type)
	require.Equal(t, "pull:o/r:21:closed", next.Items[0].ExternalID)
	got := payloadMap(t, next.Items[0].Payload)
	require.Equal(t, "closed", got["state"])
	pr, ok := got["pull_request"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, false, pr["merged"])
	require.Nil(t, pr["merged_at"])

	fake.mu.Lock()
	reopenedPullReq := cloneMap(t, closed)
	reopenPull(reopenedPullReq, "2026-12-01T14:10:00Z")
	fake.pulls = []map[string]any{reopenedPullReq}
	fake.mu.Unlock()
	reopened, err := c.Poll(context.Background(), next.NextCursor)
	require.NoError(t, err)
	require.Len(t, reopened.Items, 1)
	require.Equal(t, TypePullRequestReopened, reopened.Items[0].Type)
	require.Equal(t, "pull:o/r:21:reopened", reopened.Items[0].ExternalID)
	got = payloadMap(t, reopened.Items[0].Payload)
	require.Equal(t, "open", got["state"])
	require.Nil(t, got["closed_at"])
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

func TestConnector_Poll_SkipsDisabledIssueAndPullUnits(t *testing.T) {
	now := time.Now().UTC().Format(time.RFC3339)
	fake := &fakeGitea{
		issuesDisabled: true,
		pulls: []map[string]any{
			{"id": 30, "title": "Existing PR", "state": "open", "created_at": now, "pull_request": map[string]any{"merged": false}},
		},
	}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c := newTestConnector(t, srv.URL)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)

	fake.mu.Lock()
	fake.pulls = append(fake.pulls, map[string]any{
		"id": 31, "title": "New PR", "state": "open", "created_at": now,
		"pull_request": map[string]any{"merged": false},
	})
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 1)
	require.Equal(t, TypePullRequestCreated, next.Items[0].Type)
	require.Equal(t, "pull:o/r:31", next.Items[0].ExternalID)

	fake.mu.Lock()
	fake.pullsDisabled = true
	fake.issuesDisabled = false
	fake.issues = []map[string]any{
		{"id": 40, "title": "Tracked issue", "state": "open", "created_at": now},
	}
	fake.mu.Unlock()

	again, err := c.Poll(context.Background(), next.NextCursor)
	require.NoError(t, err)
	require.Len(t, again.Items, 1)
	require.Equal(t, TypeIssueCreated, again.Items[0].Type)
	require.Equal(t, "issue:o/r:40", again.Items[0].ExternalID)
}

func TestApplyRecords_CreatesAllNewIDsRegardlessOfFetchOrder(t *testing.T) {
	c := &Connector{}
	now := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	cur := cursor{Initialized: true, LastID: 10, States: map[string]string{
		"issues:o/r:10": "open",
	}}
	// Newest-first, with the previous watermark still in the full list.
	items := c.applyRecords(&cur, []record{
		{ID: 12, Repo: "o/r", Kind: "issues", Title: "Newest", State: "open", CreatedAt: now},
		{ID: 10, Repo: "o/r", Kind: "issues", Title: "Old", State: "open", CreatedAt: now.Add(-time.Hour)},
		{ID: 11, Repo: "o/r", Kind: "issues", Title: "Also new", State: "open", CreatedAt: now},
	}, now)
	require.Len(t, items, 2)
	got := map[string]string{}
	for _, it := range items {
		got[it.ExternalID] = it.Type
	}
	require.Equal(t, TypeIssueCreated, got["issue:o/r:11"])
	require.Equal(t, TypeIssueCreated, got["issue:o/r:12"])
	require.Equal(t, int64(12), cur.LastID)
}
