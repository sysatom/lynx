// Package nocodb polls the NocoDB API for newly created records in
// the configured table.
package nocodb

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

// TypeRecordCreated is the event type for a new NocoDB record.
const TypeRecordCreated = "nocodb.record.created"

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = 5 * time.Minute

// Connector polls NocoDB records by creation time.
type Connector struct {
	client   *client
	interval time.Duration
	backfill time.Duration
}

// New constructs a NocoDB connector from its config section.
func New(cfg config.NocoDBConfig) (*Connector, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("nocodb: endpoint is required")
	}
	if cfg.Token == "" {
		return nil, errors.New("nocodb: token is required")
	}
	if cfg.TableID == "" {
		return nil, errors.New("nocodb: table_id is required")
	}
	return &Connector{
		client:   newClient(cfg.Endpoint, cfg.Token, cfg.TableID, cfg.ViewID),
		interval: cfg.IntervalDuration(DefaultInterval),
		backfill: cfg.BackfillDuration(),
	}, nil
}

// Name returns the connector name.
func (*Connector) Name() string { return "nocodb" }

// Interval returns the poll interval.
func (c *Connector) Interval() time.Duration { return c.interval }

// CatalogEntries returns the NocoDB event types.
func (*Connector) CatalogEntries() []event.TypeCatalogEntry {
	return []event.TypeCatalogEntry{
		{Type: TypeRecordCreated, Icon: "nocodb", Severity: event.SeverityInfo},
	}
}

// Poll implements connector.Connector. The baseline pages through
// the whole table (newest first), so the silent baseline covers
// every existing record however large the table is; later polls
// reuse the same listing (a nil fetchSince) and the watermark
// filters it.
func (c *Connector) Poll(ctx context.Context, raw json.RawMessage) (connector.Result, error) {
	return connector.PollTimeRecords(ctx, raw, c.backfill, c.fetchAll, nil)
}

func (c *Connector) fetchAll(ctx context.Context) ([]connector.TimeRecord, error) {
	records, err := c.client.fetchAll(ctx)
	if err != nil {
		return nil, err
	}
	return toTimeRecords(records, c.client.tableID), nil
}

func toTimeRecords(records []record, tableID string) []connector.TimeRecord {
	now := time.Now().UTC()
	out := make([]connector.TimeRecord, 0, len(records))
	for _, r := range records {
		out = append(out, connector.TimeRecord{Key: r.ID, OccurredAt: r.CreatedAt, Item: recordToItem(r, tableID, now)})
	}
	return out
}
