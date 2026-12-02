// Package karakeep polls the Karakeep API for newly created bookmarks.
package karakeep

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

// TypeBookmarkCreated is the event type for a new Karakeep bookmark.
const TypeBookmarkCreated = "karakeep.bookmark.created"

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = 5 * time.Minute

// Connector polls Karakeep bookmarks by creation time.
type Connector struct {
	client   *client
	interval time.Duration
	backfill time.Duration
}

// New constructs a Karakeep connector from its config section.
func New(cfg config.KarakeepConfig) (*Connector, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("karakeep: endpoint is required")
	}
	if cfg.APIKey == "" {
		return nil, errors.New("karakeep: api_key is required")
	}
	return &Connector{
		client:   newClient(cfg.Endpoint, cfg.APIKey),
		interval: cfg.IntervalDuration(DefaultInterval),
		backfill: cfg.BackfillDuration(),
	}, nil
}

// Name returns the connector name.
func (*Connector) Name() string { return "karakeep" }

// Interval returns the poll interval.
func (c *Connector) Interval() time.Duration { return c.interval }

// CatalogEntries returns the Karakeep event types.
func (*Connector) CatalogEntries() []event.TypeCatalogEntry {
	return []event.TypeCatalogEntry{
		{Type: TypeBookmarkCreated, Icon: "karakeep", Severity: event.SeverityInfo},
	}
}

// Poll implements connector.Connector.
func (c *Connector) Poll(ctx context.Context, raw json.RawMessage) (connector.Result, error) {
	return connector.PollTimeRecords(ctx, raw, c.backfill, c.fetchBaseline, c.fetchSince)
}

func (c *Connector) fetchBaseline(ctx context.Context) ([]connector.TimeRecord, error) {
	bookmarks, err := c.client.fetchBaseline(ctx)
	if err != nil {
		return nil, err
	}
	return toTimeRecords(bookmarks), nil
}

func (c *Connector) fetchSince(ctx context.Context, since time.Time) ([]connector.TimeRecord, error) {
	bookmarks, err := c.client.fetchSince(ctx, since)
	if err != nil {
		return nil, err
	}
	return toTimeRecords(bookmarks), nil
}

func toTimeRecords(bookmarks []bookmark) []connector.TimeRecord {
	now := time.Now().UTC()
	out := make([]connector.TimeRecord, 0, len(bookmarks))
	for _, b := range bookmarks {
		out = append(out, connector.TimeRecord{Key: b.ID, OccurredAt: b.CreatedAt, Item: bookmarkToItem(b, now)})
	}
	return out
}
