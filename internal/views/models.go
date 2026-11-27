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

// RowClass returns a CSS class for unread vs read rows.
func RowClass(status string) string {
	if status == "unread" {
		return "font-medium"
	}
	return "opacity-70"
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

// FormatOccurred formats an event timestamp for display.
func FormatOccurred(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}
