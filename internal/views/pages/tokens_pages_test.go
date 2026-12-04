package pages

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAuthPage_ShowsCreateControlsWhenEmpty(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, AuthPage(AuthPageData{CSRFToken: "csrf-token"}).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `<title>Tokens · Lynx</title>`)
	require.Contains(t, html, `<h1>Tokens</h1>`)
	require.Contains(t, html, `href="/app/apps">&larr; Back to Apps</a>`)
	require.Contains(t, html, "Manage ingest and read-only API tokens for exporters, agents, and dashboards.")
	require.Contains(t, html, `class="nav-link is-active" aria-current="page" href="/app/apps">Apps</a>`)
	require.Contains(t, html, "No API tokens yet")
	require.Contains(t, html, "Create an ingest token for exporters, or a read-only token for dashboards.")
	require.Contains(t, html, `id="create-token-scope"`)
	require.Contains(t, html, ">Read-only</option>")
	require.Contains(t, html, `onclick="lynxOpenCreateToken()"`)
	require.Contains(t, html, `id="create-token-dialog"`)
	require.Contains(t, html, `id="create-token-note"`)
	require.Contains(t, html, `id="edit-token-dialog"`)
	require.Contains(t, html, `id="created-token-dialog"`)
	require.NotContains(t, html, "POST /api/v1/tokens")
}

func TestAuthPage_ListsTokensWithRevoke(t *testing.T) {
	created := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	var buf bytes.Buffer
	require.NoError(t, AuthPage(AuthPageData{
		CSRFToken: "csrf-token",
		Tokens: []TokenRow{{
			ID: "token-id-1", Name: "docker-exporter", Note: "nas-01", Scope: "ingest",
			AllowedSources: []string{"docker"}, CreatedAt: created,
		}, {
			ID: "token-id-2", Name: "homepage", Note: "dashboard", Scope: "read",
			CreatedAt: created,
		}},
	}).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "docker-exporter")
	require.Contains(t, html, "nas-01")
	require.Contains(t, html, "docker")
	require.Contains(t, html, ">Ingest<")
	require.Contains(t, html, ">Read-only<")
	require.Contains(t, html, "homepage")
	require.Contains(t, html, `data-token-id="token-id-1"`)
	require.Contains(t, html, `data-token-scope="read"`)
	require.Contains(t, html, `data-token-scope="ingest"`)
	require.Contains(t, html, `onclick="lynxOpenEditToken(this)"`)
	require.Contains(t, html, `onclick="lynxRevokeToken(this)"`)
	require.Contains(t, html, ">Revoke</button>")
	require.Contains(t, html, "row-menu")
	require.NotContains(t, html, "token-hash")
	require.NotContains(t, html, "lynx_")
}
