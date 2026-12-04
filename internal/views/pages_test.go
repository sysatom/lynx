package views

import (
	"bytes"
	"context"
	"strings"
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
	require.Contains(t, html, `href="/app/apps">Apps</a>`)
	require.Contains(t, html, `href="/app/audit">Audit</a>`)
	require.NotContains(t, html, `href="/app/auth">Tokens</a>`)
	require.NotContains(t, html, `href="/app/oauth">OAuth</a>`)
	require.NotContains(t, html, `class="nav-link" href="/app/about"`)
	require.NotContains(t, html, `class="nav-link is-active" aria-current="page" href="/app/about"`)
	// About stays reachable from the footer, not the primary nav.
	require.Contains(t, html, `<a href="/app/about">About</a>`)
	require.Contains(t, html, `<a href="/app/audit">Audit</a>`)
}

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

func TestLayout_RendersThemeToggleOnAnonymousAndAuthenticatedPages(t *testing.T) {
	var anon bytes.Buffer
	require.NoError(t, LoginPage("", false).Render(context.Background(), &anon))
	anonHTML := anon.String()
	require.Contains(t, anonHTML, `data-theme-toggle`)
	require.Contains(t, anonHTML, `aria-label="Toggle color theme"`)
	require.Contains(t, anonHTML, "theme-toggle-corner")
	require.Contains(t, anonHTML, "lynx-theme")
	require.Contains(t, anonHTML, "/static/js/app.js")
	require.Contains(t, anonHTML, "Light")
	require.Contains(t, anonHTML, "Dark")
	require.NotContains(t, anonHTML, "Log out")
	require.NotContains(t, anonHTML, `class="site-header`)

	var authed bytes.Buffer
	require.NoError(t, HealthPage(HealthPageData{CSRFToken: "csrf-token"}).Render(context.Background(), &authed))
	authedHTML := authed.String()
	require.Contains(t, authedHTML, `data-theme-toggle`)
	require.Contains(t, authedHTML, `aria-label="Toggle color theme"`)
	require.NotContains(t, authedHTML, "theme-toggle-corner")
	require.Contains(t, authedHTML, "Log out")
	require.Contains(t, authedHTML, "site-header-actions")
}

func TestLayout_UsesLocalFaviconAndTuftedLMark(t *testing.T) {
	var anon bytes.Buffer
	require.NoError(t, LoginPage("", false).Render(context.Background(), &anon))
	anonHTML := anon.String()
	require.Contains(t, anonHTML, `href="/static/img/favicon.svg"`)
	require.Contains(t, anonHTML, `M2.4 2.2 9.8 7.2v9.6h8.8v3.8H5.8V7.2Z`)
	require.NotContains(t, anonHTML, "data:image/svg+xml")
	require.NotContains(t, anonHTML, "M2.5 12h4l2.5-6.5")

	var authed bytes.Buffer
	require.NoError(t, EventsPage(EventsPageData{CSRFToken: "csrf-token"}).Render(context.Background(), &authed))
	authedHTML := authed.String()
	require.Contains(t, authedHTML, `href="/static/img/favicon.svg"`)
	require.Contains(t, authedHTML, `M2.4 2.2 9.8 7.2v9.6h8.8v3.8H5.8V7.2Z`)
	require.NotContains(t, authedHTML, "data:image/svg+xml")
	require.NotContains(t, authedHTML, "M2.5 12h4l2.5-6.5")
}

func TestEventsPage_ShowsEmptyStateWhenNoEvents(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, EventsPage(EventsPageData{}).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "No events yet")
	require.Contains(t, html, "Create an ingest token on the Tokens page")
	require.Contains(t, html, "/api/v1/ingest/events")
	require.Contains(t, html, "lynx.yaml")
	require.NotContains(t, html, `id="events-tbody"`)
}

func TestEventsPage_RendersSeverityBadgeAndTimestamp(t *testing.T) {
	occurred := time.Date(2026, 12, 2, 3, 4, 5, 0, time.UTC)
	var buf bytes.Buffer
	page := EventsPage(EventsPageData{Rows: []EventRow{{
		ID: "e1", Source: "docker", Icon: "i", Title: "Disk full", Type: "docker.health",
		Severity: "critical", Status: "unread", OccurredAt: occurred,
	}}})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `class="badge badge-critical"`)
	require.Contains(t, html, `datetime="2026-12-02T03:04:05Z"`)
	require.Contains(t, html, `data-local="mdhm"`)
	require.Contains(t, html, "12-02 03:04")
	require.Contains(t, html, `title="2026-12-02 03:04 UTC"`)
	require.Contains(t, html, `class="event-unread-dot"`)
	require.Contains(t, html, `aria-label="New"`)
	require.NotContains(t, html, "badge badge-new")
	require.Contains(t, html, "Latest incoming events across all connected sources.")
	require.NotContains(t, html, "projected from ingested RawEvents")
	require.Contains(t, html, `class="page-header-row events-page-header"`)
	require.Contains(t, html, `id="events-group"`)
	require.Contains(t, html, `data-local-offset`)
	require.Contains(t, html, `class="event-type"`)
	require.Contains(t, html, `class="event-when"`)
	require.Contains(t, html, `class="source-with-icon"`)
	require.Contains(t, html, `class="source-icon"`)
	require.Contains(t, html, `aria-hidden="true"`)
	require.Contains(t, html, `--source-icon:url(/static/img/sources/docker.svg)`)
	require.Contains(t, html, `class="source-name">docker</span>`)
	require.Contains(t, html, ">Source</th>")
	require.NotContains(t, html, `class="event-icon"`)
	require.NotContains(t, html, `>D</span>`)
	require.NotContains(t, html, `class="source-link"`)
}

func TestEventsPage_LinksSourceWhenUpstreamURLPresent(t *testing.T) {
	var buf bytes.Buffer
	page := EventsPage(EventsPageData{Rows: []EventRow{{
		ID: "e1", Source: "miniflux", Icon: "miniflux", Title: "Example", Type: "miniflux.entry.created",
		Severity: "info", Status: "read", UpstreamURL: "https://example.com/1",
	}}})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `class="source-name source-link"`)
	require.Contains(t, html, `href="https://example.com/1"`)
	require.Contains(t, html, `target="_blank"`)
	require.Contains(t, html, `rel="noopener noreferrer"`)
	require.Contains(t, html, `>miniflux</a>`)
	require.Contains(t, html, `--source-icon:url(/static/img/sources/miniflux.svg)`)
}

