package views

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/sysatom/lynx/pkg/pipeline"
)

func TestSetupPage_RendersOperableStepsNotRawJSON(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, SetupPage("csrf-token").Render(context.Background(), &buf))
	html := buf.String()

	for _, id := range []string{
		`id="setup-form"`,
		`id="password-confirm"`,
		`id="setup-error"`,
		`id="setup-result"`,
		`id="totp-qr"`,
		`id="totp-verify-code"`,
		`id="totp-verify-btn"`,
		`id="totp-verify-ok"`,
		`id="totp-secret"`,
		`id="otpauth-link"`,
		`id="recovery-codes"`,
		`id="ingest-token"`,
		`id="saved-confirm"`,
		`id="setup-finish"`,
	} {
		require.Contains(t, html, id)
	}
	require.Contains(t, html, "/static/js/qrcode.js")
	require.Contains(t, html, "Go to sign in")
	require.NotContains(t, html, `id="out"`)
	require.NotContains(t, html, "<pre")
}

func TestLoginPage_ShowsSetupLinkOnlyBeforeSetup(t *testing.T) {
	var before bytes.Buffer
	require.NoError(t, LoginPage("", true).Render(context.Background(), &before))
	require.Contains(t, before.String(), `href="/app/setup"`)
	require.Contains(t, before.String(), "First-time setup")

	var after bytes.Buffer
	require.NoError(t, LoginPage("", false).Render(context.Background(), &after))
	require.NotContains(t, after.String(), "/app/setup")
	require.NotContains(t, after.String(), "First-time setup")
}

func TestLoginPage_SubmitsAsFormWithInlineError(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, LoginPage("", false).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `<form id="login-form"`)
	require.Contains(t, html, `id="login-error"`)
	require.Contains(t, html, `id="login-submit"`)
	require.Contains(t, html, `autocomplete="current-password"`)
	require.Contains(t, html, `autocomplete="one-time-code"`)
}

func TestLayout_ShowsLogoutOnlyWhenAuthenticated(t *testing.T) {
	var anon bytes.Buffer
	require.NoError(t, LoginPage("", false).Render(context.Background(), &anon))
	require.NotContains(t, anon.String(), "Log out")
	require.NotContains(t, anon.String(), "lynxLogout")
	require.NotContains(t, anon.String(), `class="site-header`)
	require.NotContains(t, anon.String(), `href="/app/events"`)

	var authed bytes.Buffer
	require.NoError(t, HealthPage(HealthPageData{CSRFToken: "csrf-token"}).Render(context.Background(), &authed))
	require.Contains(t, authed.String(), `class="site-header`)
	require.Contains(t, authed.String(), "Log out")
	require.Contains(t, authed.String(), "lynxLogout")
	require.Contains(t, authed.String(), "/static/js/app.js")
}

func TestLayout_UsesLocalAssetsOnlyAndMarksCurrentNav(t *testing.T) {
	var buf bytes.Buffer
	page := EventsPage(EventsPageData{CSRFToken: "csrf-token"})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `href="/static/css/app.css"`)
	require.NotContains(t, html, "cdn.jsdelivr.net")
	require.NotContains(t, html, "cdn.tailwindcss.com")
	require.Contains(t, html, `class="nav-link is-active" aria-current="page" href="/app/events"`)
}

func TestEventsPage_ShowsEmptyStateWhenNoEvents(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, EventsPage(EventsPageData{}).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "No events yet")
	require.NotContains(t, html, `id="events-tbody"`)
}

func TestEventsPage_RendersSeverityBadgeAndTimestamp(t *testing.T) {
	occurred := time.Date(2026, 12, 2, 3, 4, 5, 0, time.UTC)
	var buf bytes.Buffer
	page := EventsPage(EventsPageData{Rows: []EventRow{{
		ID: "e1", Icon: "i", Title: "Disk full", Type: "docker.health",
		Severity: "critical", Status: "unread", OccurredAt: occurred,
	}}})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `class="badge badge-critical"`)
	require.Contains(t, html, `datetime="2026-12-02T03:04:05Z"`)
	require.Contains(t, html, "2026-12-02 03:04 UTC")
	require.Contains(t, html, "New")
}

