// Package wakapi polls the Wakapi API for completed daily coding
// summaries. Heartbeats are not events; the derived fact is one
// summary per finished day.
package wakapi

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

// TypeDaySummarized is the event type for a finished Wakapi day.
const TypeDaySummarized = "wakapi.day.summarized"

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = time.Hour

const dateLayout = "2006-01-02"

// Connector emits one summary event per completed day.
type Connector struct {
	client   *client
	interval time.Duration
	backfill time.Duration
}

// New constructs a Wakapi connector from its config section.
func New(cfg config.WakapiConfig) (*Connector, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("wakapi: endpoint is required")
	}
	if cfg.APIKey == "" {
		return nil, errors.New("wakapi: api_key is required")
	}
	return &Connector{
		client:   newClient(cfg.Endpoint, cfg.APIKey),
		interval: cfg.IntervalDuration(DefaultInterval),
		backfill: cfg.BackfillDuration(),
	}, nil
}

// Name returns the connector name.
func (*Connector) Name() string { return "wakapi" }

// Interval returns the poll interval.
func (c *Connector) Interval() time.Duration { return c.interval }

// CatalogEntries returns the Wakapi event types.
func (*Connector) CatalogEntries() []event.TypeCatalogEntry {
	return []event.TypeCatalogEntry{
		{Type: TypeDaySummarized, Icon: "wakapi", Severity: event.SeverityInfo},
	}
}

type cursor struct {
	Initialized bool   `json:"initialized"`
	Through     string `json:"through"`
}

// Poll implements connector.Connector. The cursor is the last day
// summarized (inclusive); each poll summarizes every finished day
// after it, so downtime is caught up day by day.
func (c *Connector) Poll(ctx context.Context, raw json.RawMessage) (connector.Result, error) {
	var cur cursor
	if err := connector.DecodeCursor(raw, &cur); err != nil {
		return connector.Result{}, err
	}
	now := time.Now().UTC()
	yesterday := now.AddDate(0, 0, -1).Truncate(24 * time.Hour)
	if !cur.Initialized {
		return c.baseline(ctx, yesterday, now)
	}
	through, err := time.Parse(dateLayout, cur.Through)
	if err != nil {
		return connector.Result{}, errors.New("wakapi: invalid cursor date")
	}
	if !through.Before(yesterday) {
		next, err := connector.EncodeCursor(cur)
		if err != nil {
			return connector.Result{}, err
		}
		return connector.Result{NextCursor: next}, nil
	}
	items, err := c.summarizeRange(ctx, through.AddDate(0, 0, 1), yesterday)
	if err != nil {
		return connector.Result{}, err
	}
	cur.Through = yesterday.Format(dateLayout)
	next, err := connector.EncodeCursor(cur)
	if err != nil {
		return connector.Result{}, err
	}
	return connector.Result{Items: items, NextCursor: next}, nil
}

func (c *Connector) baseline(ctx context.Context, yesterday, now time.Time) (connector.Result, error) {
	cur := cursor{Initialized: true, Through: yesterday.Format(dateLayout)}
	next, err := connector.EncodeCursor(cur)
	if err != nil {
		return connector.Result{}, err
	}
	if c.backfill <= 0 {
		// First contact only establishes the baseline; history is not replayed.
		return connector.Result{NextCursor: next}, nil
	}
	start := now.Add(-c.backfill).Truncate(24 * time.Hour)
	items, err := c.summarizeRange(ctx, start, yesterday)
	if err != nil {
		return connector.Result{}, err
	}
	return connector.Result{Items: items, NextCursor: next}, nil
}

// summarizeRange emits one item per day in [start, end] that has
// recorded coding time; empty days advance silently.
func (c *Connector) summarizeRange(ctx context.Context, start, end time.Time) ([]event.IngestItem, error) {
	var items []event.IngestItem
	for day := start; !day.After(end); day = day.AddDate(0, 0, 1) {
		s, err := c.client.fetchSummary(ctx, day.Format(dateLayout))
		if err != nil {
			return nil, err
		}
		if s.TotalSeconds <= 0 {
			continue
		}
		items = append(items, summaryToItem(s, day))
	}
	return items, nil
}
