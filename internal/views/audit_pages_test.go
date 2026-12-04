package views

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAuditPage_RendersFiltersAndEmptyState(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, AuditPage(AuditPageData{CSRFToken: "csrf-token", RetentionDays: 90}).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `class="nav-link is-active" aria-current="page" href="/app/audit">Audit</a>`)
	require.Contains(t, html, `name="action"`)
	require.Contains(t, html, `name="result"`)
	require.Contains(t, html, "No audit events match these filters")
	require.Contains(t, html, `class="card events-filter"`)
	require.Contains(t, html, `class="btn btn-primary"`)
	require.Contains(t, html, ">Filter</button>")
	require.Contains(t, html, `class="audit-retention"`)
	require.Contains(t, html, "Entries older than 90 days are removed automatically.")
}

func TestAuditPage_RendersTableCardShortIDsAndLabels(t *testing.T) {
	at := time.Date(2026, 12, 4, 6, 30, 0, 0, time.UTC)
	actor := "6d354a25-aaaa-4bbb-8ccc-dddddddd58fe"
	targetID := "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeee1"
	var buf bytes.Buffer
	require.NoError(t, AuditPage(AuditPageData{
		CSRFToken:     "csrf-token",
		RetentionDays: 90,
		Rows: []AuditRow{{
			At:         at,
			ActorID:    actor,
			Action:     "pipeline.update",
			TargetType: "pipeline",
			TargetID:   targetID,
			TargetName: "error",
			Result:     "success",
			IP:         "127.0.0.1",
		}},
	}).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `<div class="card">`)
	require.Contains(t, html, `class="table-wrap"`)
	require.Contains(t, html, `Time<span data-local-offset></span>`)
	require.Contains(t, html, `data-local="clock"`)
	require.Contains(t, html, ">2026-12-04 06:30:00</time>")
	require.NotContains(t, html, "06:30:00 UTC")
	require.NotContains(t, html, "GMT+8")
	require.Contains(t, html, `class="code-chip audit-action"`)
	require.Contains(t, html, "pipeline.update")
	require.Contains(t, html, ">Success</span>")
	require.NotContains(t, html, ">success</span>")
	require.Contains(t, html, `class="audit-target-kind"`)
	require.Contains(t, html, ">pipeline</span>")
	require.Contains(t, html, ">error</span>")
	require.NotContains(t, html, "pipeline error")
	require.Contains(t, html, "6d354a25…58fe")
	require.Contains(t, html, `data-copy="`+actor+`"`)
	require.Contains(t, html, `title="`+actor+`"`)
	require.Contains(t, html, `class="muted"`)
	require.Contains(t, html, "—")
	require.Contains(t, html, `class="event-when"`)
	require.Contains(t, html, `onclick="lynxCopyAuditID(this)"`)
}

func TestShortUUIDAndResultLabel(t *testing.T) {
	short, ok := ShortUUID("6d354a25-aaaa-4bbb-8ccc-dddddddd58fe")
	require.True(t, ok)
	require.Equal(t, "6d354a25…58fe", short)

	plain, ok := ShortUUID("error")
	require.False(t, ok)
	require.Equal(t, "error", plain)

	_, ok = ShortUUID("6d354a25aaaa4bbb8cccdddddddd58fe")
	require.False(t, ok)

	require.Equal(t, "Success", AuditResultLabel("success"))
	require.Equal(t, "Failure", AuditResultLabel("failure"))
	require.Equal(t, "error", AuditRow{TargetName: "error", TargetID: "id"}.TargetRef())
	require.Equal(t, "id-1", AuditRow{TargetID: "id-1"}.TargetRef())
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