func TestEventsPage_RendersSearchFiltersAndPagination(t *testing.T) {
	occurred := time.Date(2026, 12, 2, 3, 4, 5, 0, time.UTC)
	filter := EventFilter{Search: "disk", Type: "docker.health", Severity: "critical", Status: "unread"}
	data := EventsPageData{
		Rows: []EventRow{{
			ID: "e51", Icon: "i", Title: "Disk full", Type: "docker.health",
			Severity: "critical", Status: "unread", OccurredAt: occurred,
		}},
		Filter: filter,
		Types:  []string{"demo.ping", "docker.health"},
		Page:   2, PageSize: 50, TotalPages: 3, Total: 120,
		Pages: EventPageLinks(filter, 2, 3),
	}
	data.PrevURL = EventsURL(filter, 1)
	data.NextURL = EventsURL(filter, 3)

	var buf bytes.Buffer
	require.NoError(t, EventsPage(data).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `id="events-search"`)
	require.Contains(t, html, `name="q"`)
	require.Contains(t, html, `value="disk"`)
	require.Contains(t, html, `name="type"`)
	require.Contains(t, html, `<option value="docker.health" selected>`)
	require.Contains(t, html, `<option value="critical" selected>`)
	require.Contains(t, html, `<option value="unread" selected>`)
	require.Contains(t, html, `id="events-results"`)
	require.Contains(t, html, `aria-label="Event pages"`)
	require.Contains(t, html, "Page 2 of 3")
	require.Contains(t, html, "page=3")
	require.Contains(t, html, "q=disk")
	require.NotContains(t, html, "Load more")
	require.NotContains(t, html, "events-load-more")
	require.NotContains(t, html, "/app/events/rows")
}

func TestEventsPage_ShowsNoMatchStateWhenFilteredAndEmpty(t *testing.T) {
	var buf bytes.Buffer
	page := EventsPage(EventsPageData{Filter: EventFilter{Search: "nope"}})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "No events match your filters")
	require.NotContains(t, html, "No events yet")
}

func TestEventsURL_PreservesFiltersAndOmitsFirstPage(t *testing.T) {
	filter := EventFilter{Search: "disk full", Type: "docker.health", Severity: "critical"}
	require.Equal(t, "/app/events?q=disk+full&severity=critical&type=docker.health", EventsURL(filter, 1))
	require.Equal(t, "/app/events?page=2&q=disk+full&severity=critical&type=docker.health", EventsURL(filter, 2))
	require.Equal(t, "/app/events", EventsURL(EventFilter{}, 1))
}

func TestEventPageLinks_CollapsesDistantPages(t *testing.T) {
	links := EventPageLinks(EventFilter{}, 5, 10)
	var numbers []int
	ellipses := 0
	for _, l := range links {
		if l.Ellipsis {
			ellipses++
			continue
		}
		numbers = append(numbers, l.Number)
		if l.Number == 5 {
			require.True(t, l.Current)
		}
	}
	require.Equal(t, []int{1, 4, 5, 6, 10}, numbers)
	require.Equal(t, 2, ellipses)
	require.Nil(t, EventPageLinks(EventFilter{}, 1, 1))
}

func TestEventDetailPage_RendersPayloadEscaped(t *testing.T) {
	occurred := time.Date(2026, 12, 2, 3, 4, 5, 0, time.UTC)
	var buf bytes.Buffer
	page := EventDetailPage(EventDetailData{
		ID: "e1", Title: "Disk full", Type: "docker.health", Severity: "critical",
		RawEventID: "re1", OccurredAt: occurred,
		Payload: "{\n  \"name\": \"<b>disk</b>\",\n  \"free\": 0\n}",
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "Payload")
	require.Contains(t, html, `class="payload-pre"`)
	require.Contains(t, html, "&lt;b&gt;disk&lt;/b&gt;")
	require.NotContains(t, html, "<b>disk</b>")
	require.Contains(t, html, `&#34;free&#34;: 0`)
}

func TestEventDetailPage_ShowsPayloadUnavailableWithoutRawEvent(t *testing.T) {
	var buf bytes.Buffer
	page := EventDetailPage(EventDetailData{ID: "e1", Title: "Disk full"})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "Payload unavailable")
	require.NotContains(t, html, `class="payload-pre"`)
}

