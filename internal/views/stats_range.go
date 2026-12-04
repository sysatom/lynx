package views

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Supported Stats page (and optional /api/v1/stats) time ranges.
const (
	StatsRange24h = "24h"
	StatsRange7d  = "7d"
	StatsRange30d = "30d"
)

// StatsRangeOption is one choice in the Stats range switch.
type StatsRangeOption struct {
	Value string
	Label string
	Aria  string
}

// StatsRangeOptions returns the three supported Stats windows, in
// display order. Extra ranges are not offered.
func StatsRangeOptions() []StatsRangeOption {
	return []StatsRangeOption{
		{Value: StatsRange24h, Label: "24 hours", Aria: "Last 24 hours"},
		{Value: StatsRange7d, Label: "7 days", Aria: "Last 7 days"},
		{Value: StatsRange30d, Label: "30 days", Aria: "Last 30 days"},
	}
}

// DefaultStatsRange maps panel.default_days onto a supported switch
// value. 1, 7, and 30 stay themselves; any other configured default
// falls back to 7d, the documented template default.
func DefaultStatsRange(defaultDays int) string {
	switch defaultDays {
	case 1:
		return StatsRange24h
	case 30:
		return StatsRange30d
	default:
		return StatsRange7d
	}
}

// ParseRequestedStatsRange reports whether raw is one of the supported
// range query values.
func ParseRequestedStatsRange(raw string) (string, bool) {
	switch strings.TrimSpace(raw) {
	case StatsRange24h, StatsRange7d, StatsRange30d:
		return strings.TrimSpace(raw), true
	default:
		return "", false
	}
}

// ParseStatsRange returns a supported range from a query value, or the
// mapped panel default when the value is missing or invalid.
func ParseStatsRange(raw string, defaultDays int) string {
	if r, ok := ParseRequestedStatsRange(raw); ok {
		return r
	}
	return DefaultStatsRange(defaultDays)
}

// StatsRangeSince is the inclusive start of the window ending at until.
func StatsRangeSince(r string, until time.Time) time.Time {
	switch r {
	case StatsRange24h:
		return until.Add(-24 * time.Hour)
	case StatsRange30d:
		return until.AddDate(0, 0, -30)
	default:
		return until.AddDate(0, 0, -7)
	}
}

// RangeLabel is the user-facing name of the selected window.
func (d StatsPageData) RangeLabel() string {
	switch d.SelectedRange() {
	case StatsRange24h:
		return "Last 24 hours"
	case StatsRange30d:
		return "Last 30 days"
	default:
		return "Last 7 days"
	}
}

// SelectedRange is the highlighted switch value. An empty Range is
// treated as 7d so tests and unset models still render a valid control.
func (d StatsPageData) SelectedRange() string {
	if r, ok := ParseRequestedStatsRange(d.Range); ok {
		return r
	}
	return StatsRange7d
}

// RangeURL is the Stats page for a range, starting at the first details
// page so changing the window does not keep a stale page index.
func (d StatsPageData) RangeURL(r string) string {
	if _, ok := ParseRequestedStatsRange(r); !ok {
		r = d.SelectedRange()
	}
	return "/app/stats?range=" + url.QueryEscape(r)
}

// DetailsURL builds the stats page URL for a details page, preserving
// the selected range when it is set. Page 1 omits page=; the fragment
// returns the reader to the details section after the full-page
// navigation.
func (d StatsPageData) DetailsURL(page int) string {
	q := url.Values{}
	if _, ok := ParseRequestedStatsRange(d.Range); ok {
		q.Set("range", d.Range)
	}
	if page > 1 {
		q.Set("page", strconv.Itoa(page))
	}
	u := "/app/stats"
	if enc := q.Encode(); enc != "" {
		u += "?" + enc
	}
	return u + "#stats-details"
}

// StatsDetailsURL is DetailsURL with no range set, kept for callers
// that only need a page index.
func StatsDetailsURL(page int) string {
	return StatsPageData{}.DetailsURL(page)
}

// EmptyTitle is the empty-state heading when the selected window has
// no rollup rows.
func (StatsPageData) EmptyTitle() string {
	return "No events in this range"
}

// EmptyDescription explains that the current window is empty and how
// to widen it or ingest events.
func (d StatsPageData) EmptyDescription() string {
	window := strings.ToLower(d.RangeLabel())
	if d.SelectedRange() == StatsRange30d {
		return fmt.Sprintf("No event rollups in the %s. Ingest events first with a token from the Tokens page or a connector in lynx.yaml.", window)
	}
	return fmt.Sprintf("No event rollups in the %s. Try a longer range, or ingest events first with a token from the Tokens page or a connector in lynx.yaml.", window)
}
