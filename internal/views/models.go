// Package views renders HTMX-friendly HTML via templ.
package views

import (
	"fmt"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/pipeline"
)

// EventRow is a list row for the events table.
type EventRow struct {
	ID, Source, Icon, Title, Type, Severity, Status string
	// UpstreamURL is a payload-derived http(s) link to the upstream
	// object, or empty when the event has no usable link.
	UpstreamURL string
	OccurredAt  time.Time
}

// SourceIconMaskStyle is the inline CSS that paints the monochrome
// source SVG via mask-image. The path always comes from IconAssetPath,
// so it stays inside /static/img/sources/.
func SourceIconMaskStyle(source string) string {
	return "--source-icon:url(" + event.IconAssetPath(source) + ")"
}

// SourceDisplayName is the visible source label. An empty source shows
// the fallback icon name so the graphic is never the only cue.
func SourceDisplayName(source string) string {
	if strings.TrimSpace(source) != "" {
		return source
	}
	return event.IconForSource(source)
}

// EventFilter is the events list search, filter, and list-view state.
// Empty filter fields match everything. Group and Hidden are presentation
// only: they do not change which events are queried.
type EventFilter struct {
	Search   string
	Type     string
	Source   string
	Severity string
	Status   string
	// Group is the list presentation: "" (timeline), "source", or "type".
	Group string
	// Hidden is the set of collapsed group keys when Group is set.
	Hidden []string
}

// IsActive reports whether any search or filter narrows the list.
// The view (Group) and collapsed groups are not filters.
func (f EventFilter) IsActive() bool {
	return strings.TrimSpace(f.Search) != "" || f.Type != "" || f.Source != "" || f.Severity != "" || f.Status != ""
}

// NormalizeEventGroup accepts only "source" and "type"; anything else is the timeline.
func NormalizeEventGroup(v string) string {
	switch strings.TrimSpace(v) {
	case "source", "type":
		return v
	default:
		return ""
	}
}

// ParseHiddenGroups splits a comma-separated hide query into unique keys.
func ParseHiddenGroups(v string) []string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	seen := map[string]struct{}{}
	var out []string
	for _, p := range strings.Split(v, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return out
}

// HiddenQuery encodes Hidden for the hide query parameter.
func (f EventFilter) HiddenQuery() string {
	return strings.Join(ParseHiddenGroups(strings.Join(f.Hidden, ",")), ",")
}

// Hides reports whether this group key is collapsed.
func (f EventFilter) Hides(key string) bool {
	for _, h := range f.Hidden {
		if h == key {
			return true
		}
	}
	return false
}

// ToggleHidden adds or removes a collapsed group key.
func (f EventFilter) ToggleHidden(key string) EventFilter {
	key = strings.TrimSpace(key)
	if key == "" {
		return f
	}
	if f.Hides(key) {
		kept := make([]string, 0, len(f.Hidden))
		for _, h := range f.Hidden {
			if h != key {
				kept = append(kept, h)
			}
		}
		f.Hidden = kept
		return f
	}
	f.Hidden = append(append([]string(nil), f.Hidden...), key)
	return f
}

// WithType returns a copy with Type set (page is chosen by EventsURL).
func (f EventFilter) WithType(typ string) EventFilter {
	f.Type = typ
	return f
}

// WithSource returns a copy with Source set.
func (f EventFilter) WithSource(source string) EventFilter {
	f.Source = source
	return f
}

// WithoutSearch drops only the search text.
func (f EventFilter) WithoutSearch() EventFilter {
	f.Search = ""
	return f
}

// WithoutType drops only the type filter.
func (f EventFilter) WithoutType() EventFilter {
	f.Type = ""
	return f
}

// WithoutSource drops only the source filter.
func (f EventFilter) WithoutSource() EventFilter {
	f.Source = ""
	return f
}

// WithoutSeverity drops only the severity filter.
func (f EventFilter) WithoutSeverity() EventFilter {
	f.Severity = ""
	return f
}

// WithoutStatus drops only the status filter.
func (f EventFilter) WithoutStatus() EventFilter {
	f.Status = ""
	return f
}

// ClearFiltersURL is the Clear control: drop every filter dimension and
// return to page 1, but keep the current view (Group). Collapse state is
// dropped so a leftover hide list does not come back with a later view.
func (f EventFilter) ClearFiltersURL() string {
	return EventsURL(EventFilter{Group: f.Group}, 1)
}

