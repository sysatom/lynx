// Package pipeline matches RawEvent types to lean action steps.
package pipeline

import "encoding/json"

// ActionKind is the closed set of pipeline actions.
type ActionKind string

const (
	ActionNotify      ActionKind = "notify"
	ActionHTTPRequest ActionKind = "http_request"
)

// RunStatus is the recorded outcome of one pipeline run.
type RunStatus string

const (
	// RunStatusOK records a run whose steps all succeeded.
	RunStatusOK RunStatus = "ok"
	// RunStatusFailed records a run whose steps failed.
	RunStatusFailed RunStatus = "failed"
)

// Definition is a stored pipeline.
type Definition struct {
	Name    string  `json:"name"`
	Enabled bool    `json:"enabled"`
	Trigger Trigger `json:"trigger"`
	Steps   []Step  `json:"steps"`
}

// Trigger selects RawEvent types.
type Trigger struct {
	Type string `json:"type"` // RawEvent.type
}

// Step is one lean action.
type Step struct {
	Name   string          `json:"name"`
	Action ActionKind      `json:"action"` // notify | http_request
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
