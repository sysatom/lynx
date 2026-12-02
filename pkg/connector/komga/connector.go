// Package komga polls Komga for newly added books and series.
package komga

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

// TypeBookCreated is emitted when a book appears in Komga after the cursor.
const TypeBookCreated = "komga.book.created"

// TypeSeriesCreated is emitted when a series appears in Komga after the cursor.
const TypeSeriesCreated = "komga.series.created"

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = 5 * time.Minute

// Connector polls Komga for newly added books and series.
type Connector struct {
	client   *client
	interval time.Duration
	backfill time.Duration
}

// New constructs a Komga connector from its config section.
func New(cfg config.KomgaConfig) (*Connector, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("komga: endpoint is required")
	}
	if cfg.APIKey == "" {
		return nil, errors.New("komga: api_key is required")
	}
	return &Connector{
		client:   newClient(cfg.Endpoint, cfg.APIKey),
		interval: cfg.IntervalDuration(DefaultInterval),
		backfill: cfg.BackfillDuration(),
	}, nil
}

// Name returns the connector name.
func (*Connector) Name() string { return "komga" }

// Interval returns the poll interval.
func (c *Connector) Interval() time.Duration { return c.interval }

// CatalogEntries returns the Komga event types.
func (*Connector) CatalogEntries() []event.TypeCatalogEntry {
	return []event.TypeCatalogEntry{
		{Type: TypeBookCreated, Severity: event.SeverityInfo},
		{Type: TypeSeriesCreated, Severity: event.SeverityInfo},
	}
}

// Poll implements connector.Connector.
func (c *Connector) Poll(ctx context.Context, raw json.RawMessage) (connector.Result, error) {
	return connector.PollTimeRecords(ctx, raw, c.backfill, c.fetchRecent, c.fetchSince)
}

func (c *Connector) fetchRecent(ctx context.Context) ([]connector.TimeRecord, error) {
	return c.fetchSince(ctx, time.Time{})
}

func (c *Connector) fetchSince(ctx context.Context, since time.Time) ([]connector.TimeRecord, error) {
	books, err := c.client.listBooks(ctx, since)
	if err != nil {
		return nil, err
	}
	series, err := c.client.listSeries(ctx, since)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	records := make([]connector.TimeRecord, 0, len(books)+len(series))
	for _, b := range books {
		if b.ID == "" {
			continue
		}
		item := bookToItem(b, now)
		records = append(records, connector.TimeRecord{
			Key:        "book:" + b.ID,
			OccurredAt: *item.OccurredAt,
			Item:       item,
		})
	}
	for _, s := range series {
		if s.ID == "" {
			continue
		}
		item := seriesToItem(s, now)
		records = append(records, connector.TimeRecord{
			Key:        "series:" + s.ID,
			OccurredAt: *item.OccurredAt,
			Item:       item,
		})
	}
	return records, nil
}
