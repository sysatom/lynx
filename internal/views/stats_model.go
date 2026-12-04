package views

import (
	"fmt"
	"math"
	"sort"
	"time"
)

// StatRow is one aggregated stats bucket.
type StatRow struct {
	Bucket   time.Time
	Type     string
	Source   string
	Severity string
	Count    int64
}

// StatsPageData is the stats page model. Rows holds every rollup in
// the panel window and feeds the charts; the details table renders
// one page of it (see DetailsRows).
type StatsPageData struct {
	CSRFToken string
	Rows      []StatRow
	// DetailsPage is the requested 1-based details table page;
	// out-of-range values are clamped when rendering.
	DetailsPage int
}

// StatPoint is one bucket total on the stats timeline chart.
type StatPoint struct {
	Bucket time.Time
	Count  int64
}

// StatSlice is one labelled total in a stats breakdown chart.
// Percent is the slice's share of the page total, used as its bar
// length; it is at least 1 when Count is positive.
type StatSlice struct {
	Label   string
	Count   int64
	Percent int
}

// Total returns the summed event count across all rollup rows.
func (d StatsPageData) Total() int64 {
	var total int64
	for _, r := range d.Rows {
		total += r.Count
	}
	return total
}

// DistinctTypes returns the number of distinct event types in the rows.
func (d StatsPageData) DistinctTypes() int {
	return len(distinctStatKeys(d.Rows, func(r StatRow) string { return r.Type }))
}

// DistinctSources returns the number of distinct sources in the rows.
func (d StatsPageData) DistinctSources() int {
	return len(distinctStatKeys(d.Rows, func(r StatRow) string { return r.Source }))
}

func distinctStatKeys(rows []StatRow, key func(StatRow) string) map[string]struct{} {
	seen := make(map[string]struct{}, len(rows))
	for _, r := range rows {
		seen[key(r)] = struct{}{}
	}
	return seen
}

// Timeline returns per-bucket totals in bucket order, summing every
// type, source, and severity recorded for the bucket. Rollup buckets
// are hour-truncated (see pkg/event), so hours between the first and
// last bucket without any rollup are filled with zero-count points;
// without them the chart would silently compress empty hours away.
func (d StatsPageData) Timeline() []StatPoint {
	byBucket := make(map[time.Time]int64, len(d.Rows))
	for _, r := range d.Rows {
		byBucket[r.Bucket] += r.Count
	}
	points := make([]StatPoint, 0, len(byBucket))
	for bucket, count := range byBucket {
		points = append(points, StatPoint{Bucket: bucket, Count: count})
	}
	sort.Slice(points, func(i, j int) bool { return points[i].Bucket.Before(points[j].Bucket) })
	if len(points) < 2 {
		return points
	}
	first, last := points[0].Bucket, points[len(points)-1].Bucket
	steps := int(last.Sub(first)/time.Hour) + 1
	// The panel window is at most the retention window; refuse to
	// synthesize an unbounded axis from out-of-window rows.
	if steps > 24*32 {
		return points
	}
	filled := make([]StatPoint, 0, steps)
	for t := first; !t.After(last); t = t.Add(time.Hour) {
		filled = append(filled, StatPoint{Bucket: t, Count: byBucket[t]})
	}
	return filled
}

// TimelineMax returns the largest per-bucket total, or 0 without rows.
func (d StatsPageData) TimelineMax() int64 {
	return d.Peak().Count
}

// Peak returns the busiest bucket; ties keep the earliest bucket.
func (d StatsPageData) Peak() StatPoint {
	var peak StatPoint
	for _, p := range d.Timeline() {
		if p.Count > peak.Count {
			peak = p
		}
	}
	return peak
}

// TimelineStart is the first charted bucket, or the zero time.
func (d StatsPageData) TimelineStart() time.Time {
	points := d.Timeline()
	if len(points) == 0 {
		return time.Time{}
	}
	return points[0].Bucket
}

// TimelineEnd is the last charted bucket, or the zero time.
func (d StatsPageData) TimelineEnd() time.Time {
	points := d.Timeline()
	if len(points) == 0 {
		return time.Time{}
	}
	return points[len(points)-1].Bucket
}

// TimelineBucketCount is the number of charted buckets.
func (d StatsPageData) TimelineBucketCount() int {
	return len(d.Timeline())
}

// TimelineRangeIsSingle reports whether the first and last buckets
// format as the same list-precision timestamp.
func (d StatsPageData) TimelineRangeIsSingle() bool {
	points := d.Timeline()
	if len(points) == 0 {
		return true
	}
	return FormatOccurred(points[0].Bucket) == FormatOccurred(points[len(points)-1].Bucket)
}

// TimelineGranularityLabel describes the chart bucket size.
// Rollups are hour-truncated (see pkg/event), so this stays "Hourly
// buckets" for the current store.
func (StatsPageData) TimelineGranularityLabel() string {
	return "Hourly buckets"
}

