// Package trilium polls the Trilium ETAPI for newly created notes.
package trilium

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

// TypeNoteCreated is the event type for a new Trilium note.
const TypeNoteCreated = "trilium.note.created"

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = 5 * time.Minute

// Connector polls Trilium notes by creation time.
type Connector struct {
	client   *client
	interval time.Duration
	backfill time.Duration
}

// New constructs a Trilium connector from its config section.
func New(cfg config.TriliumConfig) (*Connector, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("trilium: endpoint is required")
	}
	if cfg.Token == "" {
		return nil, errors.New("trilium: token is required")
	}
	return &Connector{
		client:   newClient(cfg.Endpoint, cfg.Token),
		interval: cfg.IntervalDuration(DefaultInterval),
		backfill: cfg.BackfillDuration(),
	}, nil
}

// Name returns the connector name.
func (*Connector) Name() string { return "trilium" }

// Interval returns the poll interval.
func (c *Connector) Interval() time.Duration { return c.interval }

// CatalogEntries returns the Trilium event types.
func (*Connector) CatalogEntries() []event.TypeCatalogEntry {
	return []event.TypeCatalogEntry{
		{Type: TypeNoteCreated, Icon: "trilium", Severity: event.SeverityInfo},
	}
}

// Poll implements connector.Connector. ETAPI search has no
// incremental form, so later polls reuse the same full search
// window (a nil fetchSince) and the watermark filters it.
func (c *Connector) Poll(ctx context.Context, raw json.RawMessage) (connector.Result, error) {
	return connector.PollTimeRecords(ctx, raw, c.backfill, c.fetchAll, nil)
}

func (c *Connector) fetchAll(ctx context.Context) ([]connector.TimeRecord, error) {
	notes, err := c.client.fetchAll(ctx)
	if err != nil {
		return nil, err
	}
	return toTimeRecords(notes), nil
}

func toTimeRecords(notes []note) []connector.TimeRecord {
	now := time.Now().UTC()
	out := make([]connector.TimeRecord, 0, len(notes))
	for _, n := range notes {
		out = append(out, connector.TimeRecord{Key: n.ID, OccurredAt: n.CreatedAt, Item: noteToItem(n, now)})
	}
	return out
}
