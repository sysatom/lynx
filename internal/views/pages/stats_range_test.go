package pages

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseStatsRange_MapsPanelDefaultAndQuery(t *testing.T) {
	require.Equal(t, StatsRange7d, DefaultStatsRange(7))
	require.Equal(t, StatsRange24h, DefaultStatsRange(1))
	require.Equal(t, StatsRange30d, DefaultStatsRange(30))
	require.Equal(t, StatsRange7d, DefaultStatsRange(10), "undocumented defaults fall back to 7d")
	require.Equal(t, StatsRange7d, DefaultStatsRange(0))

	require.Equal(t, StatsRange24h, ParseStatsRange("24h", 7))
	require.Equal(t, StatsRange30d, ParseStatsRange("30d", 7))
	require.Equal(t, StatsRange7d, ParseStatsRange("", 7))
	require.Equal(t, StatsRange7d, ParseStatsRange("14d", 7))
	require.Equal(t, StatsRange30d, ParseStatsRange("", 30))
	require.Equal(t, StatsRange7d, ParseStatsRange("nope", 10))

	_, ok := ParseRequestedStatsRange("7d")
	require.True(t, ok)
	_, ok = ParseRequestedStatsRange("14d")
	require.False(t, ok)
}

func TestStatsRangeSince_UsesRealWindows(t *testing.T) {
	until := time.Date(2026, 12, 4, 15, 30, 0, 0, time.UTC)
	require.Equal(t, until.Add(-24*time.Hour), StatsRangeSince(StatsRange24h, until))
	require.Equal(t, until.AddDate(0, 0, -7), StatsRangeSince(StatsRange7d, until))
	require.Equal(t, until.AddDate(0, 0, -30), StatsRangeSince(StatsRange30d, until))
	require.Equal(t, until.AddDate(0, 0, -7), StatsRangeSince("", until))
}

func TestStatsPageData_TimelinePadsSelectedWindow(t *testing.T) {
	until := time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)
	since := until.Add(-24 * time.Hour)
	busy := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	data := StatsPageData{
		Range: StatsRange24h,
		Since: since,
		Until: until,
		Rows: []StatRow{
			{Bucket: busy, Type: "docker.health", Source: "docker", Severity: "warning", Count: 4},
		},
	}
	require.Equal(t, int64(4), data.Total())
	points := data.Timeline()
	require.Len(t, points, 25, "24h window is 24 hours plus the current truncated hour")
	require.Equal(t, since.Truncate(time.Hour), points[0].Bucket)
	require.Equal(t, until.Truncate(time.Hour), points[len(points)-1].Bucket)
	require.Equal(t, int64(4), data.Peak().Count)
	require.Equal(t, busy, data.Peak().Bucket)
	var zeros int
	for _, p := range points {
		if p.Count == 0 {
			zeros++
		}
	}
	require.Equal(t, 24, zeros)
}

func TestStatsPageData_DetailsURLsPreserveRange(t *testing.T) {
	rows := make([]StatRow, 45)
	data := StatsPageData{Rows: rows, DetailsPage: 2, Range: StatsRange24h}
	require.Equal(t, "/app/stats?page=3&range=24h#stats-details", data.DetailsNextURL())
	require.Equal(t, "/app/stats?range=24h#stats-details", data.DetailsPrevURL())
	require.Equal(t, "/app/stats?range=7d", data.RangeURL(StatsRange7d))
	require.Equal(t, "Last 24 hours", data.RangeLabel())
}

func TestStatsPage_RendersRangeSwitchAndFollowsWindow(t *testing.T) {
	until := time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)
	since := until.AddDate(0, 0, -7)
	rows := []StatRow{
		{Bucket: until.Add(-2 * time.Hour), Type: "docker.health", Source: "docker", Severity: "warning", Count: 2},
		{Bucket: until.Add(-3 * time.Hour), Type: "miniflux.entry.created", Source: "miniflux", Severity: "info", Count: 5},
	}
	var buf bytes.Buffer
	page := StatsPage(StatsPageData{Rows: rows, Range: StatsRange7d, Since: since, Until: until})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `aria-label="Stats time range"`)
	require.Contains(t, html, `href="/app/stats?range=24h"`)
	require.Contains(t, html, `href="/app/stats?range=30d"`)
	require.Contains(t, html, `class="stats-range-option is-active"`)
	require.Contains(t, html, `aria-current="true" aria-label="Last 7 days"`)
	require.Contains(t, html, "7 events across 169 buckets")
	require.Contains(t, html, `<p class="stat-value">7</p>`)
	require.NotContains(t, html, "No events in this range")
}

func TestStatsPage_EmptyStateOnThirtyDaysOmitsLongerHint(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, StatsPage(StatsPageData{Range: StatsRange30d}).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "No events in this range")
	require.Contains(t, html, "No event rollups in the last 30 days")
	require.NotContains(t, html, "Try a longer range")
	require.Contains(t, html, `aria-current="true" aria-label="Last 30 days"`)
}

