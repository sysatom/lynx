package views

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestEventsURL_SourceGroupAndHide(t *testing.T) {
	require.Equal(t, "/app/events?source=miniflux", EventsURL(EventFilter{Source: "miniflux"}, 1))
	require.Equal(t, "/app/events?group=source&source=miniflux", EventsURL(EventFilter{Source: "miniflux", Group: "source"}, 1))
	require.Equal(t, "/app/events?group=type&hide=docker.health&page=2", EventsURL(EventFilter{Group: "type", Hidden: []string{"docker.health", "", "docker.health"}}, 2))
	// Invalid group values are treated as the default timeline; hide is omitted.
	require.Equal(t, "/app/events?source=miniflux", EventsURL(EventFilter{Source: "miniflux", Group: "severity", Hidden: []string{"x"}}, 1))
	require.Equal(t, "/app/events", EventsURL(EventFilter{Group: "", Hidden: []string{"x"}}, 1))
}

func TestEventFilter_IsActiveIgnoresView(t *testing.T) {
	require.False(t, EventFilter{}.IsActive())
	require.False(t, EventFilter{Group: "source", Hidden: []string{"docker"}}.IsActive())
	require.True(t, EventFilter{Source: "docker"}.IsActive())
	require.True(t, EventFilter{Search: "disk"}.IsActive())
}

func TestEventFilter_ChipsDismissOneDimension(t *testing.T) {
	filter := EventFilter{Search: "disk", Type: "docker.health", Source: "docker", Severity: "critical", Status: "unread", Group: "source"}
	chips := filter.Chips()
	require.Equal(t, []string{"Search", "Type", "Source", "Severity", "Status"}, chipLabels(chips))
	require.Equal(t, "/app/events?group=source&severity=critical&source=docker&status=unread&type=docker.health", chipURL(t, chips, "Search"))
	require.Equal(t, "/app/events?group=source&q=disk&severity=critical&source=docker&status=unread", chipURL(t, chips, "Type"))
	require.Equal(t, "/app/events?group=source&q=disk&severity=critical&status=unread&type=docker.health", chipURL(t, chips, "Source"))
	require.Equal(t, EventFilter{Group: "source"}, EventFilter{Search: "x", Type: "t", Group: "source"}.WithoutSearch().WithoutType())
	require.Equal(t, "/app/events?group=source", filter.ClearFiltersURL())
	require.Equal(t, "/app/events", EventFilter{Source: "docker"}.ClearFiltersURL())
}

func TestEventFilter_ToggleHidden(t *testing.T) {
	f := EventFilter{Group: "source"}.ToggleHidden("docker").ToggleHidden("miniflux")
	require.Equal(t, []string{"docker", "miniflux"}, f.Hidden)
	require.True(t, f.Hides("docker"))
	f = f.ToggleHidden("docker")
	require.Equal(t, []string{"miniflux"}, f.Hidden)
	require.Equal(t, "miniflux", f.HiddenQuery())
	require.Equal(t, []string{"a", "b"}, ParseHiddenGroups(" a,,a, b "))
	require.Equal(t, "source", NormalizeEventGroup("source"))
	require.Equal(t, "type", NormalizeEventGroup("type"))
	require.Empty(t, NormalizeEventGroup("SOURCE"))
	require.Empty(t, NormalizeEventGroup("severity"))
}

func TestEnsureFilterOption(t *testing.T) {
	require.Equal(t, []string{"demo.ping", "docker.health"}, EnsureFilterOption([]string{"demo.ping", "docker.health"}, "docker.health"))
	require.Equal(t, []string{"demo.ping", "missing.type"}, EnsureFilterOption([]string{"demo.ping"}, "missing.type"))
	require.Equal(t, []string{"demo.ping"}, EnsureFilterOption([]string{"demo.ping"}, " "))
}

func TestEventsPage_SourceFilterChipsAndTypeLinks(t *testing.T) {
	occurred := time.Date(2026, 12, 2, 3, 4, 5, 0, time.UTC)
	filter := EventFilter{Search: "disk", Type: "docker.health", Source: "docker", Severity: "critical", Status: "unread"}
	data := EventsPageData{
		Rows: []EventRow{{
			ID: "e51", Source: "docker", Icon: "i", Title: "Disk full", Type: "docker.health",
			Severity: "critical", Status: "unread", OccurredAt: occurred,
			UpstreamURL: "https://example.com/issue/1",
		}},
		Filter:  filter,
		Types:   []string{"demo.ping", "docker.health"},
		Sources: []string{"docker", "miniflux"},
		Page:    1, PageSize: 50, TotalPages: 1, Total: 1,
	}
	var buf bytes.Buffer
	require.NoError(t, EventsPage(data).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `id="events-panel"`)
	require.Contains(t, html, `id="events-source"`)
	require.Contains(t, html, `name="source"`)
	require.Contains(t, html, `<option value="docker" selected>`)
	require.Contains(t, html, `name="group"`)
	require.Contains(t, html, `<option value="" selected>`)
	require.Contains(t, html, "Timeline")
	require.Contains(t, html, "Group by source")
	require.Contains(t, html, `class="filter-chip"`)
	require.Contains(t, html, `aria-label="Remove Source filter"`)
	require.Contains(t, html, `href="/app/events?q=disk&amp;severity=critical&amp;status=unread&amp;type=docker.health"`)
	require.Contains(t, html, `class="source-name source-link"`)
	require.Contains(t, html, `href="https://example.com/issue/1"`)
	require.Contains(t, html, `aria-label="Filter by source docker"`)
	require.Contains(t, html, `href="/app/events?q=disk&amp;severity=critical&amp;source=docker&amp;status=unread&amp;type=docker.health"`)
	require.Contains(t, html, `class="code-chip event-filter-link"`)
	require.NotContains(t, html, `class="event-group-head"`)
	require.Contains(t, html, `hx-target="#events-panel"`)
	require.Contains(t, html, `href="/app/events"`)
}