func TestSourceDisplayNameAndMaskStyle(t *testing.T) {
	require.Equal(t, "docker", SourceDisplayName("docker"))
	require.Equal(t, "custom-exporter", SourceDisplayName("custom-exporter"))
	require.Equal(t, "event", SourceDisplayName(""))
	require.Equal(t, "--source-icon:url(/static/img/sources/docker.svg)", SourceIconMaskStyle("docker"))
	require.Equal(t, "--source-icon:url(/static/img/sources/miniflux.svg)", SourceIconMaskStyle("miniflux"))
	require.Equal(t, "--source-icon:url(/static/img/sources/event.svg)", SourceIconMaskStyle("custom-exporter"))
	require.Equal(t, "--source-icon:url(/static/img/sources/event.svg)", SourceIconMaskStyle(""))
	require.Equal(t, "--source-brand:#6172FF", SourceIconTileStyle("docker"))
	require.Equal(t, "--source-brand:#D70008", SourceIconTileStyle("transmission"))
	require.Empty(t, SourceIconTileStyle("custom-exporter"))
	require.Equal(t, "app-card-icon-tile", AppIconTileClass("transmission"))
	require.Equal(t, "app-card-icon-tile is-dark-brand", AppIconTileClass("github"))
	require.True(t, IconBrandIsDark("github"))
	require.False(t, IconBrandIsDark("transmission"))
}