// TimelineYTicks returns top-to-bottom Y-axis labels, always including
// 0 and the peak when the peak is positive.
func TimelineYTicks(peak int64) []int64 {
	if peak <= 0 {
		return []int64{0}
	}
	if peak == 1 {
		return []int64{1, 0}
	}
	mid := peak / 2
	if mid == 0 || mid == peak {
		return []int64{peak, 0}
	}
	return []int64{peak, mid, 0}
}

func (d StatsPageData) TimelineYTicks() []int64 {
	return TimelineYTicks(d.TimelineMax())
}

// TimelineXTickIndices returns evenly spaced chart column indexes
// for X-axis date labels, including the first and last bucket.
func TimelineXTickIndices(n int) []int {
	const maxTicks = 6
	if n <= 0 {
		return nil
	}
	if n <= maxTicks {
		out := make([]int, n)
		for i := range n {
			out[i] = i
		}
		return out
	}
	out := make([]int, 0, maxTicks)
	prev := -1
	for i := 0; i < maxTicks; i++ {
		idx := int(math.Round(float64(i) * float64(n-1) / float64(maxTicks-1)))
		if idx == prev {
			continue
		}
		out = append(out, idx)
		prev = idx
	}
	return out
}

func (d StatsPageData) ShowTimelineXTick(i int) bool {
	for _, idx := range TimelineXTickIndices(len(d.Timeline())) {
		if idx == i {
			return true
		}
	}
	return false
}

// TimelineRangeLabel describes the first and last charted buckets.
func (d StatsPageData) TimelineRangeLabel() string {
	points := d.Timeline()
	if len(points) == 0 {
		return ""
	}
	first := FormatOccurred(points[0].Bucket)
	last := FormatOccurred(points[len(points)-1].Bucket)
	if first == last {
		return first
	}
	return first + " — " + last
}

// TimelineAriaLabel summarizes the timeline chart for assistive tech;
// the details table below the charts carries the exact values.
func (d StatsPageData) TimelineAriaLabel() string {
	points := d.Timeline()
	if len(points) == 0 {
		return "Bar chart of events per bucket. No data."
	}
	peak := d.Peak()
	return fmt.Sprintf(
		"Bar chart of events per bucket: %d events across %d buckets, peaking at %d events at %s.",
		d.Total(), len(points), peak.Count, FormatOccurred(peak.Bucket),
	)
}

// ByType returns event totals grouped by type, busiest first.
func (d StatsPageData) ByType() []StatSlice {
	return statSlices(d.Rows, func(r StatRow) string { return r.Type }, d.Total())
}

// BySource returns event totals grouped by source, busiest first.
func (d StatsPageData) BySource() []StatSlice {
	return statSlices(d.Rows, func(r StatRow) string { return r.Source }, d.Total())
}

// BySeverity returns event totals grouped by severity, busiest first.
func (d StatsPageData) BySeverity() []StatSlice {
	return statSlices(d.Rows, func(r StatRow) string { return r.Severity }, d.Total())
}

// statsChartTopN caps breakdown charts so long tails stay in the
// details table instead of stretching the page.
const statsChartTopN = 8

func statSlices(rows []StatRow, key func(StatRow) string, total int64) []StatSlice {
	byLabel := make(map[string]int64, len(rows))
	for _, r := range rows {
		byLabel[key(r)] += r.Count
	}
	slices := make([]StatSlice, 0, len(byLabel))
	for label, count := range byLabel {
		percent := 0
		if total > 0 && count > 0 {
			percent = int((count*100 + total/2) / total)
			if percent < 1 {
				percent = 1
			}
		}
		slices = append(slices, StatSlice{Label: label, Count: count, Percent: percent})
	}
	sort.Slice(slices, func(i, j int) bool {
		if slices[i].Count != slices[j].Count {
			return slices[i].Count > slices[j].Count
		}
		return slices[i].Label < slices[j].Label
	})
	if len(slices) > statsChartTopN {
		slices = slices[:statsChartTopN]
	}
	return slices
}

// StatHeight returns a timeline bar height as a percentage of the
// peak bucket, with a small minimum so non-zero buckets stay visible.
func StatHeight(count, peak int64) int {
	if count <= 0 || peak <= 0 {
		return 0
	}
	height := int((count*100 + peak/2) / peak)
	if height < 4 {
		return 4
	}
	return height
}

// StatHeightStyle returns the inline style for a timeline bar.
func StatHeightStyle(count, peak int64) string {
	return fmt.Sprintf("height:%d%%", StatHeight(count, peak))
}

// StatWidthStyle returns the inline style for a breakdown bar.
func StatWidthStyle(percent int) string {
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	return fmt.Sprintf("width:%d%%", percent)
}

