package views

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAuditPage_RendersFiltersAndEmptyState(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, AuditPage(AuditPageData{CSRFToken: "csrf-token", RetentionDays: 90}).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `class="nav-link is-active" aria-current="page" href="/app/audit">Audit</a>`)
	require.Contains(t, html, `name="action"`)
	require.Contains(t, html, `name="result"`)
	require.Contains(t, html, "No audit events match these filters.")
	require.Contains(t, html, "Entries older than 90 days are removed automatically.")
}

func TestAuditRowLabelsAndURL(t *testing.T) {
	require.Empty(t, AuditRow{}.TargetLabel())
	require.Equal(t, "pipeline", AuditRow{TargetType: "pipeline"}.TargetLabel())
	require.Equal(t, "abc", AuditRow{TargetID: "abc"}.TargetLabel())
	require.Equal(t, "pipeline ops", AuditRow{TargetType: "pipeline", TargetName: "ops"}.TargetLabel())
	require.Equal(t, "token tok-1", AuditRow{TargetType: "token", TargetID: "tok-1"}.TargetLabel())

	require.Empty(t, AuditRow{}.ContextLabel())
	require.Equal(t, "method=totp reason=locked kind=webhook", AuditRow{Context: map[string]any{
		"method": "totp", "reason": "locked", "kind": "webhook", "password": "x",
	}}.ContextLabel())

	require.Equal(t, "/app/audit/rows", AuditRowsURL("", "", "", ""))
	require.Contains(t, AuditRowsURL("login", "failure", "2026-12-04T00:00:00Z", "id-1"), "/app/audit/rows?")
	require.Contains(t, AuditRowsURL("login", "failure", "2026-12-04T00:00:00Z", "id-1"), "action=login")
	require.Contains(t, AuditRowsURL("login", "failure", "2026-12-04T00:00:00Z", "id-1"), "result=failure")
	require.Contains(t, AuditRowsURL("login", "failure", "2026-12-04T00:00:00Z", "id-1"), "cursor_id=id-1")
}