func TestEventsPage_RendersSearchFiltersAndPagination(t *testing.T) {
	occurred := time.Date(2026, 12, 2, 3, 4, 5, 0, time.UTC)
	filter := EventFilter{Search: "disk", Type: "docker.health", Severity: "critical", Status: "unread"}
	data := EventsPageData{
		Rows: []EventRow{{
			ID: "e51", Source: "docker", Icon: "i", Title: "Disk full", Type: "docker.health",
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
	require.Contains(t, html, `name="source"`)
	require.Contains(t, html, `name="group"`)
	require.Contains(t, html, `<option value="docker.health" selected>`)
	require.Contains(t, html, `<option value="critical" selected>`)
	require.Contains(t, html, `<option value="unread" selected>`)
	require.Contains(t, html, `id="events-panel"`)
	require.Contains(t, html, `id="events-results"`)
	require.Contains(t, html, `class="page-header-row events-page-header"`)
	require.Contains(t, html, `id="events-group"`)
	require.Contains(t, html, `class="filter-chip"`)
	require.Contains(t, html, `aria-label="Remove Type filter"`)
	require.Contains(t, html, `hx-target="#events-panel"`)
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

func TestEventDetailPage_ShowsSourceWithIcon(t *testing.T) {
	t.Run("known source", func(t *testing.T) {
		var buf bytes.Buffer
		page := EventDetailPage(EventDetailData{ID: "e1", Title: "Disk full", Source: "docker", Icon: "docker"})
		require.NoError(t, page.Render(context.Background(), &buf))
		html := buf.String()
		require.Contains(t, html, "<dt>Source</dt>")
		require.Contains(t, html, `class="source-with-icon"`)
		require.Contains(t, html, `class="source-icon"`)
		require.Contains(t, html, `aria-hidden="true"`)
		require.Contains(t, html, `--source-icon:url(/static/img/sources/docker.svg)`)
		require.Contains(t, html, `class="source-name">docker</span>`)
		require.NotContains(t, html, "<dt>Icon</dt>")
		require.NotContains(t, html, `>D</span>`)
		require.NotContains(t, html, `class="source-link"`)
	})
	t.Run("upstream url makes source a safe external link", func(t *testing.T) {
		var buf bytes.Buffer
		page := EventDetailPage(EventDetailData{
			ID: "e1", Title: "Example", Source: "miniflux", Icon: "miniflux",
			UpstreamURL: "https://example.com/1",
		})
		require.NoError(t, page.Render(context.Background(), &buf))
		html := buf.String()
		require.Contains(t, html, `class="source-name source-link"`)
		require.Contains(t, html, `href="https://example.com/1"`)
		require.Contains(t, html, `target="_blank"`)
		require.Contains(t, html, `rel="noopener noreferrer"`)
		require.Contains(t, html, `>miniflux</a>`)
	})
	t.Run("unknown source keeps its name", func(t *testing.T) {
		var buf bytes.Buffer
		page := EventDetailPage(EventDetailData{ID: "e1", Title: "Custom", Source: "custom-exporter"})
		require.NoError(t, page.Render(context.Background(), &buf))
		html := buf.String()
		require.Contains(t, html, `--source-icon:url(/static/img/sources/event.svg)`)
		require.Contains(t, html, `class="source-name">custom-exporter</span>`)
	})
	t.Run("empty source falls back to event", func(t *testing.T) {
		var buf bytes.Buffer
		page := EventDetailPage(EventDetailData{ID: "e1", Title: "Disk full"})
		require.NoError(t, page.Render(context.Background(), &buf))
		html := buf.String()
		require.Contains(t, html, `--source-icon:url(/static/img/sources/event.svg)`)
		require.Contains(t, html, `class="source-name">event</span>`)
	})
}

func TestEventDetailPage_ShowsPayloadUnavailableWithoutRawEvent(t *testing.T) {
	var buf bytes.Buffer
	page := EventDetailPage(EventDetailData{ID: "e1", Title: "Disk full"})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "Payload unavailable")
	require.NotContains(t, html, `class="payload-pre"`)
}

func TestStatsPageData_AggregatesRowsForCharts(t *testing.T) {
	bucket1 := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	bucket2 := time.Date(2026, 11, 25, 16, 0, 0, 0, time.UTC)
	data := StatsPageData{Rows: []StatRow{
		{Bucket: bucket2, Type: "miniflux.entry.created", Source: "miniflux", Severity: "info", Count: 3},
		{Bucket: bucket1, Type: "miniflux.entry.created", Source: "miniflux", Severity: "info", Count: 2},
		{Bucket: bucket1, Type: "docker.health", Source: "docker", Severity: "warning", Count: 1},
	}}

	require.Equal(t, int64(6), data.Total())
	require.Equal(t, 2, data.DistinctTypes())
	require.Equal(t, 2, data.DistinctSources())
	// Empty hours between the first and last bucket are zero-filled so
	// the chart axis stays honest about time.
	require.Equal(t, []StatPoint{
		{Bucket: bucket1, Count: 3},
		{Bucket: bucket1.Add(time.Hour), Count: 0},
		{Bucket: bucket1.Add(2 * time.Hour), Count: 0},
		{Bucket: bucket1.Add(3 * time.Hour), Count: 0},
		{Bucket: bucket1.Add(4 * time.Hour), Count: 0},
		{Bucket: bucket1.Add(5 * time.Hour), Count: 0},
		{Bucket: bucket2, Count: 3},
	}, data.Timeline())
	// Ties keep the earliest bucket.
	require.Equal(t, StatPoint{Bucket: bucket1, Count: 3}, data.Peak())
	require.Equal(t, int64(3), data.TimelineMax())
	require.Equal(t, []StatSlice{
		{Label: "miniflux.entry.created", Count: 5, Percent: 83},
		{Label: "docker.health", Count: 1, Percent: 17},
	}, data.ByType())
	require.Equal(t, []StatSlice{
		{Label: "miniflux", Count: 5, Percent: 83},
		{Label: "docker", Count: 1, Percent: 17},
	}, data.BySource())
	require.Equal(t, []StatSlice{
		{Label: "info", Count: 5, Percent: 83},
		{Label: "warning", Count: 1, Percent: 17},
	}, data.BySeverity())
	require.Equal(t, 100, StatHeight(3, 3))
	require.Equal(t, 4, StatHeight(1, 100))
	require.Equal(t, 0, StatHeight(0, 3))
	require.Equal(t, "Hourly buckets", data.TimelineGranularityLabel())
	require.Equal(t, []int64{3, 1, 0}, data.TimelineYTicks())
	require.Equal(t, []int64{0}, TimelineYTicks(0))
	require.Equal(t, []int64{1, 0}, TimelineYTicks(1))
	require.Equal(t, []int64{8, 4, 0}, TimelineYTicks(8))
	require.Equal(t, []int{0, 1, 2, 3, 4, 5}, TimelineXTickIndices(6))
	require.Equal(t, []int{0, 3, 7, 10, 14, 17}, TimelineXTickIndices(18))
	require.Equal(t, "2026-11-25 10:00", FormatDateTimeMinutes(bucket1))
	require.Equal(t, "11-25", FormatMonthDay(bucket1))
	require.Equal(t, "11-25 10:00", FormatMonthDayTime(bucket1))
}

func TestStatsPageData_PaginatesDetailsRows(t *testing.T) {
	bucket := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	rows := make([]StatRow, 0, 45)
	for i := range 45 {
		rows = append(rows, StatRow{
			Bucket: bucket.Add(time.Duration(i) * time.Hour),
			Type:   "miniflux.entry.created", Source: "miniflux", Severity: "info", Count: int64(i + 1),
		})
	}

	page1 := StatsPageData{Rows: rows}
	require.Equal(t, int64(45), page1.DetailsRows()[0].Count)
	require.Equal(t, rows[44].Bucket, page1.DetailsRows()[0].Bucket)
	require.Equal(t, rows[0].Bucket, page1.Timeline()[0].Bucket)

	page2 := StatsPageData{Rows: rows, DetailsPage: 2}
	require.Equal(t, 3, page2.DetailsTotalPages())
	require.Len(t, page2.DetailsRows(), 20)
	require.Equal(t, int64(25), page2.DetailsRows()[0].Count)
	require.Equal(t, "Showing 21-40 of 45 rows · Page 2 of 3", page2.DetailsShowingRange())
	require.Equal(t, "/app/stats#stats-details", page2.DetailsPrevURL())
	require.Equal(t, "/app/stats?page=3#stats-details", page2.DetailsNextURL())

	// Out-of-range pages clamp instead of rendering an empty table.
	last := StatsPageData{Rows: rows, DetailsPage: 99}
	require.Len(t, last.DetailsRows(), 5)
	require.Equal(t, int64(5), last.DetailsRows()[0].Count)
	require.Equal(t, int64(1), last.DetailsRows()[4].Count)
	require.Equal(t, "Showing 41-45 of 45 rows · Page 3 of 3", last.DetailsShowingRange())
	require.Empty(t, last.DetailsNextURL())
	require.Equal(t, "Showing 1-20 of 45 rows · Page 1 of 3", StatsPageData{Rows: rows}.DetailsShowingRange())

	require.Equal(t, "/app/stats#stats-details", StatsDetailsURL(1))
	require.Equal(t, "/app/stats?page=2#stats-details", StatsDetailsURL(2))
}

func TestStatsPageData_DetailsPageLinksCollapseDistantPages(t *testing.T) {
	rows := make([]StatRow, 200)
	links := StatsPageData{Rows: rows, DetailsPage: 5}.DetailsPageLinks()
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
			require.Equal(t, "/app/stats?page=5#stats-details", l.URL)
		}
	}
	require.Equal(t, []int{1, 4, 5, 6, 10}, numbers)
	require.Equal(t, 2, ellipses)
	require.Nil(t, StatsPageData{Rows: rows[:10]}.DetailsPageLinks())
}

func TestStatsPage_RendersDetailsPagination(t *testing.T) {
	bucket := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	rows := make([]StatRow, 0, 25)
	for i := range 25 {
		rows = append(rows, StatRow{
			Bucket: bucket.Add(time.Duration(i) * time.Hour),
			Type:   "miniflux.entry.created", Source: "miniflux", Severity: "info", Count: 1,
		})
	}
	var buf bytes.Buffer
	page := StatsPage(StatsPageData{Rows: rows, DetailsPage: 2})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `id="stats-details"`)
	require.Contains(t, html, "Showing 21-25 of 25 rows · Page 2 of 2")
	require.Contains(t, html, `aria-label="Stats details pages"`)
	require.Contains(t, html, `href="/app/stats#stats-details"`)
	require.Contains(t, html, `<span class="pagination-link is-current" aria-current="page">2</span>`)
	// Charts still aggregate all rows, not just the visible page.
	require.Contains(t, html, "25 events across 25 buckets")
}