// StatBucketRange describes one hourly bucket as a start–end window.
// The fallback is UTC minutes; the browser rewrites tooltips locally.
func StatBucketRange(start time.Time) string {
	end := start.Add(time.Hour)
	left := FormatDateTimeMinutes(start)
	right := FormatDateTimeMinutes(end)
	if left[:10] == right[:10] {
		return left + "–" + right[11:]
	}
	return left + " – " + right
}

// StatPointTitle returns the tooltip text for one timeline bar.
func StatPointTitle(p StatPoint) string {
	noun := "events"
	if p.Count == 1 {
		noun = "event"
	}
	return fmt.Sprintf("%s · %d %s", StatBucketRange(p.Bucket), p.Count, noun)
}

// statsDetailsPageSize is the number of rollup rows per details page.
const statsDetailsPageSize = 20

// StatPageLink is one entry in the details pagination control.
// Ellipsis entries collapse a gap between page numbers and have no URL.
type StatPageLink struct {
	Number   int
	URL      string
	Current  bool
	Ellipsis bool
}

// DetailsTotalPages returns the number of details pages, at least 1.
func (d StatsPageData) DetailsTotalPages() int {
	pages := (len(d.Rows) + statsDetailsPageSize - 1) / statsDetailsPageSize
	if pages < 1 {
		return 1
	}
	return pages
}

func (d StatsPageData) detailsPage() int {
	page := d.DetailsPage
	if page < 1 {
		return 1
	}
	if page > d.DetailsTotalPages() {
		return d.DetailsTotalPages()
	}
	return page
}

// detailsOrdered returns rollup rows newest-bucket-first for the
// details table. The chart still uses Timeline(), which stays oldest
// to newest, left to right.
func (d StatsPageData) detailsOrdered() []StatRow {
	rows := append([]StatRow(nil), d.Rows...)
	sort.SliceStable(rows, func(i, j int) bool {
		return rows[i].Bucket.After(rows[j].Bucket)
	})
	return rows
}

// DetailsRows returns the rollup rows on the current details page,
// newest buckets first. Charts always aggregate the full Rows in
// chronological order; only the table is sorted and paged.
func (d StatsPageData) DetailsRows() []StatRow {
	rows := d.detailsOrdered()
	if len(rows) == 0 {
		return nil
	}
	start := (d.detailsPage() - 1) * statsDetailsPageSize
	if start >= len(rows) {
		return nil
	}
	end := start + statsDetailsPageSize
	if end > len(rows) {
		end = len(rows)
	}
	return rows[start:end]
}

// DetailsShowingRange describes the visible details slice.
func (d StatsPageData) DetailsShowingRange() string {
	rows := d.DetailsRows()
	if len(rows) == 0 {
		return "No rows"
	}
	start := (d.detailsPage()-1)*statsDetailsPageSize + 1
	end := start + len(rows) - 1
	return fmt.Sprintf("Showing %d-%d of %d rows · Page %d of %d", start, end, len(d.Rows), d.detailsPage(), d.DetailsTotalPages())
}

// StatsDetailsURL builds the stats page URL for a details page.
// Page 1 omits the query string; the fragment returns the reader to
// the details section after the full-page navigation.
func StatsDetailsURL(page int) string {
	if page <= 1 {
		return "/app/stats#stats-details"
	}
	return fmt.Sprintf("/app/stats?page=%d#stats-details", page)
}

// DetailsPageLinks returns numbered pagination links for the details
// table, collapsing pages far from the current one into ellipses.
func (d StatsPageData) DetailsPageLinks() []StatPageLink {
	totalPages := d.DetailsTotalPages()
	if totalPages <= 1 {
		return nil
	}
	page := d.detailsPage()
	var links []StatPageLink
	prev := 0
	for n := 1; n <= totalPages; n++ {
		if n != 1 && n != totalPages && (n < page-1 || n > page+1) {
			continue
		}
		if prev != 0 && n-prev > 1 {
			links = append(links, StatPageLink{Ellipsis: true})
		}
		links = append(links, StatPageLink{Number: n, URL: StatsDetailsURL(n), Current: n == page})
		prev = n
	}
	return links
}

// DetailsPrevURL returns the previous details page URL, empty on page 1.
func (d StatsPageData) DetailsPrevURL() string {
	if d.detailsPage() <= 1 {
		return ""
	}
	return StatsDetailsURL(d.detailsPage() - 1)
}

// DetailsNextURL returns the next details page URL, empty on the last page.
func (d StatsPageData) DetailsNextURL() string {
	if d.detailsPage() >= d.DetailsTotalPages() {
		return ""
	}
	return StatsDetailsURL(d.detailsPage() + 1)
}

// StatBarClass returns the fill class for a breakdown bar, coloring
// severity bars by severity and other dimensions with the accent.
func StatBarClass(severity bool, label string) string {
	if !severity {
		return "hbar-fill"
	}
	switch label {
	case "warning":
		return "hbar-fill hbar-fill-warning"
	case "error", "critical":
		return "hbar-fill hbar-fill-error"
	default:
		return "hbar-fill hbar-fill-info"
	}
}
