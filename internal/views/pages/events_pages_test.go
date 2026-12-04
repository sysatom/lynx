package pages

import (
	"bytes"
	"context"
	"github.com/sysatom/lynx/internal/views/partials"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/sysatom/lynx/pkg/pipeline"
)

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
	require.Equal(t, "docker", partials.SourceDisplayName("docker"))
	require.Equal(t, "custom-exporter", partials.SourceDisplayName("custom-exporter"))
	require.Equal(t, "event", partials.SourceDisplayName(""))
	require.Equal(t, "--source-icon:url(/static/img/sources/docker.svg)", partials.SourceIconMaskStyle("docker"))
	require.Equal(t, "--source-icon:url(/static/img/sources/miniflux.svg)", partials.SourceIconMaskStyle("miniflux"))
	require.Equal(t, "--source-icon:url(/static/img/sources/event.svg)", partials.SourceIconMaskStyle("custom-exporter"))
	require.Equal(t, "--source-icon:url(/static/img/sources/event.svg)", partials.SourceIconMaskStyle(""))
	require.Equal(t, "--source-brand:#6172FF", partials.SourceIconTileStyle("docker"))
	require.Equal(t, "--source-brand:#D70008", partials.SourceIconTileStyle("transmission"))
	require.Empty(t, partials.SourceIconTileStyle("custom-exporter"))
	require.Equal(t, "app-card-icon-tile", partials.AppIconTileClass("transmission"))
	require.Equal(t, "app-card-icon-tile is-dark-brand", partials.AppIconTileClass("github"))
	require.True(t, partials.IconBrandIsDark("github"))
	require.False(t, partials.IconBrandIsDark("transmission"))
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

func TestEventURL(t *testing.T) {
	require.Equal(t, "/app/events/ev-1", EventURL("ev-1"))
	require.Empty(t, EventURL(""))
	require.Equal(t, "/app/pipelines/disk-full/runs?status=failed", PipelineRunsPageURL("disk-full", pipeline.RunStatusFailed))
	require.Equal(t, "/app/pipelines/disk-full/runs", PipelineRunsPageURL("disk-full", ""))
}