func TestStatsPage_RendersChartsAndDetailsTable(t *testing.T) {
	bucket := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	var buf bytes.Buffer
	page := StatsPage(StatsPageData{Rows: []StatRow{
		{Bucket: bucket, Type: "miniflux.entry.created", Source: "miniflux", Severity: "info", Count: 2},
		{Bucket: bucket.Add(time.Hour), Type: "miniflux.entry.created", Source: "miniflux", Severity: "info", Count: 1},
	}})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "Total events")
	require.Contains(t, html, "Peak bucket")
	require.Contains(t, html, "Events over time")
	require.Contains(t, html, "Hourly buckets")
	require.NotContains(t, html, "Events per bucket, oldest to newest.")
	require.Contains(t, html, `class="chart-bars"`)
	require.Contains(t, html, `class="chart-y"`)
	require.Contains(t, html, `class="chart-x"`)
	require.Contains(t, html, `class="chart-tooltip"`)
	require.Contains(t, html, `data-local="md"`)
	require.Contains(t, html, `role="img"`)
	require.Contains(t, html, "3 events across 2 buckets")
	require.Contains(t, html, `class="chart-bar" style="height:100%;"`)
	require.Contains(t, html, `class="chart-bar" style="height:50%;"`)
	require.NotContains(t, html, "Peak 2")
	require.Contains(t, html, "By type")
	require.Contains(t, html, "By source")
	require.Contains(t, html, "By severity")
	require.Contains(t, html, `style="width:100%;"`)
	require.Contains(t, html, "Details")
	require.Contains(t, html, "miniflux.entry.created")
	require.Contains(t, html, `href="/app/events?type=miniflux.entry.created"`)
	require.Contains(t, html, `href="/app/events?source=miniflux"`)
	require.Contains(t, html, `class="hbar-filter-link"`)
	require.Contains(t, html, `data-local-offset`)
	require.Contains(t, html, `class="bucket-time"`)
	require.Contains(t, html, `data-local="minutes"`)
	require.Contains(t, html, `class="stat-grid stats-kpis"`)
	details := html[strings.Index(html, `id="stats-details"`):]
	newer := strings.Index(details, "2026-11-25 11:00")
	older := strings.Index(details, "2026-11-25 10:00")
	require.Positive(t, older)
	require.Positive(t, newer)
	require.Less(t, newer, older, "details table should list the newer bucket first")
	require.Contains(t, html, `class="source-with-icon"`)
	require.Contains(t, html, `--source-icon:url(/static/img/sources/miniflux.svg)`)
	require.Contains(t, html, `class="source-name">miniflux</span>`)
	require.NotContains(t, html, `>M</span>`)
	require.NotContains(t, html, `class="source-link"`)
}

func TestStatsPage_ShowsEmptyStateWithoutCharts(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, StatsPage(StatsPageData{}).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "No stats yet")
	require.Contains(t, html, "Stats are built from Events")
	require.Contains(t, html, "token from the Tokens page")
	require.NotContains(t, html, `class="chart-bars"`)
	require.NotContains(t, html, "Total events")
}

func TestHealthPage_RendersCounters(t *testing.T) {
	var buf bytes.Buffer
	page := HealthPage(HealthPageData{
		OutboxDepth: 2, DLQDepth: 0, RawEvents: 10, Events: 9,
		GeneratedAt: time.Date(2026, 12, 4, 6, 30, 0, 0, time.UTC),
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "Outbox depth")
	require.Contains(t, html, ">2<")
	require.Contains(t, html, "Queued")
	require.Contains(t, html, "Pipeline DLQ")
	require.Contains(t, html, "Inspect ↗")
	require.Contains(t, html, `href="/app/pipeline-dlq"`)
	require.Contains(t, html, "Raw Events")
	require.NotContains(t, html, "RawEvents")
	require.Contains(t, html, ">10<")
	require.Contains(t, html, ">9<")
	require.Contains(t, html, "Stored")
	require.Contains(t, html, "Projected")
	require.Contains(t, html, "No recent errors")
	require.NotContains(t, html, "No action needed")
	require.Contains(t, html, `class="app-status is-connected">OK</span>`)
	require.Contains(t, html, "Updated")
	require.Contains(t, html, `href="/app/health">Refresh</a>`)
	require.Contains(t, html, `href="/healthz"`)
	require.Contains(t, html, "/healthz JSON")
	require.Contains(t, html, `href="/readyz"`)
	require.Contains(t, html, "/readyz JSON")
	require.NotContains(t, html, "Redis Stream")
	require.NotContains(t, html, "metrics.token")
	require.Contains(t, html, "Do not port-forward Lynx to the public Internet without a TLS reverse proxy.")
	require.NotContains(t, html, "Exporter status is inferred")
	require.Contains(t, html, `onclick="lynxDismissHealthHint()"`)
	require.Contains(t, html, "/static/js/health.js")
}

func TestHealthPage_ShowsDependencyStatusAndReadyz(t *testing.T) {
	var buf bytes.Buffer
	ok, down := true, false
	page := HealthPage(HealthPageData{
		PostgresUp: &ok, RedisStreamUp: &down,
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `href="/readyz"`)
	require.Contains(t, html, "/readyz JSON")
	require.Contains(t, html, "Postgres")
	require.Contains(t, html, "Redis Stream")
	require.Contains(t, html, `class="app-status is-error">Down</span>`)
	require.Contains(t, html, `class="app-status is-starting">Attention</span>`)
	require.Contains(t, html, "/metrics")
	require.Contains(t, html, "metrics.token")
	require.NotContains(t, html, `href="/metrics"`)
}

func TestHealthPage_ShowsAttentionWhenDLQHeld(t *testing.T) {
	var buf bytes.Buffer
	page := HealthPage(HealthPageData{DLQDepth: 3, RecentErrors: []HealthErrorRow{
		{Time: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC), Message: "outbox drain failed", Caller: "outbox.go:99"},
	}})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `class="app-status is-starting">Attention</span>`)
	require.Contains(t, html, "Held")
	require.NotContains(t, html, "No recent errors")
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
	require.Contains(t, html, `href="/app/pipeline-dlq"`)
	require.Contains(t, html, "Dead letters")
	require.Contains(t, html, "Run step sequences automatically when matching events arrive.")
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
	require.Contains(t, html, `class="row-menu"`)
	require.Contains(t, html, `aria-label="More actions for disk-full"`)
	require.Contains(t, html, `class="last-run"`)
	require.Contains(t, html, `data-local="relative"`)
	require.Contains(t, html, `class="badge badge-error"`)
	require.Contains(t, html, "1 failed")
	require.Contains(t, html, `class="stat-grid pipelines-stats"`)
	require.Contains(t, html, "Run step sequences automatically when matching events arrive.")
	require.NotContains(t, html, `class="btn btn-ghost" href="/app/pipeline-dlq"`)
	require.Contains(t, html, `class="btn" href="/app/pipeline-dlq"`)
}