// EventFilterChip is one active filter dimension with a URL that drops
// only that dimension (page 1, other fields and the view kept).
type EventFilterChip struct {
	Label, Value, RemoveURL string
}

// Chips returns dismissable chips for the active filter dimensions.
func (f EventFilter) Chips() []EventFilterChip {
	var chips []EventFilterChip
	if s := strings.TrimSpace(f.Search); s != "" {
		chips = append(chips, EventFilterChip{Label: "Search", Value: s, RemoveURL: EventsURL(f.WithoutSearch(), 1)})
	}
	if f.Type != "" {
		chips = append(chips, EventFilterChip{Label: "Type", Value: f.Type, RemoveURL: EventsURL(f.WithoutType(), 1)})
	}
	if f.Source != "" {
		chips = append(chips, EventFilterChip{Label: "Source", Value: f.Source, RemoveURL: EventsURL(f.WithoutSource(), 1)})
	}
	if f.Severity != "" {
		chips = append(chips, EventFilterChip{Label: "Severity", Value: f.Severity, RemoveURL: EventsURL(f.WithoutSeverity(), 1)})
	}
	if f.Status != "" {
		chips = append(chips, EventFilterChip{Label: "Status", Value: f.Status, RemoveURL: EventsURL(f.WithoutStatus(), 1)})
	}
	return chips
}

// EnsureFilterOption appends value to list (sorted) when it is missing,
// so a shareable URL can still show the selected control value.
func EnsureFilterOption(list []string, value string) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return list
	}
	for _, s := range list {
		if s == value {
			return list
		}
	}
	list = append(append([]string(nil), list...), value)
	sort.Strings(list)
	return list
}

// EventSeverities returns the selectable severity filter values.
func EventSeverities() []string {
	return []string{"info", "warning", "error", "critical"}
}

// EventStatuses returns the selectable status filter values.
func EventStatuses() []string {
	return []string{"unread", "read", "archived"}
}

// EventPageLink is one entry in the numbered pagination control.
// Ellipsis entries collapse a gap between page numbers and have no URL.
type EventPageLink struct {
	Number   int
	URL      string
	Current  bool
	Ellipsis bool
}

// EventsPageData is the full events list page model.
type EventsPageData struct {
	CSRFToken string
	Rows      []EventRow
	Filter    EventFilter
	Types     []string
	Sources   []string
	// GroupCounts is the filtered-window count per group key when the
	// list is grouped. Missing keys fall back to the current page count.
	GroupCounts map[string]int64
	Page        int
	PageSize    int
	TotalPages  int
	Total       int64
	PrevURL     string // empty on the first page
	NextURL     string // empty on the last page
	Pages       []EventPageLink
}

// ShowingRange describes the visible slice within the filtered total.
func (d EventsPageData) ShowingRange() string {
	if d.Total == 0 || len(d.Rows) == 0 {
		return "No events"
	}
	size := d.PageSize
	if size <= 0 {
		size = len(d.Rows)
	}
	page := d.Page
	if page < 1 {
		page = 1
	}
	start := (page-1)*size + 1
	end := start + len(d.Rows) - 1
	totalPages := d.TotalPages
	if totalPages < 1 {
		totalPages = 1
	}
	return fmt.Sprintf("Showing %d-%d of %d events · Page %d of %d", start, end, d.Total, page, totalPages)
}

// EventsURL builds the events list URL for a filter at a page.
// Page 1 and empty filter fields are omitted from the query string.
func EventsURL(f EventFilter, page int) string {
	q := url.Values{}
	if s := strings.TrimSpace(f.Search); s != "" {
		q.Set("q", s)
	}
	if f.Type != "" {
		q.Set("type", f.Type)
	}
	if f.Source != "" {
		q.Set("source", f.Source)
	}
	if f.Severity != "" {
		q.Set("severity", f.Severity)
	}
	if f.Status != "" {
		q.Set("status", f.Status)
	}
	if g := NormalizeEventGroup(f.Group); g != "" {
		q.Set("group", g)
		if hide := f.HiddenQuery(); hide != "" {
			q.Set("hide", hide)
		}
	}
	if page > 1 {
		q.Set("page", strconv.Itoa(page))
	}
	if len(q) == 0 {
		return "/app/events"
	}
	return "/app/events?" + q.Encode()
}

