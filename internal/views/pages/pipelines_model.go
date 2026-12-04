package pages

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/sysatom/lynx/pkg/pipeline"
)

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
