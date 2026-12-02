// Package n8n polls the n8n public API for terminal workflow executions.
package n8n

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

// TypeExecutionSucceeded is emitted for an n8n execution with status success.
const TypeExecutionSucceeded = "n8n.execution.succeeded"

// TypeExecutionFailed is emitted for an n8n execution with status error or crashed.
const TypeExecutionFailed = "n8n.execution.failed"

// TypeExecutionCanceled is emitted for an n8n execution with status canceled.
const TypeExecutionCanceled = "n8n.execution.canceled"

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = time.Minute

// Connector polls the n8n public API for terminal workflow executions.
type Connector struct {
	client   *client
	interval time.Duration
	backfill time.Duration
}

// New constructs an n8n connector from its config section.
func New(cfg config.N8nConfig) (*Connector, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("n8n: endpoint is required")
	}
	if cfg.APIKey == "" {
		return nil, errors.New("n8n: api_key is required")
	}
	return &Connector{
		client:   newClient(cfg.Endpoint, cfg.APIKey),
		interval: cfg.IntervalDuration(DefaultInterval),
		backfill: cfg.BackfillDuration(),
	}, nil
}

// Name returns the connector name.
func (*Connector) Name() string { return "n8n" }

// Interval returns the poll interval.
func (c *Connector) Interval() time.Duration { return c.interval }

// CatalogEntries returns the n8n event types.
func (*Connector) CatalogEntries() []event.TypeCatalogEntry {
	return []event.TypeCatalogEntry{
		{Type: TypeExecutionSucceeded, Severity: event.SeverityInfo},
		{Type: TypeExecutionFailed, Severity: event.SeverityWarning},
		{Type: TypeExecutionCanceled, Severity: event.SeverityInfo},
	}
}

// Poll implements connector.Connector. Running or waiting executions
// are ignored until they reach a terminal status.
func (c *Connector) Poll(ctx context.Context, raw json.RawMessage) (connector.Result, error) {
	return connector.PollTimeRecords(ctx, raw, c.backfill, c.fetchRecent, c.fetchSince)
}

func (c *Connector) fetchRecent(ctx context.Context) ([]connector.TimeRecord, error) {
	return c.fetchSince(ctx, time.Time{})
}

func (c *Connector) fetchSince(ctx context.Context, since time.Time) ([]connector.TimeRecord, error) {
	execs, err := c.client.listExecutions(ctx, since)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	var records []connector.TimeRecord
	for _, ex := range execs {
		if ex.ID == "" || ex.EventType == "" {
			continue
		}
		item := executionToItem(ex, now)
		records = append(records, connector.TimeRecord{
			Key:        ex.ID,
			OccurredAt: *item.OccurredAt,
			Item:       item,
		})
	}
	return records, nil
}