func TestEventsPage_GroupsBySourceWithCollapsibleCounts(t *testing.T) {
	occurred := time.Date(2026, 12, 2, 3, 4, 5, 0, time.UTC)
	filter := EventFilter{Group: "source", Hidden: []string{"miniflux"}}
	data := EventsPageData{
		Rows: []EventRow{
			{ID: "e1", Source: "docker", Title: "Disk full", Type: "docker.health", Severity: "critical", Status: "read", OccurredAt: occurred},
			{ID: "e2", Source: "miniflux", Title: "Article", Type: "miniflux.entry.created", Severity: "info", Status: "read", OccurredAt: occurred.Add(-time.Minute)},
			{ID: "e3", Source: "docker", Title: "Restarted", Type: "docker.health", Severity: "warning", Status: "read", OccurredAt: occurred.Add(-2 * time.Minute)},
		},
		Filter:      filter,
		GroupCounts: map[string]int64{"docker": 12, "miniflux": 4},
		Page:        1, PageSize: 50, TotalPages: 1, Total: 3,
	}
	var buf bytes.Buffer
	require.NoError(t, EventsPage(data).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `class="event-group-head"`)
	require.Contains(t, html, `aria-label="Hide group docker"`)
	require.Contains(t, html, `aria-expanded="true"`)
	require.Contains(t, html, `class="event-group-count"`)
	require.Contains(t, html, ">12</span>")
	require.Contains(t, html, `aria-label="Show group miniflux"`)
	require.Contains(t, html, `aria-expanded="false"`)
	require.Contains(t, html, ">4</span>")
	require.Contains(t, html, "Disk full")
	require.Contains(t, html, "Restarted")
	require.NotContains(t, html, "Article")
	require.Contains(t, html, `name="hide"`)
	require.Contains(t, html, `value="miniflux"`)
	require.Contains(t, html, `<option value="source" selected>`)
	require.Contains(t, html, `href="/app/events?group=source&amp;hide=miniflux%2Cdocker"`)
}

func TestEventDetailPage_TypeAndSourceFilterDoNotStealUpstream(t *testing.T) {
	var buf bytes.Buffer
	page := EventDetailPage(EventDetailData{
		ID: "e1", Title: "Example", Type: "miniflux.entry.created", Source: "miniflux",
		UpstreamURL: "https://example.com/1",
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `href="/app/events?type=miniflux.entry.created"`)
	require.Contains(t, html, `class="code-chip event-filter-link"`)
	require.Contains(t, html, `class="source-name source-link"`)
	require.Contains(t, html, `href="https://example.com/1"`)
	require.Contains(t, html, `aria-label="Filter by source miniflux"`)
	require.Contains(t, html, `href="/app/events?source=miniflux"`)
	require.NotContains(t, html, `hx-target="#events-panel"`)
}

func TestEventGroups_FirstSeenOrderAndWindowCounts(t *testing.T) {
	data := EventsPageData{
		Filter: EventFilter{Group: "type"},
		Rows: []EventRow{
			{ID: "1", Type: "docker.health", Title: "a"},
			{ID: "2", Type: "miniflux.entry.created", Title: "b"},
			{ID: "3", Type: "docker.health", Title: "c"},
		},
		GroupCounts: map[string]int64{"docker.health": 9, "miniflux.entry.created": 3},
		Page:        2,
	}
	groups := data.EventGroups()
	require.Equal(t, []string{"docker.health", "miniflux.entry.created"}, []string{groups[0].Key, groups[1].Key})
	require.Equal(t, int64(9), groups[0].Count)
	require.Len(t, groups[0].Rows, 2)
	require.Equal(t, "/app/events?group=type&hide=docker.health&page=2", groups[0].ToggleURL)
}

func chipLabels(chips []EventFilterChip) []string {
	out := make([]string, 0, len(chips))
	for _, c := range chips {
		out = append(out, c.Label)
	}
	return out
}

func chipURL(t *testing.T, chips []EventFilterChip, label string) string {
	t.Helper()
	for _, c := range chips {
		if c.Label == label {
			return c.RemoveURL
		}
	}
	t.Fatalf("no chip labelled %s", label)
	return ""
}