func TestStatsPageData_TimelineKeepsCountsWhenBucketsAreNotUTC(t *testing.T) {
	loc := time.FixedZone("GMT+8", 8*3600)
	until := time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)
	since := until.Add(-24 * time.Hour)
	// Same instant as 2026-12-04 10:00 UTC, but not in UTC — this is
	// how Postgres/Ent timestamps often arrive on a local machine.
	busy := time.Date(2026, 12, 4, 18, 0, 0, 0, loc)
	data := StatsPageData{
		Range: StatsRange24h,
		Since: since,
		Until: until,
		Rows: []StatRow{
			{Bucket: busy, Type: "docker.health", Source: "docker", Severity: "warning", Count: 12},
			{Bucket: busy, Type: "miniflux.entry.created", Source: "miniflux", Severity: "info", Count: 5},
		},
	}
	require.Equal(t, int64(17), data.Total())
	var series int64
	for _, p := range data.Timeline() {
		series += p.Count
	}
	require.Equal(t, data.Total(), series, "timeline must not drop counts when bucket locations differ from the window")
	require.True(t, data.HasPeak())
	require.Equal(t, int64(17), data.Peak().Count)
	require.True(t, data.Peak().Bucket.Equal(busy))
	require.False(t, data.Peak().Bucket.IsZero())
	require.Equal(t, int64(17), data.TimelineMax())
}

func TestStatsPageData_PeakNeverUsesZeroTimeWhenTotalsExist(t *testing.T) {
	loc := time.FixedZone("GMT+8", 8*3600)
	until := time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)
	since := until.AddDate(0, 0, -30)
	busy := time.Date(2026, 12, 1, 18, 0, 0, 0, loc)
	other := time.Date(2026, 12, 1, 20, 0, 0, 0, loc)
	data := StatsPageData{
		Range: StatsRange30d,
		Since: since,
		Until: until,
		Rows: []StatRow{
			{Bucket: busy, Type: "miniflux.entry.created", Source: "miniflux", Severity: "info", Count: 10},
			{Bucket: other, Type: "docker.container.died", Source: "docker", Severity: "warning", Count: 4},
			{Bucket: time.Date(2026, 11, 20, 8, 0, 0, 0, loc), Type: "wakapi.day.summarized", Source: "wakapi", Severity: "info", Count: 6},
		},
	}
	require.Equal(t, int64(20), data.Total())
	var series int64
	for _, p := range data.Timeline() {
		series += p.Count
	}
	require.Equal(t, data.Total(), series)
	require.Equal(t, "Daily buckets", data.TimelineGranularityLabel())
	require.Less(t, data.TimelineBucketCount(), 40)
	require.Greater(t, data.TimelineBucketCount(), 28)
	require.True(t, data.HasPeak())
	require.Equal(t, int64(10), data.Peak().Count, "peak stays the busiest hour, not the busiest day")
	require.True(t, data.Peak().Bucket.Equal(busy))
	require.Equal(t, int64(14), data.TimelineMax(), "chart scale uses the busiest day")
	require.False(t, data.HasPeak() && data.Peak().Bucket.Year() <= 1)

	var buf bytes.Buffer
	require.NoError(t, StatsPage(data).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "Peak bucket")
	require.Contains(t, html, `<p class="stat-value">10</p>`)
	require.NotContains(t, html, "0001-01-01")
	require.NotContains(t, html, "1-01-01")
	require.Contains(t, html, "Daily buckets")
	require.Contains(t, html, "20 events across")
	require.NotContains(t, html, "20 events across 1 buckets")
	require.False(t, data.TimelineIsDense())
}

func TestStatsPage_PeakBucketOmitsZeroTime(t *testing.T) {
	require.False(t, StatsPageData{}.HasPeak())
	require.Equal(t, int64(3), StatsPageData{Rows: []StatRow{{
		Bucket: time.Time{}, Type: "x", Source: "y", Severity: "info", Count: 3,
	}}}.Total())
	// A zero bucket is skipped, so there is no peak time to show.
	require.False(t, StatsPageData{Rows: []StatRow{{
		Bucket: time.Time{}, Type: "x", Source: "y", Severity: "info", Count: 3,
	}}}.HasPeak())

	var buf bytes.Buffer
	require.NoError(t, StatsPage(StatsPageData{Rows: []StatRow{{
		Bucket: time.Time{}, Type: "docker.health", Source: "docker", Severity: "warning", Count: 3,
	}}}).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "Peak bucket")
	peak := html[strings.Index(html, "Peak bucket"):]
	peak = peak[:strings.Index(peak, "Events over time")]
	require.Contains(t, peak, "stat-sub muted")
	require.NotContains(t, peak, "0001-01-01")
	require.NotContains(t, peak, "1-01-01")
	require.NotContains(t, peak, `data-local="minutes"`)
	require.NotContains(t, html, `class="chart-meta"`)
	require.NotContains(t, html, `data-peak="0001-01-01T00:00:00Z"`)
}
