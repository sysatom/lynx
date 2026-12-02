// Package navidrome polls Navidrome for recently added albums.
package navidrome

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

// TypeAlbumAdded is emitted when a Navidrome album appears in the
// OpenSubsonic newest-album list after the cursor.
const TypeAlbumAdded = "navidrome.album.added"

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = 5 * time.Minute

// Connector polls Navidrome for recently added albums.
type Connector struct {
	client   *client
	interval time.Duration
	backfill time.Duration
}

// New constructs a Navidrome connector from its config section.
func New(cfg config.NavidromeConfig) (*Connector, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("navidrome: endpoint is required")
	}
	if cfg.Username == "" {
		return nil, errors.New("navidrome: username is required")
	}
	if cfg.APIKey == "" && cfg.Password == "" {
		return nil, errors.New("navidrome: api_key or password is required")
	}
	return &Connector{
		client:   newClient(cfg.Endpoint, cfg.Username, cfg.APIKey, cfg.Password),
		interval: cfg.IntervalDuration(DefaultInterval),
		backfill: cfg.BackfillDuration(),
	}, nil
}

// Name returns the connector name.
func (*Connector) Name() string { return "navidrome" }

// Interval returns the poll interval.
func (c *Connector) Interval() time.Duration { return c.interval }

// CatalogEntries returns the Navidrome event types.
func (*Connector) CatalogEntries() []event.TypeCatalogEntry {
	return []event.TypeCatalogEntry{
		{Type: TypeAlbumAdded, Severity: event.SeverityInfo},
	}
}

// Poll implements connector.Connector.
func (c *Connector) Poll(ctx context.Context, raw json.RawMessage) (connector.Result, error) {
	return connector.PollTimeRecords(ctx, raw, c.backfill, c.fetchNewest, nil)
}

func (c *Connector) fetchNewest(ctx context.Context) ([]connector.TimeRecord, error) {
	albums, err := c.client.newestAlbums(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	var records []connector.TimeRecord
	for _, a := range albums {
		if a.ID == "" {
			continue
		}
		item := albumToItem(a, now)
		records = append(records, connector.TimeRecord{
			Key:        a.ID,
			OccurredAt: *item.OccurredAt,
			Item:       item,
		})
	}
	return records, nil
}
