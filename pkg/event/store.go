package event

import (
	"context"
	"time"
)

// RawEventStore persists RawEvent rows.
type RawEventStore interface {
	// InsertRawEvent inserts or returns the existing row on (source, external_id) conflict.
	InsertRawEvent(ctx context.Context, re RawEvent) (stored RawEvent, created bool, err error)
	GetRawEvent(ctx context.Context, id string) (*RawEvent, error)
	CountRawEvents(ctx context.Context) (int64, error)
}

// BatchRawEventStore atomically inserts many RawEvents and matching outbox rows.
type BatchRawEventStore interface {
	RawEventStore
	InsertRawEventBatch(ctx context.Context, events []RawEvent) ([]BatchInsertResult, error)
}

// BatchInsertResult is one row outcome inside a batch transaction.
type BatchInsertResult struct {
	RawEvent RawEvent
	Created  bool
}

// EventStore persists Event projections.
type EventStore interface {
	InsertEvent(ctx context.Context, ev Event) error
	GetEvent(ctx context.Context, id string) (*Event, error)
	GetEventByRawID(ctx context.Context, rawID string) (*Event, error)
	ListEvents(ctx context.Context, q ListEventsQuery) ([]Event, error)
	// CountEventsMatching counts the rows ListEvents would return for the
	// same filters, ignoring Limit and Offset.
	CountEventsMatching(ctx context.Context, q ListEventsQuery) (int64, error)
	// ListEventTypes returns the distinct Event types seen in [since, until],
	// sorted ascending, for filter controls.
	ListEventTypes(ctx context.Context, since, until time.Time) ([]string, error)
	// ListEventSources returns the distinct Event sources seen in [since, until],
	// sorted ascending, for filter controls.
	ListEventSources(ctx context.Context, since, until time.Time) ([]string, error)
	UpdateEventStatus(ctx context.Context, id string, status EventStatus) error
	DeleteEventsOlderThan(ctx context.Context, cutoff time.Time) (int64, error)
	CountEvents(ctx context.Context) (int64, error)
}

// ListEventsQuery is an offset page over Event rows, newest first.
type ListEventsQuery struct {
	Since    time.Time
	Until    time.Time
	Type     string
	Source   string
	Severity Severity
	Status   EventStatus
	// Search matches title or type, case-insensitively.
	Search string
	Offset int
	Limit  int
}

// OutboxPublisher publishes after durable RawEvent write.
// Prefer transactional outbox (PG row) over direct stream publish from the write path.
type OutboxPublisher interface {
	PublishRawEvent(ctx context.Context, re RawEvent) error
}

// StatsStore reads rollup aggregates.
type StatsStore interface {
	UpsertRollup(ctx context.Context, bucket time.Time, eventType string, source string, severity Severity, n int64) error
	ListRollups(ctx context.Context, since, until time.Time) ([]RollupRow, error)
}

// RollupRow is one stats bucket.
type RollupRow struct {
	Bucket   time.Time `json:"bucket"`
	Type     string    `json:"type"`
	Source   string    `json:"source"`
	Severity Severity  `json:"severity"`
	Count    int64     `json:"count"`
}
