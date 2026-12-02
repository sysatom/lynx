// Package kanboard polls the Kanboard JSON-RPC API for newly
// created tasks in the configured project.
package kanboard

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

// TypeTaskCreated is the event type for a new Kanboard task.
const TypeTaskCreated = "kanboard.task.created"

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = 5 * time.Minute

// Connector polls Kanboard tasks by ascending task id.
type Connector struct {
	client   *client
	interval time.Duration
	backfill time.Duration
}

// New constructs a Kanboard connector from its config section.
func New(cfg config.KanboardConfig) (*Connector, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("kanboard: endpoint is required")
	}
	if cfg.Token == "" {
		return nil, errors.New("kanboard: token is required")
	}
	if cfg.ProjectID <= 0 {
		return nil, errors.New("kanboard: project_id is required")
	}
	return &Connector{
		client:   newClient(cfg.Endpoint, cfg.Token, cfg.ProjectID),
		interval: cfg.IntervalDuration(DefaultInterval),
		backfill: cfg.BackfillDuration(),
	}, nil
}

// Name returns the connector name.
func (*Connector) Name() string { return "kanboard" }

// Interval returns the poll interval.
func (c *Connector) Interval() time.Duration { return c.interval }

// CatalogEntries returns the Kanboard event types.
func (*Connector) CatalogEntries() []event.TypeCatalogEntry {
	return []event.TypeCatalogEntry{
		{Type: TypeTaskCreated, Icon: "kanboard", Severity: event.SeverityInfo},
	}
}

// Poll implements connector.Connector.
func (c *Connector) Poll(ctx context.Context, raw json.RawMessage) (connector.Result, error) {
	return connector.PollIDRecords(ctx, raw, c.backfill, c.fetchAfter, c.client.latestID)
}

func (c *Connector) fetchAfter(ctx context.Context, afterID int64) ([]connector.IDRecord, error) {
	tasks, err := c.client.fetchAfter(ctx, afterID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	out := make([]connector.IDRecord, 0, len(tasks))
	for _, t := range tasks {
		out = append(out, connector.IDRecord{ID: t.ID, Item: taskToItem(t, now)})
	}
	return out, nil
}