// EventPageLinks returns numbered pagination links for a filter,
// collapsing pages far from the current one into ellipsis entries.
func EventPageLinks(f EventFilter, page, totalPages int) []EventPageLink {
	if totalPages <= 1 {
		return nil
	}
	var links []EventPageLink
	prev := 0
	for n := 1; n <= totalPages; n++ {
		if n != 1 && n != totalPages && (n < page-1 || n > page+1) {
			continue
		}
		if prev != 0 && n-prev > 1 {
			links = append(links, EventPageLink{Ellipsis: true})
		}
		links = append(links, EventPageLink{Number: n, URL: EventsURL(f, n), Current: n == page})
		prev = n
	}
	return links
}

// EventGroup is one presentation group on a grouped Events list.
type EventGroup struct {
	Key       string
	Label     string
	Count     int64
	Hidden    bool
	ToggleURL string
	Rows      []EventRow
}

// EventGroups folds the current page of rows into source or type groups.
// Group order is first-seen on this page (already newest-first). Events
// are not merged or deduplicated. Counts prefer the filtered window.
func (d EventsPageData) EventGroups() []EventGroup {
	if d.Filter.Group == "" {
		return nil
	}
	index := map[string]int{}
	var groups []EventGroup
	for _, r := range d.Rows {
		key := r.Type
		label := r.Type
		if d.Filter.Group == "source" {
			key = r.Source
			label = SourceDisplayName(r.Source)
		}
		if i, ok := index[key]; ok {
			groups[i].Rows = append(groups[i].Rows, r)
			continue
		}
		index[key] = len(groups)
		count := int64(0)
		if d.GroupCounts != nil {
			count = d.GroupCounts[key]
		}
		groups = append(groups, EventGroup{
			Key:       key,
			Label:     label,
			Count:     count,
			Hidden:    d.Filter.Hides(key),
			ToggleURL: EventsURL(d.Filter.ToggleHidden(key), d.Page),
			Rows:      []EventRow{r},
		})
	}
	for i := range groups {
		if groups[i].Count == 0 {
			groups[i].Count = int64(len(groups[i].Rows))
		}
	}
	return groups
}

// EventDetailData is the single-event page model.
type EventDetailData struct {
	CSRFToken string
	ID        string
	Title     string
	Type      string
	Severity  string
	Source    string
	Icon      string
	// UpstreamURL is a payload-derived http(s) link to the upstream
	// object, or empty when the event has no usable link.
	UpstreamURL string
	RawEventID  string
	// Payload is the RawEvent payload, pretty-printed for display;
	// empty when the RawEvent no longer exists.
	Payload    string
	OccurredAt time.Time
}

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

// RunSummary aggregates recorded pipeline runs for display.
type RunSummary struct {
	Total      int
	Successful int
	Failed     int
	Stopped    int
	Suppressed int
}

// PipelineRow is one pipeline summary row.
type PipelineRow struct {
	Name            string
	Enabled         bool
	TriggerType     string
	TriggerSeverity string
	Steps           int
	Runs            int
	FailedRuns      int
	StoppedRuns     int
	SuppressedRuns  int
	LastRunAt       *time.Time
	LastRunStatus   pipeline.RunStatus
}

// PipelinesPageData is the pipelines page model.
type PipelinesPageData struct {
	CSRFToken      string
	Rows           []PipelineRow
	TotalPipelines int
	DLQDepth       int64
	Summary        RunSummary
}

// PipelineStepView is one editable step in the pipeline editor. ConfigJSON
// is the step's original config, pretty-printed; known fields are also
// decoded into the typed fields for visual editing.
type PipelineStepView struct {
	Name             string
	Action           pipeline.ActionKind
	NotifyTitle      string
	NotifyBody       string
	NotifyChannel    string
	HTTPURL          string
	HTTPMethod       string
	HTTPHeaders      string
	HTTPBody         string
	SetName          string
	SetValue         string
	ConditionWhen    string
	ConditionOnFalse string
	ConditionGoto    string
	ConditionReason  string
	StopReason       string
	ConfigJSON       string
}

// PipelineEditorData is the pipeline editor page model.
type PipelineEditorData struct {
	CSRFToken       string
	Name            string
	Enabled         bool
	TriggerType     string
	TriggerSeverity string
	CooldownEnabled bool
	CooldownSeconds int
	RetryEnabled    bool
	RetryAttempts   int
	Steps           []PipelineStepView
	DefinitionJSON  string
	RecentEvents    []PipelineTryEvent
}

// PipelineTryEvent is one recent RawEvent the editor can try against.
type PipelineTryEvent struct {
	EventID    string
	RawEventID string
	Title      string
	Type       string
	Source     string
	OccurredAt time.Time
}

