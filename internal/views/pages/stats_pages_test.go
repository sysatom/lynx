package pages

import (
	"bytes"
	"context"
	"github.com/sysatom/lynx/internal/views/partials"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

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
	require.Equal(t, "2026-11-25 10:00", partials.FormatDateTimeMinutes(bucket1))
	require.Equal(t, "11-25", partials.FormatMonthDay(bucket1))
	require.Equal(t, "11-25 10:00", partials.FormatMonthDayTime(bucket1))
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
	require.Contains(t, html, "No events in this range")
	require.Contains(t, html, "No event rollups in the last 7 days")
	require.Contains(t, html, "Try a longer range")
	require.Contains(t, html, "token from the Tokens page")
	require.Contains(t, html, `aria-label="Stats time range"`)
	require.Contains(t, html, `href="/app/stats?range=24h"`)
	require.Contains(t, html, `href="/app/stats?range=30d"`)
	require.Contains(t, html, `class="stats-range-option is-active"`)
	require.Contains(t, html, `aria-current="true" aria-label="Last 7 days"`)
	require.NotContains(t, html, `class="chart-bars"`)
	require.NotContains(t, html, "Total events")
}
