// Package fireflyiii polls the Firefly III API for newly created
// transactions.
package fireflyiii

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

// TypeTransactionCreated is the event type for a new Firefly III transaction.
const TypeTransactionCreated = "fireflyiii.transaction.created"

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = 5 * time.Minute

// Connector polls Firefly III transactions by ascending transaction id.
type Connector struct {
	client   *client
	interval time.Duration
	backfill time.Duration
}

// New constructs a Firefly III connector from its config section.
func New(cfg config.FireflyIIIConfig) (*Connector, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("fireflyiii: endpoint is required")
	}
	if cfg.Token == "" {
		return nil, errors.New("fireflyiii: token is required")
	}
	return &Connector{
		client:   newClient(cfg.Endpoint, cfg.Token),
		interval: cfg.IntervalDuration(DefaultInterval),
		backfill: cfg.BackfillDuration(),
	}, nil
}

// Name returns the connector name.
func (*Connector) Name() string { return "fireflyiii" }

// Interval returns the poll interval.
func (c *Connector) Interval() time.Duration { return c.interval }

// CatalogEntries returns the Firefly III event types.
func (*Connector) CatalogEntries() []event.TypeCatalogEntry {
	return []event.TypeCatalogEntry{
		{Type: TypeTransactionCreated, Icon: "fireflyiii", Severity: event.SeverityInfo},
	}
}

// Poll implements connector.Connector.
func (c *Connector) Poll(ctx context.Context, raw json.RawMessage) (connector.Result, error) {
	return connector.PollIDRecords(ctx, raw, c.backfill, c.fetchAfter, c.client.latestID)
}

func (c *Connector) fetchAfter(ctx context.Context, afterID int64) ([]connector.IDRecord, error) {
	records, err := c.client.fetchAfter(ctx, afterID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	out := make([]connector.IDRecord, 0, len(records))
	for _, r := range records {
		out = append(out, connector.IDRecord{ID: r.ID, Item: transactionToItem(r, now)})
	}
	return out, nil
}
