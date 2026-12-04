// Package event owns RawEvent writes, Event projection, and the type catalog.
package event

import (
	"encoding/json"
	"time"
)

// Severity is a catalog/Event severity level.
type Severity string

const (
	SeverityInfo     Severity = "info"
	SeverityWarning  Severity = "warning"
	SeverityError    Severity = "error"
	SeverityCritical Severity = "critical"
)

// RawEvent is an immutable ingested fact.
type RawEvent struct {
	ID         string          `json:"id"`
	Source     string          `json:"source"`
	ExternalID string          `json:"external_id"`
	Type       string          `json:"type"`
	Payload    json.RawMessage `json:"payload"`
	Title      string          `json:"title,omitempty"`
	OccurredAt time.Time       `json:"occurred_at"`
	ReceivedAt time.Time       `json:"received_at"`
}

// EventStatus is the UI lifecycle of an Event.
type EventStatus string

const (
	EventStatusUnread   EventStatus = "unread"
	EventStatusRead     EventStatus = "read"
	EventStatusArchived EventStatus = "archived"
)

// Event is the 1:1 UI projection of a RawEvent.
type Event struct {
	ID          string      `json:"id"`
	RawEventID  string      `json:"raw_event_id"`
	Type        string      `json:"type"`
	Source      string      `json:"source"`
	Icon        string      `json:"icon"` // resolved from Source; not stored
	Title       string      `json:"title"`
	Severity    Severity    `json:"severity"`
	Status      EventStatus `json:"status"`
	UpstreamURL string      `json:"upstream_url,omitempty"`
	OccurredAt  time.Time   `json:"occurred_at"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
}

// IngestItem is one record accepted by the ingest API.
type IngestItem struct {
	Source     string          `json:"source"`
	ExternalID string          `json:"external_id"`
	Type       string          `json:"type"`
	Payload    json.RawMessage `json:"payload"`
	Title      string          `json:"title,omitempty"`
	OccurredAt *time.Time      `json:"occurred_at,omitempty"`
}

// TypeCatalogEntry maps an event type to display defaults.
type TypeCatalogEntry struct {
	Type          string
	TitleTemplate string
	Severity      Severity
}