// PipelineRunRow is one recorded pipeline run.
type PipelineRunRow struct {
	ID         string
	Pipeline   string
	RawEventID string
	EventID    string // Event detail id when the Event is still retained
	Status     pipeline.RunStatus
	Error      string
	CreatedAt  time.Time
	FinishedAt *time.Time
}

// PipelineRunsPageData is the pipeline run-history page model.
type PipelineRunsPageData struct {
	CSRFToken  string
	Name       string
	Status     pipeline.RunStatus // optional list filter; empty means all
	Rows       []PipelineRunRow
	Summary    RunSummary
	NextCursor string // absolute URL for hx-get; empty when no more pages
	HasMore    bool
}

// PipelineRunsRowsData is the HTMX fragment for additional run rows.
type PipelineRunsRowsData struct {
	Name       string
	Rows       []PipelineRunRow
	NextCursor string
	HasMore    bool
}

// PipelineDLQRow is one pipeline failure from the Redis DLQ stream.
type PipelineDLQRow struct {
	ID         string
	Pipeline   string
	RawEventID string
	EventID    string // Event detail id when the Event is still retained
	Error      string
	Time       time.Time
}

// PipelineDLQPageData is the pipeline dead-letters page model.
type PipelineDLQPageData struct {
	CSRFToken     string
	Depth         int64
	Matched       int64
	MatchedCapped bool
	Pipeline      string
	MaxLen        int
	TTL           string
	Rows          []PipelineDLQRow
	NextCursor    string
	HasMore       bool
}

// PipelineDLQCountHint describes how many dead letters are waiting,
// including an optional pipeline filter.
func PipelineDLQCountHint(d PipelineDLQPageData) string {
	switch {
	case d.Pipeline != "" && d.MatchedCapped:
		return fmt.Sprintf("Showing %d of %d+ matching %s (%d waiting in total).", len(d.Rows), d.Matched, d.Pipeline, d.Depth)
	case d.Pipeline != "":
		return fmt.Sprintf("Showing %d of %d matching %s (%d waiting in total).", len(d.Rows), d.Matched, d.Pipeline, d.Depth)
	case d.Depth <= 0:
		return "No dead letters waiting."
	default:
		return fmt.Sprintf("Showing %d of %d waiting.", len(d.Rows), d.Depth)
	}
}

// SummarizeDLQError returns a short, single-line error for the DLQ table.
// The original string is left intact on the row for the title tooltip.
func SummarizeDLQError(err string) string {
	s := strings.TrimSpace(err)
	if s == "" {
		return ""
	}
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 140 {
		return s[:137] + "..."
	}
	return s
}

// PipelineDLQRetentionLabel describes the configured stream caps for the page.
func PipelineDLQRetentionLabel(maxLen int, ttl string) string {
	parts := make([]string, 0, 2)
	switch {
	case maxLen > 0:
		parts = append(parts, "at most "+strconv.Itoa(maxLen)+" messages")
	default:
		parts = append(parts, "no message-count cap")
	}
	switch {
	case ttl == "" || ttl == "0":
		parts = append(parts, "no age cap")
	default:
		parts = append(parts, ttl+" of age")
	}
	return "The stream is trimmed to " + strings.Join(parts, " and ") + ". Set retention.pipeline_dlq_maxlen or retention.pipeline_dlq_ttl to 0 to disable a limit."
}

// PipelineDLQRowsData is the HTMX fragment for additional DLQ rows.
type PipelineDLQRowsData struct {
	Pipeline   string
	Rows       []PipelineDLQRow
	NextCursor string
	HasMore    bool
}

// NotificationRow is one in-app notification.
type NotificationRow struct {
	ID        string
	Title     string
	Body      string
	Read      bool
	CreatedAt time.Time
}

// NotifyChannelRow is a delivery channel shown on the notifications page.
type NotifyChannelRow struct {
	ID          string
	Name        string
	Kind        string
	Summary     string
	ConfigJSON  string
	Enabled     bool
	HasPassword bool
}

// IntAttr formats an int for an HTML attribute value.
func IntAttr(n int) string {
	return strconv.Itoa(n)
}

// Int64Attr renders an int64 for an HTML attribute.
func Int64Attr(n int64) string {
	return strconv.FormatInt(n, 10)
}

