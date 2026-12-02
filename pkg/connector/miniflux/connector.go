// Package miniflux polls the Miniflux API for newly created entries.
package miniflux

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

// TypeEntryCreated is the event type for a new Miniflux entry.
const TypeEntryCreated = "miniflux.entry.created"

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = 5 * time.Minute

// Connector polls Miniflux entries by ascending entry id.
type Connector struct {
	client   *client
	interval time.Duration
	backfill time.Duration
}

// New constructs a Miniflux connector from its config section.
func New(cfg config.MinifluxConfig) (*Connector, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("miniflux: endpoint is required")
	}
	if cfg.APIKey == "" {
		return nil, errors.New("miniflux: api_key is required")
	}
	return &Connector{
		client:   newClient(cfg.Endpoint, cfg.APIKey),
		interval: cfg.IntervalDuration(DefaultInterval),
		backfill: cfg.BackfillDuration(),
	}, nil
}

// Name returns the connector name.
func (*Connector) Name() string { return "miniflux" }

// Interval returns the poll interval.
func (c *Connector) Interval() time.Duration { return c.interval }

// CatalogEntries returns the Miniflux event types.
func (*Connector) CatalogEntries() []event.TypeCatalogEntry {
	return []event.TypeCatalogEntry{
		{Type: TypeEntryCreated, Icon: "miniflux", Severity: event.SeverityInfo},
	}
}

type cursor struct {
	LastID      int64 `json:"last_id"`
	Initialized bool  `json:"initialized"`
}

// Poll implements connector.Connector.
func (c *Connector) Poll(ctx context.Context, raw json.RawMessage) (connector.Result, error) {
	var cur cursor
	if err := connector.DecodeCursor(raw, &cur); err != nil {
		return connector.Result{}, err
	}
	now := time.Now().UTC()
	if !cur.Initialized {
		return c.baseline(ctx, now)
	}
	entries, err := c.client.fetchAfter(ctx, cur.LastID)
	if err != nil {
		return connector.Result{}, err
	}
	items := make([]event.IngestItem, 0, len(entries))
	for _, e := range entries {
		items = append(items, entryToItem(e, now))
		if e.ID > cur.LastID {
			cur.LastID = e.ID
		}
	}
	next, err := connector.EncodeCursor(cur)
	if err != nil {
		return connector.Result{}, err
	}
	return connector.Result{Items: items, NextCursor: next}, nil
}

func (c *Connector) baseline(ctx context.Context, now time.Time) (connector.Result, error) {
	latest, err := c.client.latestID(ctx)
	if err != nil {
		return connector.Result{}, err
	}
	cur := cursor{LastID: latest, Initialized: true}
	next, err := connector.EncodeCursor(cur)
	if err != nil {
		return connector.Result{}, err
	}
	if c.backfill <= 0 {
		// First contact only establishes the baseline; history is not replayed.
		return connector.Result{NextCursor: next}, nil
	}
	entries, err := c.client.fetchAfter(ctx, 0)
	if err != nil {
		return connector.Result{}, err
	}
	cutoff := now.Add(-c.backfill)
	items := make([]event.IngestItem, 0, len(entries))
	for _, e := range entries {
		if e.PublishedAt.Before(cutoff) {
			continue
		}
		items = append(items, entryToItem(e, now))
	}
	return connector.Result{Items: items, NextCursor: next}, nil
}
