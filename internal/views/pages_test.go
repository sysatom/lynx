package views

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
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

func TestHealthPage_RendersCounters(t *testing.T) {
	var buf bytes.Buffer
	page := HealthPage(HealthPageData{OutboxDepth: 2, RawEvents: 10, Events: 9})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "Outbox depth")
	require.Contains(t, html, ">2<")
	require.Contains(t, html, ">10<")
	require.Contains(t, html, ">9<")
}

func TestPipelinesPage_ShowsEmptyStateWhenNoPipelines(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, PipelinesPage(PipelinesPageData{}).Render(context.Background(), &buf))
	require.Contains(t, buf.String(), "No pipelines yet")
}

func TestOAuthPage_ShowsDisabledStateWhenIntegrationOff(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, OAuthPage(OAuthPageData{}).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "GitHub integration is disabled")
	require.NotContains(t, html, ">Connect GitHub</a>")
}