// BoolAttr renders a bool for an HTML attribute.
func BoolAttr(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

// PipelineCooldownSecondsAttr is the editor window value; 60 is the
// default shown when a pipeline has no stored window yet.
func PipelineCooldownSecondsAttr(seconds int) string {
	if seconds < 1 {
		return "60"
	}
	return strconv.Itoa(seconds)
}

// PipelineRetryAttemptsAttr is the editor attempts value; 3 is the
// default shown when a pipeline has no stored override yet.
func PipelineRetryAttemptsAttr(attempts int) string {
	if attempts < 1 {
		return "3"
	}
	return strconv.Itoa(attempts)
}

// AuditPageData is the Audit log page model.
type AuditPageData struct {
	CSRFToken     string
	Action        string
	Result        string
	Rows          []AuditRow
	NextCursorAt  string
	NextCursorID  string
	HasMore       bool
	RetentionDays int
}

// AuditRowsData is the HTMX fragment for older audit rows.
type AuditRowsData struct {
	Action       string
	Result       string
	Rows         []AuditRow
	NextCursorAt string
	NextCursorID string
	HasMore      bool
}

// AuditRow is one security audit event.
type AuditRow struct {
	ID         string
	At         time.Time
	ActorID    string
	Action     string
	TargetType string
	TargetID   string
	TargetName string
	Result     string
	IP         string
	UserAgent  string
	Context    map[string]any
}

// AuditActions is the filter list of recorded actions.
func AuditActions() []string {
	return []string{
		"login",
		"totp.verify",
		"totp.setup",
		"token.create",
		"token.update",
		"token.delete",
		"pipeline.create",
		"pipeline.update",
		"pipeline.delete",
		"pipeline.enable",
		"pipeline.disable",
		"channel.create",
		"channel.update",
		"channel.delete",
	}
}

// AuditResults is the result filter list.
func AuditResults() []string {
	return []string{"success", "failure"}
}

// TargetLabel is a compact type/name or type/id for the table.
func (r AuditRow) TargetLabel() string {
	name := r.TargetName
	if name == "" {
		name = r.TargetID
	}
	if r.TargetType == "" {
		return name
	}
	if name == "" {
		return r.TargetType
	}
	return r.TargetType + " " + name
}

// ContextLabel is a short, non-secret summary of context.
func (r AuditRow) ContextLabel() string {
	if len(r.Context) == 0 {
		return ""
	}
	parts := make([]string, 0, 3)
	for _, key := range []string{"method", "reason", "kind"} {
		if v, ok := r.Context[key]; ok && v != nil {
			s := strings.TrimSpace(fmt.Sprint(v))
			if s != "" {
				parts = append(parts, key+"="+s)
			}
		}
	}
	return strings.Join(parts, " ")
}

// AuditRowsURL is the HTMX load-more endpoint with filters and cursor.
func AuditRowsURL(action, result, cursorAt, cursorID string) string {
	q := url.Values{}
	if action != "" {
		q.Set("action", action)
	}
	if result != "" {
		q.Set("result", result)
	}
	if cursorAt != "" {
		q.Set("cursor_time", cursorAt)
	}
	if cursorID != "" {
		q.Set("cursor_id", cursorID)
	}
	u := "/app/audit/rows"
	if enc := q.Encode(); enc != "" {
		u += "?" + enc
	}
	return u
}

// NotifySettingsView is the delivery-rules form on the notifications page.
type NotifySettingsView struct {
	QuietEnabled   bool
	QuietStart     string
	QuietEnd       string
	Timezone       string
	StormEnabled   bool
	StormWindowSec int
	StormMax       int
	HeldCount      int
}

// DeliveryRulesStatus is the terse collapsed-row summary for Delivery rules.
func DeliveryRulesStatus(s NotifySettingsView) string {
	quiet := "Quiet hours off"
	if s.QuietEnabled {
		quiet = "Quiet hours on"
	}
	storm := "Storm off"
	if s.StormEnabled {
		storm = "Storm on"
	}
	if s.HeldCount > 0 {
		return fmt.Sprintf("%s · %s · %d held", quiet, storm, s.HeldCount)
	}
	return quiet + " · " + storm
}

// NotificationsPageData is the notifications page model.
type NotificationsPageData struct {
	CSRFToken   string
	Channels    []NotifyChannelRow
	Rows        []NotificationRow
	UnreadCount int
	Settings    NotifySettingsView
}

// NotifyKindLabel is a short display label for a channel kind.
func NotifyKindLabel(kind string) string {
	switch kind {
	case "inapp":
		return "In-app"
	case "webhook":
		return "Webhook"
	case "ntfy":
		return "ntfy"
	case "email":
		return "Email"
	default:
		return kind
	}
}

// HealthErrorRow is one recent error-log entry shown on the health page.
type HealthErrorRow struct {
	Time    time.Time
	Message string
	Caller  string
}

// HealthPageData is the health page model.
type HealthPageData struct {
	CSRFToken     string
	OutboxDepth   int64
	DLQDepth      int64
	RawEvents     int64
	Events        int64
	RecentErrors  []HealthErrorRow
	GeneratedAt   time.Time
	PostgresUp    *bool
	RedisStreamUp *bool
}

// Attention reports whether the Health header should show a quiet
// attention cue (dead letters or recent errors). A non-zero outbox
// depth is queued work, not by itself a problem.
func (d HealthPageData) Attention() bool {
	if d.DLQDepth > 0 || len(d.RecentErrors) > 0 {
		return true
	}
	if d.PostgresUp != nil && !*d.PostgresUp {
		return true
	}
	if d.RedisStreamUp != nil && !*d.RedisStreamUp {
		return true
	}
	return false
}

// TokenRow is safe API token metadata for display.
type TokenRow struct {
	ID             string
	Name           string
	Note           string
	Scope          string
	AllowedSources []string
	CreatedAt      time.Time
	LastUsedAt     *time.Time
}

// TokenScopeIsRead reports whether the token is a read-only scoped token.
func TokenScopeIsRead(scope string) bool {
	s := strings.ToLower(strings.TrimSpace(scope))
	return s == "read" || s == "read-only" || s == "readonly"
}

// TokenScopeValue is the stored scope value (ingest or read).
func TokenScopeValue(scope string) string {
	if TokenScopeIsRead(scope) {
		return "read"
	}
	return "ingest"
}

// TokenScopeLabel is the short Tokens table and form label for a scope.
func TokenScopeLabel(scope string) string {
	if TokenScopeIsRead(scope) {
		return "Read-only"
	}
	return "Ingest"
}

// TokenSourcesLabel is the compact allowlist display for the Tokens table.
func TokenSourcesLabel(sources []string) string {
	if len(sources) == 0 {
		return "All sources"
	}
	return strings.Join(sources, ", ")
}

// TokenSourcesAttr serializes an allowlist for a data attribute (no secret).
func TokenSourcesAttr(sources []string) string {
	return strings.Join(sources, "\n")
}

// AuthPageData is the auth page model.
type AuthPageData struct {
	CSRFToken string
	Tokens    []TokenRow
}

// GitHubConnectionData is the GitHub OAuth connection model shown on
// the Apps page and returned by the OAuth status API. Login, Name, and
// ProfileURL are public identity only; tokens are never included.
type GitHubConnectionData struct {
	Enabled       bool
	Linked        bool
	Login         string
	Name          string
	ProfileURL    string
	LinkedAt      time.Time
	IdentityError string
}

// AppCategory is one category filter of the Apps page.
type AppCategory struct {
	Key   string
	Label string
}

// AppCard is one entry of the Apps catalog: a built-in connector, the
// GitHub connection, or an exporter registered through ingest.
type AppCard struct {
	Key         string
	Name        string
	Description string
	Category    string
	Source      string
	Kind        string
	Connected   bool
	StatusLabel string
	StatusClass string
	Detail      string
	DetailLabel string
	DetailAt    time.Time
	Error       string
	EventsURL   string
	Setup       string
	SetupNote   string
	GitHub      GitHubConnectionData
}

// SearchText is the lowercase text the Apps page filter matches
// against: display name, catalog key, and description.
func (c AppCard) SearchText() string {
	return strings.ToLower(c.Name + " " + c.Key + " " + c.Description)
}

// AppsPageData is the Apps catalog page model.
type AppsPageData struct {
	CSRFToken      string
	ConnectedCount int
	TokenCount     int
	Categories     []AppCategory
	Connected      []AppCard
	Available      []AppCard
}

// SafeGitHubProfileURL returns u only when it is an https GitHub profile URL.
func SafeGitHubProfileURL(u string) string {
	if strings.HasPrefix(u, "https://github.com/") || strings.HasPrefix(u, "https://www.github.com/") {
		return u
	}
	return ""
}

// EventRowClass returns a CSS class for unread vs read rows.
func EventRowClass(status string) string {
	if status == "unread" {
		return "event-row is-unread"
	}
	return "event-row is-read"
}

// SeverityClass returns the badge CSS class for a severity level.
func SeverityClass(severity string) string {
	switch severity {
	case "warning":
		return "badge badge-warning"
	case "error":
		return "badge badge-error"
	case "critical":
		return "badge badge-critical"
	default:
		return "badge badge-info"
	}
}

// FormatOccurred formats an event timestamp for list display.
func FormatOccurred(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04 UTC")
}

// FormatDateTime formats a timestamp with seconds for detail display.
func FormatDateTime(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04:05 UTC")
}

// FormatDateTimeMinutes formats a timestamp as YYYY-MM-DD HH:mm in UTC.
// The browser rewrites visible values to the local timezone and omits
// the zone label; the zone belongs in the column header instead.
func FormatDateTimeMinutes(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04")
}

// FormatMonthDay formats a UTC date as MM-DD for chart axis ticks.
func FormatMonthDay(t time.Time) string {
	return t.UTC().Format("01-02")
}

// FormatMonthDayTime formats a UTC timestamp as MM-DD HH:mm for compact
// list cells. The browser rewrites it locally; the full year and zone
// stay in the hover title.
func FormatMonthDayTime(t time.Time) string {
	return t.UTC().Format("01-02 15:04")
}

// FormatDateTimeAttr formats a timestamp for a <time datetime> attribute.
func FormatDateTimeAttr(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

// EmptyPipelineStepView returns the blank step used by the editor's
// add-step template.
func EmptyPipelineStepView() PipelineStepView {
	return PipelineStepView{Action: pipeline.ActionNotify, HTTPMethod: "POST", ConditionOnFalse: string(pipeline.OnFalseStop), ConfigJSON: "{}"}
}

// PipelineActionKinds returns the closed set for the editor action select.
func PipelineActionKinds() []pipeline.ActionKind {
	return pipeline.ActionKinds()
}

// PipelineConditionOnFalseOptions returns legal condition on_false values.
func PipelineConditionOnFalseOptions() []string {
	return []string{
		string(pipeline.OnFalseStop),
		string(pipeline.OnFalseFail),
		string(pipeline.OnFalseSkipNext),
		string(pipeline.OnFalseGoto),
	}
}

// PipelineConditionOnFalseValue returns the selected on_false value,
// defaulting to stop when the step has not set one.
func PipelineConditionOnFalseValue(current string) string {
	if current == "" {
		return string(pipeline.OnFalseStop)
	}
	return current
}

// PipelineConditionWhenPlaceholder is the editor hint for a boolean template.
func PipelineConditionWhenPlaceholder() string {
	return "{{ eq .payload.status \"down\" }}"
}

// PipelineSetVarExample is a short example of a set variable expression.
func PipelineSetVarExample() string {
	return "{{ .vars.free }}"
}

// PipelineActionLetter returns the one-letter badge for a step action.
func PipelineActionLetter(action pipeline.ActionKind) string {
	switch action {
	case pipeline.ActionHTTPRequest:
		return "H"
	case pipeline.ActionSet:
		return "V"
	case pipeline.ActionCondition:
		return "C"
	case pipeline.ActionStop:
		return "X"
	default:
		return "N"
	}
}

// PipelineVariable is one preset template expression offered by the
// editor's variable picker.
type PipelineVariable struct {
	Expression  string
	Label       string
	Description string
}

// PipelineVariableGroup is a titled group of preset template expressions.
type PipelineVariableGroup struct {
	Title     string
	Variables []PipelineVariable
}

// PipelineTemplateVariables returns the preset expressions the editor can
// insert. Every expression must render against the pipeline engine's
// template data (title/type/source, payload map, raw_event struct);
// pkg/pipeline tests render each of them.
func PipelineTemplateVariables() []PipelineVariableGroup {
	return []PipelineVariableGroup{
		{
			Title: "Event",
			Variables: []PipelineVariable{
				{Expression: "{{ .title }}", Label: "Title", Description: "Event title from the RawEvent"},
				{Expression: "{{ .type }}", Label: "Type", Description: "RawEvent type, e.g. docker.health"},
				{Expression: "{{ .source }}", Label: "Source", Description: "Ingest source of the RawEvent"},
				{Expression: "{{ .raw_event.ID }}", Label: "RawEvent ID", Description: "Unique id of the RawEvent"},
				{Expression: "{{ .raw_event.ExternalID }}", Label: "External ID", Description: "Source-side id of the RawEvent"},
				{Expression: "{{ .icon }}", Label: "Icon", Description: "Display icon resolved from the RawEvent source"},
				{Expression: "{{ .raw_event.OccurredAt }}", Label: "Occurred at", Description: "When the event occurred (time value)"},
			},
		},
		{
			Title: "Payload",
			Variables: []PipelineVariable{
				{Expression: "{{ .payload.field }}", Label: "Payload field", Description: "Rename field to a key in the event payload"},
			},
		},
		{
			Title: "Variables",
			Variables: []PipelineVariable{
				{Expression: "{{ .vars.name }}", Label: "Set variable", Description: "Value stored by a previous set step; rename name to the variable"},
			},
		},
	}
}

// PipelineEditorURL returns the editor path for a pipeline name.
func PipelineEditorURL(name string) string {
	return "/app/pipelines/" + url.PathEscape(name)
}

// PipelineRunsURL returns the run-history path for a pipeline name.
func PipelineRunsURL(name string) string {
	return PipelineEditorURL(name) + "/runs"
}

// PipelineRunsPageURL is the run-history path with an optional status filter.
func PipelineRunsPageURL(name string, status pipeline.RunStatus) string {
	path := PipelineRunsURL(name)
	if status == "" {
		return path
	}
	q := url.Values{}
	q.Set("status", string(status))
	return path + "?" + q.Encode()
}

// EventURL is the Event detail path.
func EventURL(id string) string {
	if id == "" {
		return ""
	}
	return "/app/events/" + url.PathEscape(id)
}

// PipelineDLQURL returns the pipeline dead-letters page path.
func PipelineDLQURL() string {
	return "/app/pipeline-dlq"
}

// PipelineDLQPageURL is the dead-letters page, optionally filtered by pipeline.
func PipelineDLQPageURL(pipelineName string) string {
	if pipelineName == "" {
		return PipelineDLQURL()
	}
	q := url.Values{}
	q.Set("pipeline", pipelineName)
	return PipelineDLQURL() + "?" + q.Encode()
}

// PipelineDLQRowsURL builds the HTMX load-more URL for older DLQ messages.
func PipelineDLQRowsURL(cursorID, pipelineName string) string {
	q := url.Values{}
	q.Set("cursor", cursorID)
	if pipelineName != "" {
		q.Set("pipeline", pipelineName)
	}
	return PipelineDLQURL() + "/rows?" + q.Encode()
}

// PipelineRunStatusClass returns the badge CSS class for a run status.
func PipelineRunStatusClass(status pipeline.RunStatus) string {
	switch status {
	case pipeline.RunStatusOK:
		return "badge badge-success"
	case pipeline.RunStatusStopped, pipeline.RunStatusSuppressed:
		return "badge badge-muted"
	default:
		return "badge badge-error"
	}
}

// PipelineRunStatusLabel returns the display label for a run status.
// IsFailedRunStatus reports whether a run can be retried from the Runs page.
func IsFailedRunStatus(status pipeline.RunStatus) bool {
	return status == pipeline.RunStatusFailed
}

func PipelineRunStatusLabel(status pipeline.RunStatus) string {
	switch status {
	case pipeline.RunStatusOK:
		return "Success"
	case pipeline.RunStatusStopped:
		return "Stopped"
	case pipeline.RunStatusSuppressed:
		return "Suppressed"
	default:
		return "Failed"
	}
}

// PipelineRunRowsURL builds the HTMX load-more URL for older runs.
func PipelineRunRowsURL(name string, cursorTime time.Time, cursorID string, status pipeline.RunStatus) string {
	q := url.Values{}
	q.Set("cursor_time", cursorTime.UTC().Format(time.RFC3339Nano))
	q.Set("cursor_id", cursorID)
	if status != "" {
		q.Set("status", string(status))
	}
	return PipelineRunsURL(name) + "/rows?" + q.Encode()
}

// NextCursorFromRunRows returns the load-more URL from the last row when a full page was returned.
func NextCursorFromRunRows(name string, rows []PipelineRunRow, pageLimit int, status pipeline.RunStatus) (next string, hasMore bool) {
	if len(rows) == 0 || len(rows) < pageLimit {
		return "", false
	}
	last := rows[len(rows)-1]
	return PipelineRunRowsURL(name, last.CreatedAt, last.ID, status), true
}

func formatOptionalTime(t *time.Time, format func(time.Time) string) string {
	if t == nil {
		return "Never"
	}
	return format(*t)
}

// FormatLastRun formats an optional last-run timestamp.
func FormatLastRun(t *time.Time) string {
	return formatOptionalTime(t, FormatOccurred)
}

// FormatLastUsed formats an optional last-used timestamp.
func FormatLastUsed(t *time.Time) string {
	return formatOptionalTime(t, FormatDateTime)
}
