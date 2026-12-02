package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bytedance/sonic"
	"github.com/stretchr/testify/require"
)

func TestGitHubWebhookEvent_MapsDeliveries_Behavior(t *testing.T) {
	cases := []struct {
		name      string
		eventName string
		payload   map[string]any
		wantType  string
		wantExt   string
		wantTitle string
		wantOK    bool
	}{
		{
			name:      "issue opened",
			eventName: "issues",
			payload:   map[string]any{"action": "opened", "issue": map[string]any{"id": float64(42), "title": "Bug"}},
			wantType:  "github.issue.opened", wantExt: "issue:42:opened", wantTitle: "Bug", wantOK: true,
		},
		{
			name:      "issue closed",
			eventName: "issues",
			payload:   map[string]any{"action": "closed", "issue": map[string]any{"id": float64(42), "title": "Bug"}},
			wantType:  "github.issue.closed", wantExt: "issue:42:closed", wantTitle: "Bug", wantOK: true,
		},
		{
			name:      "unmapped issue action is acknowledged only",
			eventName: "issues",
			payload:   map[string]any{"action": "labeled", "issue": map[string]any{"id": float64(42)}},
			wantOK:    false,
		},
		{
			name:      "push",
			eventName: "push",
			payload:   map[string]any{"repository": map[string]any{"id": float64(7)}, "after": "deadbeef", "ref": "refs/heads/main"},
			wantType:  "github.repo.pushed", wantExt: "push:7:deadbeef", wantTitle: "Push to refs/heads/main", wantOK: true,
		},
		{
			name:      "unmapped event type is acknowledged only",
			eventName: "ping",
			payload:   map[string]any{},
			wantOK:    false,
		},
		{
			name:      "push without repository id is not ingested",
			eventName: "push",
			payload:   map[string]any{"after": "deadbeef"},
			wantOK:    false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			typ, ext, title, ok := githubWebhookEvent(tc.eventName, tc.payload)
			require.Equal(t, tc.wantOK, ok)
			require.Equal(t, tc.wantType, typ)
			require.Equal(t, tc.wantExt, ext)
			require.Equal(t, tc.wantTitle, title)
		})
	}
}

func TestFetchGitHubUser_ReadsPublicIdentity(t *testing.T) {
	var gotAuth, gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotUA = r.Header.Get("User-Agent")
		if r.URL.Path != "/user" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"login":"octocat","id":1,"name":"The Octocat","html_url":"https://github.com/octocat","access_token":"should-be-ignored"}`)
	}))
	t.Cleanup(srv.Close)

	ident, err := fetchGitHubUser(context.Background(), srv.Client(), "secret-token", srv.URL+"/user")
	require.NoError(t, err)
	require.Equal(t, "Bearer secret-token", gotAuth)
	require.Equal(t, "lynx", gotUA)
	require.Equal(t, "octocat", ident.Login)
	require.Equal(t, "The Octocat", ident.Name)
	require.Equal(t, "https://github.com/octocat", ident.ProfileURL)
	require.Equal(t, int64(1), ident.ID)
	meta := ident.Meta()
	require.Equal(t, "octocat", meta["login"])
	require.NotContains(t, meta, "access_token")
	require.NotContains(t, meta, "token")
	raw, err := sonic.Marshal(meta)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "should-be-ignored")
	require.NotContains(t, string(raw), "secret-token")
}

func TestFetchGitHubUser_NonOKStatusHasNoToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"message":"bad token gho_example"}`)
	}))
	t.Cleanup(srv.Close)

	_, err := fetchGitHubUser(context.Background(), srv.Client(), "gho_example", srv.URL)
	require.Error(t, err)
	require.Contains(t, err.Error(), "status 401")
	require.NotContains(t, err.Error(), "gho_example")
	require.NotContains(t, err.Error(), "bad token")
}

func TestGitHubIdentityFromMeta_ReadsOnlyPublicFields(t *testing.T) {
	ident := githubIdentityFromMeta(map[string]any{
		"login": "octocat", "name": "The Octocat",
		"html_url": "https://github.com/octocat", "id": float64(7),
		"access_token": "gho_secret", "token": "nope",
	})
	require.Equal(t, "octocat", ident.Login)
	require.Equal(t, int64(7), ident.ID)
	require.NotContains(t, ident.Meta(), "access_token")
	require.NotContains(t, ident.Meta(), "token")
}

func TestRevokeGitHubAppAuthorization_SucceedsOnNoContentAndNotFound(t *testing.T) {
	var gotPath, gotAuth, gotUA string
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotUA = r.Header.Get("User-Agent")
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		if r.Method != http.MethodDelete {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)

	err := revokeGitHubAppAuthorization(context.Background(), srv.Client(), "client-id", "client-secret", "gho_secret-token", srv.URL+"/applications/client-id/grant")
	require.NoError(t, err)
	require.Equal(t, "/applications/client-id/grant", gotPath)
	require.Equal(t, "lynx", gotUA)
	require.Contains(t, gotAuth, "Basic ")
	require.Contains(t, gotBody, "gho_secret-token")

	srv404 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv404.Close)
	require.NoError(t, revokeGitHubAppAuthorization(context.Background(), srv404.Client(), "id", "secret", "gho_secret-token", srv404.URL))
}

func TestRevokeGitHubAppAuthorization_ErrorHasNoToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"message":"bad token gho_secret-token"}`)
	}))
	t.Cleanup(srv.Close)

	err := revokeGitHubAppAuthorization(context.Background(), srv.Client(), "id", "secret", "gho_secret-token", srv.URL)
	require.Error(t, err)
	require.Contains(t, err.Error(), "status 401")
	require.NotContains(t, err.Error(), "gho_secret-token")
	require.NotContains(t, err.Error(), "bad token")
}

func TestRevokeGitHubAppAuthorization_NoCredentialsIsNoop(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		called = true
	}))
	t.Cleanup(srv.Close)
	require.NoError(t, revokeGitHubAppAuthorization(context.Background(), srv.Client(), "", "secret", "gho_secret-token", srv.URL))
	require.NoError(t, revokeGitHubAppAuthorization(context.Background(), srv.Client(), "id", "", "gho_secret-token", srv.URL))
	require.NoError(t, revokeGitHubAppAuthorization(context.Background(), srv.Client(), "id", "secret", "", srv.URL))
	require.False(t, called)
}
