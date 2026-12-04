// Package views renders HTMX-friendly HTML via templ.
package views

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sysatom/lynx/pkg/event"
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

func EventURL(id string) string {
	if id == "" {
		return ""
	}
	return "/app/events/" + url.PathEscape(id)
}