func TestHealthPage_RendersCounters(t *testing.T) {
	var buf bytes.Buffer
	page := HealthPage(HealthPageData{OutboxDepth: 2, RawEvents: 10, Events: 9})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "Outbox depth")
	require.Contains(t, html, ">2<")
	require.Contains(t, html, ">10<")
	require.Contains(t, html, ">9<")
	require.Contains(t, html, "No recent errors")
}

func TestHealthPage_RendersRecentErrors(t *testing.T) {
	var buf bytes.Buffer
	page := HealthPage(HealthPageData{RecentErrors: []HealthErrorRow{
		{Time: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC), Message: "outbox drain failed", Caller: "outbox.go:99"},
	}})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "Recent errors")
	require.Contains(t, html, "outbox drain failed")
	require.Contains(t, html, "outbox.go:99")
}

func TestPipelinesPage_ShowsEmptyStateWhenNoPipelines(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, PipelinesPage(PipelinesPageData{}).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "No pipelines yet")
	require.Contains(t, html, `id="create-pipeline-dialog"`)
	require.Contains(t, html, "/static/js/pipelines.js")
}

func TestPipelinesPage_RendersRunStatsActionsAndLastRun(t *testing.T) {
	lastRun := time.Date(2026, 12, 2, 3, 4, 5, 0, time.UTC)
	var buf bytes.Buffer
	page := PipelinesPage(PipelinesPageData{
		TotalPipelines: 1, Summary: RunSummary{Total: 4, Successful: 3, Failed: 1},
		Rows: []PipelineRow{{
			Name: "disk-full", Enabled: true, TriggerType: "docker.health", Steps: 2,
			Runs: 4, FailedRuns: 1, LastRunAt: &lastRun, LastRunStatus: pipeline.RunStatusFailed,
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "Total pipelines")
	require.Contains(t, html, "Successful runs")
	require.Contains(t, html, `href="/app/pipelines/disk-full"`)
	require.Contains(t, html, `href="/app/pipelines/disk-full/runs"`)
	require.Contains(t, html, "Pause")
	require.Contains(t, html, "Delete")
	require.Contains(t, html, "1 failed")
	require.Contains(t, html, `class="badge badge-error"`)
}

func TestPipelineEditorPage_RendersTriggerStepsAndCodeView(t *testing.T) {
	var buf bytes.Buffer
	page := PipelineEditorPage(PipelineEditorData{
		Name: "disk-full", Enabled: true, TriggerType: "docker.health",
		DefinitionJSON: `{"name":"disk-full"}`,
		Steps: []PipelineStepView{{
			Name: "notify-me", Action: pipeline.ActionNotify, NotifyTitle: "{{ .title }}",
			ConfigJSON: `{"title":"{{ .title }}"}`,
		}, {
			Name: "call-hook", Action: pipeline.ActionHTTPRequest, HTTPMethod: "POST",
			HTTPURL: "https://example.com/hook", ConfigJSON: `{"url":"https://example.com/hook"}`,
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `id="pipeline-editor"`)
	require.Contains(t, html, `id="pipeline-trigger-type"`)
	require.Contains(t, html, `value="docker.health"`)
	require.Contains(t, html, `id="pipeline-enabled"`)
	require.Contains(t, html, "notify-me")
	require.Contains(t, html, "call-hook")
	require.Contains(t, html, `id="pipeline-code"`)
	require.Contains(t, html, `class="pipeline-step-wrap"`)
	require.Contains(t, html, `class="step-connector"`)
	require.Contains(t, html, `class="step-connector step-connector-end"`)
	require.Contains(t, html, `class="step-connector-arrow"`)
	require.Contains(t, html, `id="pipeline-step-template"`)
	require.Contains(t, html, "Run history")
	require.Contains(t, html, "/static/js/pipelines.js")
}

func TestPipelineEditorPage_RendersVariablePickerWithPresetVariables(t *testing.T) {
	var buf bytes.Buffer
	page := PipelineEditorPage(PipelineEditorData{
		Name: "disk-full", Enabled: true,
		Steps: []PipelineStepView{{
			Name: "notify-me", Action: pipeline.ActionNotify, ConfigJSON: "{}",
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `id="pipeline-variable-dialog"`)
	require.Contains(t, html, `onclick="lynxOpenVariablePicker(this)"`)
	require.Contains(t, html, "{{ .title }}")
	require.Contains(t, html, "{{ .raw_event.ExternalID }}")
	require.Contains(t, html, "{{ .payload.field }}")
	require.Contains(t, html, `id="pipeline-variable-custom-path"`)
	require.Contains(t, html, `oninput="lynxFilterVariables(this)"`)
}

func TestPipelineRunsPage_RendersSummaryAndRunError(t *testing.T) {
	finished := time.Date(2026, 12, 2, 3, 4, 6, 0, time.UTC)
	var buf bytes.Buffer
	page := PipelineRunsPage(PipelineRunsPageData{
		Name: "disk-full", Summary: RunSummary{Total: 2, Successful: 1, Failed: 1},
		Rows: []PipelineRunRow{{
			ID: "re1:disk-full", RawEventID: "re1", Status: pipeline.RunStatusFailed,
			Error: "step notify-me: boom", CreatedAt: finished.Add(-time.Second), FinishedAt: &finished,
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "Run history")
	require.Contains(t, html, "Total runs")
	require.Contains(t, html, "step notify-me: boom")
	require.Contains(t, html, `class="badge badge-error"`)
	require.Contains(t, html, `href="/app/pipelines/disk-full"`)
	require.Contains(t, html, `id="pipeline-runs-tbody"`)
}

func TestPipelineRunsPage_ShowsLoadMoreWithCursorWhenFullPage(t *testing.T) {
	created := time.Date(2026, 12, 2, 3, 4, 5, 0, time.UTC)
	rows := []PipelineRunRow{{
		ID: "re1:disk-full", RawEventID: "re1", Status: pipeline.RunStatusOK, CreatedAt: created,
	}}
	next, hasMore := NextCursorFromRunRows("disk-full", rows, 1)
	require.True(t, hasMore)
	require.Contains(t, next, "/app/pipelines/disk-full/runs/rows?")
	require.Contains(t, next, "cursor_id=re1%3Adisk-full")

	var buf bytes.Buffer
	page := PipelineRunsPage(PipelineRunsPageData{
		Name: "disk-full", Rows: rows, NextCursor: next, HasMore: true,
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `id="pipeline-runs-load-more"`)
	require.Contains(t, html, `hx-target="#pipeline-runs-tbody"`)
}

func TestPipelineEditorPage_MarksAdvancedAndVisualFieldsForLastEditWins(t *testing.T) {
	var buf bytes.Buffer
	page := PipelineEditorPage(PipelineEditorData{
		Name: "disk-full", Enabled: true,
		Steps: []PipelineStepView{{
			Name: "notify-me", Action: pipeline.ActionNotify, ConfigJSON: "{}",
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `data-edited="false"`)
	require.Contains(t, html, `oninput="this.dataset.edited = 'true'"`)
	require.Contains(t, html, `oninput="lynxMarkStepVisualEdited(this)"`)
	require.Contains(t, html, "unless you edited this JSON last")
}

func TestPipelineRunsPage_ShowsEmptyStateWhenNoRuns(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, PipelineRunsPage(PipelineRunsPageData{Name: "disk-full"}).Render(context.Background(), &buf))
	require.Contains(t, buf.String(), "No runs yet")
}

func TestOAuthPage_ShowsDisabledStateWhenIntegrationOff(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, OAuthPage(OAuthPageData{}).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "GitHub integration is disabled")
	require.NotContains(t, html, ">Connect GitHub</a>")
}
