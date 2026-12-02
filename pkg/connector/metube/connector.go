// Package metube polls MeTube download history for finished and failed jobs.
package metube

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

// TypeDownloadFinished is emitted when a MeTube history item is finished.
const TypeDownloadFinished = "metube.download.finished"

// TypeDownloadFailed is emitted when a MeTube history item has failed.
const TypeDownloadFailed = "metube.download.failed"

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = time.Minute

// Connector polls MeTube's download history.
type Connector struct {
	client   *client
	interval time.Duration
	backfill time.Duration
}

// New constructs a MeTube connector from its config section.
func New(cfg config.MeTubeConfig) (*Connector, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("metube: endpoint is required")
	}
	return &Connector{
		client:   newClient(cfg.Endpoint, cfg.Username, cfg.Password),
		interval: cfg.IntervalDuration(DefaultInterval),
		backfill: cfg.BackfillDuration(),
	}, nil
}

// Name returns the connector name.
func (*Connector) Name() string { return "metube" }

// Interval returns the poll interval.
func (c *Connector) Interval() time.Duration { return c.interval }

// CatalogEntries returns the MeTube event types.
func (*Connector) CatalogEntries() []event.TypeCatalogEntry {
	return []event.TypeCatalogEntry{
		{Type: TypeDownloadFinished, Severity: event.SeverityInfo},
		{Type: TypeDownloadFailed, Severity: event.SeverityWarning},
	}
}

// Poll implements connector.Connector. Queue and pending items are
// ignored; only completed history rows in `done` become events.
func (c *Connector) Poll(ctx context.Context, raw json.RawMessage) (connector.Result, error) {
	return connector.PollTimeRecords(ctx, raw, c.backfill, c.fetchDone, nil)
}

func (c *Connector) fetchDone(ctx context.Context) ([]connector.TimeRecord, error) {
	items, err := c.client.history(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	var records []connector.TimeRecord
	for _, it := range items {
		if it.ID == "" || it.EventType == "" {
			continue
		}
		item := downloadToItem(it, now)
		records = append(records, connector.TimeRecord{
			Key:        it.Key,
			OccurredAt: *item.OccurredAt,
			Item:       item,
		})
	}
	return records, nil
}
