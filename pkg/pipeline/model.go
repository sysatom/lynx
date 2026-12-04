// Package pipeline matches RawEvent types to lean action steps.
package pipeline

import "encoding/json"

// ActionKind is the closed set of pipeline actions.
type ActionKind string

const (
	ActionNotify      ActionKind = "notify"
	ActionHTTPRequest ActionKind = "http_request"
	ActionSet         ActionKind = "set"
	ActionCondition   ActionKind = "condition"
	ActionStop        ActionKind = "stop"
)

// OnFalse is how a condition step proceeds when its expression is false.
type OnFalse string

const (
	// OnFalseStop ends the run as stopped; later steps do not run.
	OnFalseStop OnFalse = "stop"
	// OnFalseFail fails the run (and can be published to the DLQ).
	OnFalseFail OnFalse = "fail"
	// OnFalseSkipNext skips the immediately following step, then continues.
	OnFalseSkipNext OnFalse = "skip_next"
	// OnFalseGoto jumps forward to a later named step.
	OnFalseGoto OnFalse = "goto"
)

// RunStatus is the recorded outcome of one pipeline run.
type RunStatus string

const (
	// RunStatusOK records a run whose steps all completed.
	RunStatusOK RunStatus = "ok"
	// RunStatusStopped records a run that ended on a stop or a false
	// condition configured to stop. It is not a failure and is not a DLQ
	// event; the reason is stored on the run record.
	RunStatusStopped RunStatus = "stopped"
	// RunStatusFailed records a run whose steps failed.
	RunStatusFailed RunStatus = "failed"
	// RunStatusSuppressed records a matching trigger that was not
	// executed because the pipeline cooldown window was still open.
	// It is not a failure, not a stopped run, and is not a DLQ event.
	RunStatusSuppressed RunStatus = "suppressed"
)

// ActionKinds returns the closed set in editor and documentation order.
func ActionKinds() []ActionKind {
	return []ActionKind{
		ActionNotify,
		ActionHTTPRequest,
		ActionSet,
		ActionCondition,
		ActionStop,
	}
}

// KnownAction reports whether action is in the closed set.
func KnownAction(action ActionKind) bool {
	switch action {
	case ActionNotify, ActionHTTPRequest, ActionSet, ActionCondition, ActionStop:
		return true
	default:
		return false
	}
}

// Definition is a stored pipeline.
type Definition struct {
	Name    string         `json:"name"`
	Enabled bool           `json:"enabled"`
	Trigger Trigger        `json:"trigger"`
	Steps   []Step         `json:"steps"`
	Retry   *RetryOverride `json:"retry,omitempty"`
}

// Trigger selects RawEvents by type and optional severity, and may
// debounce repeated matches of the same type and source.
type Trigger struct {
	Type            string `json:"type"`                       // RawEvent.type; empty matches every type
	Severity        string `json:"severity,omitempty"`         // Event severity from the type catalog; empty matches every severity
	CooldownEnabled bool   `json:"cooldown_enabled,omitempty"` // when true, only one trigger per type+source may run inside CooldownSeconds
	CooldownSeconds int    `json:"cooldown_seconds,omitempty"` // window length in seconds; required when CooldownEnabled is true
}

// Step is one lean action.
type Step struct {
	Name   string          `json:"name"`
	Action ActionKind      `json:"action"`
	Config json.RawMessage `json:"config"`
}

// NotifyConfig configures the notify action.
type NotifyConfig struct {
	Title   string `json:"title"`
	Body    string `json:"body"`
	Channel string `json:"channel,omitempty"` // optional channel id; empty = in-app
}

// HTTPRequestConfig configures http_request.
type HTTPRequestConfig struct {
	URL     string            `json:"url"`
	Method  string            `json:"method"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body,omitempty"`
}

// SetConfig configures the set action, which assigns a rendered string
// to data.vars under Name.
type SetConfig struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// ConditionConfig configures the condition action. When is a Go
// text/template that must render a recognized boolean (true/false, yes/no,
// 1/0, or empty for false). Unrecognized output fails the run.
// OnFalse defaults to stop when empty.
type ConditionConfig struct {
	When    string  `json:"when"`
	OnFalse OnFalse `json:"on_false,omitempty"`
	Goto    string  `json:"goto,omitempty"`
	Reason  string  `json:"reason,omitempty"`
}

// StopConfig configures the stop action, which ends the run successfully
// as stopped. Reason is an optional template recorded on the run.
type StopConfig struct {
	Reason string `json:"reason,omitempty"`
}
