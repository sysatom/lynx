// Package shiori polls the Shiori API for newly created bookmarks.
package shiori

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

// TypeBookmarkCreated is the event type for a new Shiori bookmark.
const TypeBookmarkCreated = "shiori.bookmark.created"

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = 5 * time.Minute

// Connector polls Shiori bookmarks by ascending bookmark id.
type Connector struct {
	client   *client
	interval time.Duration
	backfill time.Duration
}

// New constructs a Shiori connector from its config section.
func New(cfg config.ShioriConfig) (*Connector, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("shiori: endpoint is required")
	}
	if cfg.Username == "" {
		return nil, errors.New("shiori: username is required")
	}
	if cfg.Password == "" {
		return nil, errors.New("shiori: password is required")
	}
	return &Connector{
		client:   newClient(cfg.Endpoint, cfg.Username, cfg.Password),
		interval: cfg.IntervalDuration(DefaultInterval),
		backfill: cfg.BackfillDuration(),
	}, nil
}

// Name returns the connector name.
func (*Connector) Name() string { return "shiori" }

// Interval returns the poll interval.
func (c *Connector) Interval() time.Duration { return c.interval }

// CatalogEntries returns the Shiori event types.
func (*Connector) CatalogEntries() []event.TypeCatalogEntry {
	return []event.TypeCatalogEntry{
		{Type: TypeBookmarkCreated, Icon: "shiori", Severity: event.SeverityInfo},
	}
}

// Poll implements connector.Connector.
func (c *Connector) Poll(ctx context.Context, raw json.RawMessage) (connector.Result, error) {
	return connector.PollIDRecords(ctx, raw, c.backfill, c.fetchAfter, c.client.latestID)
}

func (c *Connector) fetchAfter(ctx context.Context, afterID int64) ([]connector.IDRecord, error) {
	bookmarks, err := c.client.fetchAfter(ctx, afterID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	out := make([]connector.IDRecord, 0, len(bookmarks))
	for _, b := range bookmarks {
		out = append(out, connector.IDRecord{ID: b.ID, Item: bookmarkToItem(b, now)})
	}
	return out, nil
}
