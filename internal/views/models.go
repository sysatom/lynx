// Package views renders HTMX-friendly HTML via templ.
package views

import (
	"net/url"
	"time"
)

// EventRow is a list row for the events table.
type EventRow struct {
	ID, Icon, Title, Type, Severity, Status string
	OccurredAt                              time.Time
}

// EventsPageData is the full events list page model.
type EventsPageData struct {
	CSRFToken  string
	Rows       []EventRow
	NextCursor string // absolute URL for hx-get; empty when no more pages
	HasMore    bool
}

// EventsRowsData is the HTMX fragment for additional rows.
type EventsRowsData struct {
	Rows       []EventRow
	NextCursor string
	HasMore    bool
}

// EventDetailData is the single-event page model.
type EventDetailData struct {
	CSRFToken  string
	ID         string
	Title      string
	Type       string
	Severity   string
	Icon       string
	RawEventID string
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

// StatsPageData is the stats page model.
type StatsPageData struct {
	CSRFToken string
	Rows      []StatRow
}

// PipelineRow is one pipeline summary row.
type PipelineRow struct {
	Name        string
	Enabled     bool
	TriggerType string
	Steps       int
}

// PipelinesPageData is the pipelines page model.
type PipelinesPageData struct {
	CSRFToken string
	Rows      []PipelineRow
}

// NotificationRow is one in-app notification.
type NotificationRow struct {
	Title     string
	Body      string
	Read      bool
	CreatedAt time.Time
}

// NotificationsPageData is the notifications page model.
type NotificationsPageData struct {
	CSRFToken string
	Rows      []NotificationRow
}

// HealthPageData is the health page model.
type HealthPageData struct {
	CSRFToken   string
	OutboxDepth int64
	RawEvents   int64
	Events      int64
}

// TokenRow is safe API token metadata for display.
type TokenRow struct {
	ID         string
	Name       string
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

// AuthPageData is the auth page model.
type AuthPageData struct {
	CSRFToken string
	Tokens    []TokenRow
}

// OAuthPageData is the GitHub OAuth page model.
type OAuthPageData struct {
	CSRFToken string
	Enabled   bool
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

// EventsRowsURL builds the HTMX load-more URL for the given cursor.
func EventsRowsURL(cursorTime time.Time, cursorID string) string {
	q := url.Values{}
	q.Set("cursor_time", cursorTime.UTC().Format(time.RFC3339Nano))
	q.Set("cursor_id", cursorID)
	return "/app/events/rows?" + q.Encode()
}

// NextCursorFromRows returns the load-more URL from the last row when a full page was returned.
func NextCursorFromRows(rows []EventRow, pageLimit int) (next string, hasMore bool) {
	if len(rows) == 0 || len(rows) < pageLimit {
		return "", false
	}
	last := rows[len(rows)-1]
	return EventsRowsURL(last.OccurredAt, last.ID), true
}

// FormatOccurred formats an event timestamp for list display.
func FormatOccurred(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04 UTC")
}

// FormatDateTime formats a timestamp with seconds for detail display.
func FormatDateTime(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04:05 UTC")
}

// FormatDateTimeAttr formats a timestamp for a <time datetime> attribute.
func FormatDateTimeAttr(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

// FormatLastUsed formats an optional last-used timestamp.
func FormatLastUsed(t *time.Time) string {
	if t == nil {
		return "Never"
	}
	return FormatDateTime(*t)
}
