// Package connector defines the built-in polling connector framework.
//
// A Connector pulls one vendor API on an interval and maps what it
// finds to event.IngestItem values. The framework (Runner) owns
// scheduling, persistence of the vendor-owned cursor, and writing via
// the event service; a connector owns its HTTP client, auth, cursor
// semantics, and normalization.
package connector

import (
	"context"
	"encoding/json"
	"time"

	"github.com/sysatom/lynx/pkg/event"
)

// Connector is one vendor integration driven by Runner.
type Connector interface {
	// Name is the stable connector and RawEvent.Source name.
	Name() string
	// Interval is the delay between polls.
	Interval() time.Duration
	// CatalogEntries contributes this connector's event types.
	CatalogEntries() []event.TypeCatalogEntry
	// Poll fetches new facts since cursor. cursor is the opaque value
	// the connector returned as Result.NextCursor on the previous
	// successful poll, or nil before the first poll. Returning a nil
	// NextCursor keeps the previous cursor.
	Poll(ctx context.Context, cursor json.RawMessage) (Result, error)
}

// Result is one poll outcome.
type Result struct {
	Items      []event.IngestItem
	NextCursor json.RawMessage
}

// State is the persisted polling state of one connector.
type State struct {
	Name                string
	Cursor              json.RawMessage
	LastPollAt          time.Time
	LastSuccessAt       time.Time
	LastError           string
	ConsecutiveFailures int
	UpdatedAt           time.Time
}

// StateStore persists connector state. Implemented by internal/store.
type StateStore interface {
	// LoadConnectorState returns the zero State when none was saved.
	LoadConnectorState(ctx context.Context, name string) (State, error)
	// SaveConnectorCursor records a successful poll and its cursor.
	SaveConnectorCursor(ctx context.Context, name string, cursor json.RawMessage, at time.Time) error
	// RecordConnectorFailure records a failed poll without touching the cursor.
	RecordConnectorFailure(ctx context.Context, name string, errMsg string, at time.Time) error
}

// EventWriter writes ingested facts. Satisfied by event.Service.
type EventWriter interface {
	WriteRawEventBatch(ctx context.Context, items []event.IngestItem) ([]event.WriteResult, error)
}