func TestPipelinesPage_ShowsMutedNeverWhenNoLastRun(t *testing.T) {
	var buf bytes.Buffer
	page := PipelinesPage(PipelinesPageData{
		TotalPipelines: 1,
		Rows:           []PipelineRow{{Name: "new-pipe", Enabled: false}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `class="last-run-never"`)
	require.Contains(t, html, "Never")
	require.Contains(t, html, "Resume")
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
	require.Contains(t, html, `id="pipeline-trigger-severity"`)
	require.Contains(t, html, `value="docker.health"`)
	require.Contains(t, html, `id="pipeline-enabled"`)
	require.Contains(t, html, `href="/app/pipelines" onclick="return lynxGoBack(event)"`)
	require.Contains(t, html, "Back to pipelines")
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
	require.Contains(t, html, "{{ .vars.name }}")
	require.Contains(t, html, "{{ .icon }}")
	require.Contains(t, html, `option value="set"`)
	require.Contains(t, html, `option value="condition"`)
	require.Contains(t, html, `option value="stop"`)
	require.Contains(t, html, "step-set-fields")
	require.Contains(t, html, "step-condition-fields")
	require.Contains(t, html, "step-stop-fields")
	require.Contains(t, html, `id="pipeline-variable-custom-path"`)
	require.Contains(t, html, `oninput="lynxFilterVariables(this)"`)
}

func TestPipelineRunsPage_RendersSummaryAndRunError(t *testing.T) {
	finished := time.Date(2026, 12, 2, 3, 4, 6, 0, time.UTC)
	var buf bytes.Buffer
	page := PipelineRunsPage(PipelineRunsPageData{
		Name: "disk-full", Summary: RunSummary{Total: 2, Successful: 1, Failed: 1},
		Rows: []PipelineRunRow{{
			ID: "re1:disk-full", Pipeline: "disk-full", RawEventID: "re1", EventID: "ev-1",
			Status: pipeline.RunStatusFailed,
			Error:  "step notify-me: boom", CreatedAt: finished.Add(-time.Second), FinishedAt: &finished,
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `href="/app/pipelines" onclick="return lynxGoBack(event)"`)
	require.Contains(t, html, "Run history")
	require.Contains(t, html, "Total runs")
	require.Contains(t, html, "step notify-me: boom")
	require.Contains(t, html, `class="badge badge-error"`)
	require.Contains(t, html, `href="/app/pipelines/disk-full"`)
	require.Contains(t, html, `id="pipeline-runs-tbody"`)
	require.Contains(t, html, `href="/app/events/ev-1"`)
	require.Contains(t, html, "Retry with current definition")
	require.Contains(t, html, `name="status"`)
	require.Contains(t, html, `id="pipeline-runs-status"`)
}

func TestPipelineRunsPage_ShowsLoadMoreWithCursorWhenFullPage(t *testing.T) {
	created := time.Date(2026, 12, 2, 3, 4, 5, 0, time.UTC)
	rows := []PipelineRunRow{{
		ID: "re1:disk-full", RawEventID: "re1", Status: pipeline.RunStatusOK, CreatedAt: created,
	}}
	next, hasMore := NextCursorFromRunRows("disk-full", rows, 1, "")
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
	html := buf.String()
	require.Contains(t, html, "No runs yet")
	require.Contains(t, html, "Enable this pipeline")
	require.Contains(t, html, "whose type matches the trigger")
}

func TestAppsPage_ShowsGitHubSetupWhenIntegrationOff(t *testing.T) {
	var buf bytes.Buffer
	page := AppsPage(AppsPageData{
		CSRFToken: "csrf-token",
		Available: []AppCard{{
			Key: "github", Name: "GitHub", Description: "Repository events through webhooks.", Category: "developer",
			Source: "github", Kind: "github", StatusLabel: "Disabled", StatusClass: "app-status is-muted",
			Detail: "Not configured in lynx.yaml.", Setup: "  github:\n    enabled: true",
			GitHub: GitHubConnectionData{},
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `<title>Apps · Lynx</title>`)
	require.Contains(t, html, `class="nav-link is-active" aria-current="page" href="/app/apps">Apps</a>`)
	require.Contains(t, html, "Disabled")
	require.Contains(t, html, `data-app-name="GitHub"`)
	require.Contains(t, html, ">Setup</button>")
	require.NotContains(t, html, ">Connect</a>")
	require.NotContains(t, html, ">Unlink</button>")
	require.NotContains(t, html, "access_token")
	require.NotContains(t, html, "Bearer ")
}

func TestAppsPage_ShowsGitHubConnectWhenEnabledAndUnlinked(t *testing.T) {
	var buf bytes.Buffer
	page := AppsPage(AppsPageData{
		CSRFToken: "csrf-token",
		Available: []AppCard{{
			Key: "github", Name: "GitHub", Description: "Repository events through webhooks.", Category: "developer",
			Source: "github", Kind: "github", StatusLabel: "Not connected", StatusClass: "app-status is-starting",
			GitHub: GitHubConnectionData{Enabled: true},
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `href="/api/v1/oauth/github/start">Connect</a>`)
	require.Contains(t, html, "Not connected")
	require.NotContains(t, html, ">Reconnect</a>")
	require.NotContains(t, html, ">Unlink</button>")
	require.NotContains(t, html, "access_token")
}

func TestAppsPage_ShowsLinkedGitHubWithoutToken(t *testing.T) {
	var buf bytes.Buffer
	page := AppsPage(AppsPageData{
		CSRFToken: "csrf-token", ConnectedCount: 1,
		Connected: []AppCard{{
			Key: "github", Name: "GitHub", Description: "Repository events through webhooks.", Category: "developer",
			Source: "github", Kind: "github", Connected: true, StatusLabel: "Connected", StatusClass: "app-status is-connected",
			EventsURL: "/app/events?source=github",
			GitHub: GitHubConnectionData{
				Enabled: true, Linked: true, Login: "octocat", Name: "The Octocat",
				ProfileURL: "https://github.com/octocat",
			},
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "Connected")
	require.Contains(t, html, "@octocat")
	require.Contains(t, html, "The Octocat")
	require.Contains(t, html, `href="https://github.com/octocat"`)
	require.Contains(t, html, ">Reconnect</a>")
	require.Contains(t, html, `onclick="lynxUnlinkGitHub(this)"`)
	require.Contains(t, html, ">Unlink</button>")
	require.Contains(t, html, `data-github-login="octocat"`)
	require.NotContains(t, html, "access_token")
	require.NotContains(t, html, "refresh_token")
	require.NotContains(t, html, "Bearer ")
	require.NotContains(t, html, "gho_")
}

func TestAppsPage_RendersCatalogCardsAndTokenBanner(t *testing.T) {
	lastSuccess := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	var buf bytes.Buffer
	page := AppsPage(AppsPageData{
		CSRFToken: "csrf-token", ConnectedCount: 2, TokenCount: 3,
		Categories: []AppCategory{{Key: "reading", Label: "Reading & Notes"}, {Key: "api", Label: "API & Exporters"}},
		Connected: []AppCard{
			{
				Key: "miniflux", Name: "Miniflux", Description: "New feed entries from Miniflux.", Category: "reading",
				Source: "miniflux", Kind: "connector", Connected: true, StatusLabel: "Connected", StatusClass: "app-status is-connected",
				DetailLabel: "Last success", DetailAt: lastSuccess, EventsURL: "/app/events?source=miniflux",
				Setup: "  miniflux:\n    enabled: true",
			},
			{
				Key: "docker", Name: "Docker exporter", Description: "Container events from the Docker exporter CLI.", Category: "api",
				Source: "docker", Kind: "exporter", Connected: true, StatusLabel: "Connected", StatusClass: "app-status is-connected",
				DetailLabel: "Last alive", DetailAt: lastSuccess, EventsURL: "/app/events?source=docker",
			},
		},
		Available: []AppCard{{
			Key: "gitea", Name: "Gitea", Description: "Issue and pull request events from Gitea repositories.", Category: "developer",
			Source: "gitea", Kind: "connector", StatusLabel: "Not configured", StatusClass: "app-status is-muted",
			Setup: "  gitea:\n    enabled: true",
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "2 connected")
	require.Contains(t, html, "API tokens")
	require.Contains(t, html, "3 issued")
	require.Contains(t, html, `href="/app/auth">Manage tokens</a>`)
	require.Contains(t, html, `id="apps-search-input"`)
	require.Contains(t, html, `class="page-header-row apps-page-header"`)
	require.Contains(t, html, `class="apps-header-aside"`)
	require.Contains(t, html, `data-apps-category="reading"`)
	require.Contains(t, html, `--source-icon:url(/static/img/sources/miniflux.svg)`)
	require.Contains(t, html, `--source-brand:#33995E`)
	require.Contains(t, html, `href="/app/events?source=miniflux">Events</a>`)
	require.Contains(t, html, `href="/app/events?source=docker">Events</a>`)
	require.Contains(t, html, ">Configure</button>")
	require.Contains(t, html, `data-setup-connected="true"`)
	require.Contains(t, html, `class="app-card-time"`)
	require.Contains(t, html, `data-category="developer"`)
	require.Contains(t, html, `data-app-name="Gitea"`)
	require.Contains(t, html, ">Setup</button>")
	require.Contains(t, html, `id="app-setup-dialog"`)
	require.Contains(t, html, "/static/js/apps.js")
	require.NotContains(t, html, `data-app-name="Docker exporter"`)
}

func TestSafeGitHubProfileURL(t *testing.T) {
	require.Equal(t, "https://github.com/octocat", SafeGitHubProfileURL("https://github.com/octocat"))
	require.Empty(t, SafeGitHubProfileURL("javascript:alert(1)"))
	require.Empty(t, SafeGitHubProfileURL("https://evil.example/github.com/octocat"))
}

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

func TestDeliveryRulesStatus(t *testing.T) {
	require.Equal(t, "Quiet hours off · Storm off", DeliveryRulesStatus(NotifySettingsView{}))
	require.Equal(t, "Quiet hours off · Storm on", DeliveryRulesStatus(NotifySettingsView{StormEnabled: true}))
	require.Equal(t, "Quiet hours on · Storm on · 3 held", DeliveryRulesStatus(NotifySettingsView{
		QuietEnabled: true, StormEnabled: true, HeldCount: 3,
	}))
}

func TestNotificationsPage_ShowsChannelManagement(t *testing.T) {
	var empty bytes.Buffer
	require.NoError(t, NotificationsPage(NotificationsPageData{CSRFToken: "csrf-token"}).Render(context.Background(), &empty))
	emptyHTML := empty.String()
	require.Contains(t, emptyHTML, "No channels yet")
	require.Contains(t, emptyHTML, "No notifications yet")
	require.Contains(t, emptyHTML, "Add a notify step to a pipeline")
	require.Contains(t, emptyHTML, `onclick="lynxOpenCreateChannel()"`)
	require.Contains(t, emptyHTML, `id="delivery-rules-heading"`)
	require.Contains(t, emptyHTML, `id="notify-settings-form"`)
	require.Contains(t, emptyHTML, `id="notify-quiet-enabled"`)
	require.Contains(t, emptyHTML, `id="notify-storm-enabled"`)
	require.Contains(t, emptyHTML, `class="card settings-disclosure"`)
	require.NotContains(t, emptyHTML, `<details class="card settings-disclosure" open`)
	require.Contains(t, emptyHTML, "settings-disclosure-chevron")
	require.Contains(t, emptyHTML, "Quiet hours: Off")
	require.Contains(t, emptyHTML, "Storm suppression: Off")
	require.Contains(t, emptyHTML, `class="empty-state notices-empty"`)
	require.NotContains(t, emptyHTML, "Notices from those runs will show up here.")
	require.Less(t, strings.Index(emptyHTML, `id="channels-heading"`), strings.Index(emptyHTML, `id="notices-heading"`))
	require.Less(t, strings.Index(emptyHTML, `id="notices-heading"`), strings.Index(emptyHTML, `id="delivery-rules-heading"`))
	require.Contains(t, emptyHTML, `id="channel-dialog"`)
	require.Contains(t, emptyHTML, `id="channel-test"`)
	require.Contains(t, emptyHTML, `id="channel-form-ok"`)
	require.Contains(t, emptyHTML, `onclick="lynxTestChannel()"`)
	require.Contains(t, emptyHTML, `value="inapp"`)
	require.Contains(t, emptyHTML, `value="webhook"`)
	require.Contains(t, emptyHTML, `value="ntfy"`)
	require.Contains(t, emptyHTML, `value="email"`)
	require.Contains(t, emptyHTML, "/static/js/notifications.js")

	var buf bytes.Buffer
	require.NoError(t, NotificationsPage(NotificationsPageData{
		CSRFToken: "csrf-token",
		Channels: []NotifyChannelRow{{
			ID: "ch-1", Name: "alerts", Kind: "ntfy",
			Summary: "ops @ https://ntfy.sh", ConfigJSON: `{"url":"https://ntfy.sh","topic":"ops"}`,
			Enabled: true,
		}},
	}).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "alerts")
	require.Contains(t, html, "ops @ https://ntfy.sh")
	require.Contains(t, html, `data-channel-id="ch-1"`)
	require.Contains(t, html, `onclick="lynxEditChannel(this)"`)
	require.Contains(t, html, `onclick="lynxTestSavedChannel(this)"`)
	require.Contains(t, html, `onclick="lynxDeleteChannel(this)"`)
	require.Contains(t, html, `class="row-menu"`)
	require.Contains(t, html, `aria-label="More actions for alerts"`)
	require.Contains(t, html, `class="badge badge-muted kind-badge"`)
	require.Contains(t, html, `id="channel-list-status"`)
	require.NotContains(t, html, "No channels yet")
}

func TestNotificationsPage_ShowsNewBadgeAndMarkRead(t *testing.T) {
	created := time.Date(2026, 12, 2, 18, 0, 0, 0, time.UTC)
	var buf bytes.Buffer
	require.NoError(t, NotificationsPage(NotificationsPageData{
		CSRFToken:   "csrf-token",
		UnreadCount: 1,
		Rows: []NotificationRow{{
			ID: "n-1", Title: "Disk full", Body: "sda1 95%", Read: false, CreatedAt: created,
		}, {
			ID: "n-2", Title: "Recovered", Body: "ok", Read: true, CreatedAt: created,
		}},
	}).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `data-notification-id="n-1"`)
	require.Contains(t, html, "badge badge-new")
	require.Contains(t, html, `onclick="lynxMarkNotificationRead(this)"`)
	require.Contains(t, html, `id="mark-all-read"`)
	require.Contains(t, html, "Disk full")
	require.Contains(t, html, "Recovered")
	require.Contains(t, html, "notice-item is-unread")
}

func TestNotificationsPage_HidesReadControlsWhenAllRead(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, NotificationsPage(NotificationsPageData{
		Rows: []NotificationRow{{
			ID: "n-2", Title: "Recovered", Body: "ok", Read: true,
		}},
	}).Render(context.Background(), &buf))
	html := buf.String()
	require.NotContains(t, html, "badge badge-new")
	require.NotContains(t, html, `id="mark-all-read"`)
	require.NotContains(t, html, "Mark as read")
}

func TestPipelineDLQPage_ShowsEmptyState(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, PipelineDLQPage(PipelineDLQPageData{}).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "No dead letters")
	require.Contains(t, html, "lynx.pipeline_dlq")
	require.Contains(t, html, `href="/app/pipelines" onclick="return lynxGoBack(event)"`)
	require.Contains(t, html, "no message-count cap")
}

func TestPipelineDLQPage_RendersEntriesAndRunsLink(t *testing.T) {
	var buf bytes.Buffer
	page := PipelineDLQPage(PipelineDLQPageData{
		Depth: 1,
		Rows: []PipelineDLQRow{{
			ID: "1733126400000-0", Pipeline: "disk-full", RawEventID: "re-1", EventID: "ev-9",
			Error: "webhook 502", Time: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC),
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "Waiting")
	require.Contains(t, html, "1 of 1 waiting")
	require.Contains(t, html, "disk-full")
	require.Contains(t, html, `href="/app/pipelines/disk-full/runs"`)
	require.Contains(t, html, "re-1")
	require.Contains(t, html, `href="/app/events/ev-9"`)
	require.Contains(t, html, "webhook 502")
	require.Contains(t, html, "lynxRetryDLQ")
	require.Contains(t, html, "lynxDeleteDLQ")
	require.Contains(t, html, "lynxRetryDLQBatch")
	require.Contains(t, html, "lynxDeleteDLQBatch")
	require.Contains(t, html, "Retry page")
	require.Contains(t, html, "Discard all")
	require.Contains(t, html, "/static/js/pipelines.js")
}

func TestPipelineDLQPage_ShowsLoadMoreWithCursor(t *testing.T) {
	var buf bytes.Buffer
	page := PipelineDLQPage(PipelineDLQPageData{
		Depth: 51, HasMore: true, NextCursor: PipelineDLQRowsURL("1733126400000-0", ""),
		Rows: []PipelineDLQRow{{ID: "1733126400000-0", Pipeline: "p", Error: "e"}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "Load more")
	require.Contains(t, html, "/app/pipeline-dlq/rows?cursor=1733126400000-0")
}

func TestPipelineRunsPage_StatusFilterAndMissingEvent(t *testing.T) {
	var buf bytes.Buffer
	page := PipelineRunsPage(PipelineRunsPageData{
		Name: "disk-full", Status: pipeline.RunStatusFailed,
		Rows: []PipelineRunRow{{
			ID: "re2:disk-full", Pipeline: "disk-full", RawEventID: "re2",
			Status: pipeline.RunStatusFailed,
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `<option value="failed" selected>`)
	require.Contains(t, html, `href="/app/pipelines/disk-full"`)
	require.Contains(t, html, `>re2</code>`)
	require.NotContains(t, html, "/app/events/")
	require.Contains(t, html, "Retry with current definition")
}

func TestPipelineRunsPage_ShowsNoMatchStateWhenFilteredAndEmpty(t *testing.T) {
	var buf bytes.Buffer
	page := PipelineRunsPage(PipelineRunsPageData{Name: "disk-full", Status: pipeline.RunStatusOK, Summary: RunSummary{Total: 3, Failed: 3}})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "No runs match this status")
	require.NotContains(t, html, "No runs yet")
}

func TestPipelineEditorPage_RendersTryRunControls(t *testing.T) {
	var buf bytes.Buffer
	page := PipelineEditorPage(PipelineEditorData{
		Name: "disk-full", Enabled: true, TriggerType: "docker.health",
		RecentEvents: []PipelineTryEvent{{
			EventID: "ev-1", RawEventID: "re-1", Title: "Disk full", Type: "docker.health", Source: "docker",
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `id="pipeline-trigger-cooldown"`)
	require.Contains(t, html, `id="pipeline-trigger-cooldown-seconds"`)
	require.Contains(t, html, `id="pipeline-try-event"`)
	require.Contains(t, html, `value="re-1"`)
	require.Contains(t, html, `id="pipeline-try-payload"`)
	require.Contains(t, html, `id="pipeline-try-deliver"`)
	require.Contains(t, html, "Live delivery")
	require.Contains(t, html, "lynxTryPipeline")
}

func TestPipelineDLQPage_LeavesRawEventUnlinkedWhenEventMissing(t *testing.T) {
	var buf bytes.Buffer
	page := PipelineDLQPage(PipelineDLQPageData{
		Depth: 1,
		Rows: []PipelineDLQRow{{
			ID: "1-0", Pipeline: "disk-full", RawEventID: "re-gone",
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, ">re-gone</code>")
	require.NotContains(t, html, "/app/events/")
	require.Contains(t, html, `href="/app/pipelines/disk-full/runs"`)
}

func TestEventURL(t *testing.T) {
	require.Equal(t, "/app/events/ev-1", EventURL("ev-1"))
	require.Empty(t, EventURL(""))
	require.Equal(t, "/app/pipelines/disk-full/runs?status=failed", PipelineRunsPageURL("disk-full", pipeline.RunStatusFailed))
	require.Equal(t, "/app/pipelines/disk-full/runs", PipelineRunsPageURL("disk-full", ""))
}

func TestAboutPage_RendersFactualCopyWithoutNavLink(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, AboutPage("csrf-token", "v1.2.3").Render(context.Background(), &buf))
	html := buf.String()
	require.NotContains(t, html, `class="nav-link is-active" aria-current="page" href="/app/about"`)
	require.NotContains(t, html, `class="nav-link" href="/app/about"`)
	require.Contains(t, html, `<a href="/app/about">About</a>`)
	require.Contains(t, html, "Lynx is an event hub for homelab and LAN use.")
	require.Contains(t, html, "Lynx collects application events and can run automated pipelines when matching events arrive.")
	require.NotContains(t, html, "immutable RawEvents")
	require.NotContains(t, html, "projected 1:1")
	require.NotContains(t, html, "closed step set")
	require.Contains(t, html, `class="code-chip">notify</code>`)
	require.Contains(t, html, `class="code-chip">http_request</code>`)
	require.Contains(t, html, `class="code-chip">set</code>`)
	require.Contains(t, html, `class="code-chip">condition</code>`)
	require.Contains(t, html, `class="code-chip">stop</code>`)
	require.Contains(t, html, "v1.2.3")
	require.Contains(t, html, "0.0.0.0:6123")
	require.Contains(t, html, `class="code-chip">lynx.yaml</code>`)
	require.Contains(t, html, `href="https://github.com/sysatom/lynx"`)
	require.Contains(t, html, "github.com/sysatom/lynx ↗")
	require.Contains(t, html, `href="https://github.com/sysatom/lynx/tree/master/docs/user-guide"`)
	require.Contains(t, html, "User Guide ↗")
	require.Contains(t, html, "Do not port-forward Lynx to the public Internet without a TLS reverse proxy.")
	require.Contains(t, html, `class="alert alert-warning about-warning"`)
	require.Contains(t, html, `class="about-warning-icon"`)
	require.Contains(t, html, `</div></div><div class="alert alert-warning about-warning"`)
	require.NotContains(t, html, "MIT License")
	require.NotContains(t, html, "Apache License")
}

func TestSummarizeDLQError(t *testing.T) {
	require.Equal(t, "webhook 502", SummarizeDLQError("webhook 502"))
	require.Equal(t, "connection refused", SummarizeDLQError("connection refused\n<html>big dump</html>"))
	long := strings.Repeat("e", 200)
	sum := SummarizeDLQError(long)
	require.True(t, strings.HasSuffix(sum, "..."))
	require.LessOrEqual(t, len(sum), 140)
}

func TestPipelineDLQCountHint(t *testing.T) {
	require.Equal(t, "No dead letters waiting.", PipelineDLQCountHint(PipelineDLQPageData{}))
	require.Equal(t, "Showing 2 of 10 waiting.", PipelineDLQCountHint(PipelineDLQPageData{
		Depth: 10, Rows: []PipelineDLQRow{{}, {}},
	}))
	require.Contains(t, PipelineDLQCountHint(PipelineDLQPageData{
		Depth: 10, Matched: 3, Pipeline: "disk-full", Rows: []PipelineDLQRow{{}},
	}), "matching disk-full")
}

func TestPipelineRunStatusLabel_Suppressed(t *testing.T) {
	require.Equal(t, "Suppressed", PipelineRunStatusLabel(pipeline.RunStatusSuppressed))
	require.Equal(t, "badge badge-muted", PipelineRunStatusClass(pipeline.RunStatusSuppressed))
	require.False(t, IsFailedRunStatus(pipeline.RunStatusSuppressed))
}

func TestPipelineRetryAttemptsAttr(t *testing.T) {
	require.Equal(t, "3", PipelineRetryAttemptsAttr(0))
	require.Equal(t, "3", PipelineRetryAttemptsAttr(-1))
	require.Equal(t, "5", PipelineRetryAttemptsAttr(5))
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
