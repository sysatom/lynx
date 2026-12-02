// Package views renders HTMX-friendly HTML via templ.
package views

import (
	"net/url"
	"time"

	"github.com/sysatom/lynx/pkg/pipeline"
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

// RunSummary aggregates recorded pipeline runs for display.
type RunSummary struct {
	Total      int
	Successful int
	Failed     int
}

// PipelineRow is one pipeline summary row.
type PipelineRow struct {
	Name          string
	Enabled       bool
	TriggerType   string
	Steps         int
	Runs          int
	FailedRuns    int
	LastRunAt     *time.Time
	LastRunStatus pipeline.RunStatus
}

// PipelinesPageData is the pipelines page model.
type PipelinesPageData struct {
	CSRFToken      string
	Rows           []PipelineRow
	TotalPipelines int
	Summary        RunSummary
}

// PipelineStepView is one editable step in the pipeline editor. ConfigJSON
// is the step's original config, pretty-printed; known fields are also
// decoded into the notify / http_request fields for visual editing.
type PipelineStepView struct {
	Name          string
	Action        pipeline.ActionKind
	NotifyTitle   string
	NotifyBody    string
	NotifyChannel string
	HTTPURL       string
	HTTPMethod    string
	HTTPHeaders   string
	HTTPBody      string
	ConfigJSON    string
}

// PipelineEditorData is the pipeline editor page model.
type PipelineEditorData struct {
	CSRFToken      string
	Name           string
	Enabled        bool
	TriggerType    string
	Steps          []PipelineStepView
	DefinitionJSON string
}

// PipelineRunRow is one recorded pipeline run.
type PipelineRunRow struct {
	ID         string
	RawEventID string
	Status     pipeline.RunStatus
	Error      string
	CreatedAt  time.Time
	FinishedAt *time.Time
}

// PipelineRunsPageData is the pipeline run-history page model.
type PipelineRunsPageData struct {
	CSRFToken  string
	Name       string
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

// HealthErrorRow is one recent error-log entry shown on the health page.
type HealthErrorRow struct {
	Time    time.Time
	Message string
	Caller  string
}

// HealthPageData is the health page model.
type HealthPageData struct {
	CSRFToken    string
	OutboxDepth  int64
	RawEvents    int64
	Events       int64
	RecentErrors []HealthErrorRow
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

// EmptyPipelineStepView returns the blank step used by the editor's
// add-step template.
func EmptyPipelineStepView() PipelineStepView {
	return PipelineStepView{Action: pipeline.ActionNotify, HTTPMethod: "POST", ConfigJSON: "{}"}
}

// PipelineActionLetter returns the one-letter badge for a step action.
func PipelineActionLetter(action pipeline.ActionKind) string {
	if action == pipeline.ActionHTTPRequest {
		return "H"
	}
	return "N"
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
				{Expression: "{{ .raw_event.Icon }}", Label: "Icon", Description: "Icon carried by the RawEvent"},
				{Expression: "{{ .raw_event.OccurredAt }}", Label: "Occurred at", Description: "When the event occurred (time value)"},
			},
		},
		{
			Title: "Payload",
			Variables: []PipelineVariable{
				{Expression: "{{ .payload.field }}", Label: "Payload field", Description: "Rename field to a key in the event payload"},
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

// PipelineRunStatusClass returns the badge CSS class for a run status.
func PipelineRunStatusClass(status pipeline.RunStatus) string {
	if status == pipeline.RunStatusOK {
		return "badge badge-success"
	}
	return "badge badge-error"
}

// PipelineRunStatusLabel returns the display label for a run status.
func PipelineRunStatusLabel(status pipeline.RunStatus) string {
	if status == pipeline.RunStatusOK {
		return "Success"
	}
	return "Failed"
}

// PipelineRunRowsURL builds the HTMX load-more URL for older runs.
func PipelineRunRowsURL(name string, cursorTime time.Time, cursorID string) string {
	q := url.Values{}
	q.Set("cursor_time", cursorTime.UTC().Format(time.RFC3339Nano))
	q.Set("cursor_id", cursorID)
	return PipelineRunsURL(name) + "/rows?" + q.Encode()
}

// NextCursorFromRunRows returns the load-more URL from the last row when a full page was returned.
func NextCursorFromRunRows(name string, rows []PipelineRunRow, pageLimit int) (next string, hasMore bool) {
	if len(rows) == 0 || len(rows) < pageLimit {
		return "", false
	}
	last := rows[len(rows)-1]
	return PipelineRunRowsURL(name, last.CreatedAt, last.ID), true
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
