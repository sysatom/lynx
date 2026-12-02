// Package kanboard polls the Kanboard JSON-RPC API for newly
// created tasks and later close or reopen transitions in the
// configured project.
package kanboard

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

// Event types emitted by the Kanboard connector.
const (
	TypeTaskCreated  = "kanboard.task.created"
	TypeTaskClosed   = "kanboard.task.closed"
	TypeTaskReopened = "kanboard.task.reopened"
)

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = 5 * time.Minute

// Connector polls Kanboard tasks. Creations use the ascending-id
// watermark; later close and reopen edges use a per-task state map
// in the same cursor, so an existing last_id cursor keeps working
// after upgrade.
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
		{Type: TypeTaskCreated, Severity: event.SeverityInfo},
		{Type: TypeTaskClosed, Severity: event.SeverityInfo},
		{Type: TypeTaskReopened, Severity: event.SeverityInfo},
	}
}

type cursor struct {
	Initialized bool              `json:"initialized"`
	LastID      int64             `json:"last_id"`
	States      map[string]string `json:"states,omitempty"`
}

// Poll implements connector.Connector.
func (c *Connector) Poll(ctx context.Context, raw json.RawMessage) (connector.Result, error) {
	var cur cursor
	if err := connector.DecodeCursor(raw, &cur); err != nil {
		return connector.Result{}, err
	}
	if cur.States == nil {
		cur.States = map[string]string{}
	}
	tasks, err := c.client.fetchAfter(ctx, 0)
	if err != nil {
		return connector.Result{}, err
	}
	now := time.Now().UTC()
	items := c.applyTasks(&cur, tasks, now)
	next, err := connector.EncodeCursor(cur)
	if err != nil {
		return connector.Result{}, err
	}
	return connector.Result{Items: items, NextCursor: next}, nil
}

func (c *Connector) applyTasks(cur *cursor, tasks []task, now time.Time) []event.IngestItem {
	baseline := !cur.Initialized
	cutoff := now.Add(-c.backfill)
	// Freeze the creation watermark. getAllTasks is not required to
	// return id-ascending order, and a mid-loop last_id bump would
	// hide a lower new id.
	watermark := cur.LastID
	seen := map[string]bool{}
	var items []event.IngestItem
	for _, t := range tasks {
		if t.ID <= 0 {
			continue
		}
		key := strconv.FormatInt(t.ID, 10)
		seen[key] = true
		st := taskState(t)
		_, known := cur.States[key]
		if typ, occurred, ok := c.emitTask(t, cur, known, baseline, cutoff, now, watermark); ok {
			items = append(items, taskToItem(t, typ, occurred))
		}
		cur.States[key] = st
		if t.ID > cur.LastID {
			cur.LastID = t.ID
		}
	}
	for key := range cur.States {
		if !seen[key] {
			delete(cur.States, key)
		}
	}
	cur.Initialized = true
	return items
}

func (c *Connector) emitTask(t task, cur *cursor, known, baseline bool, cutoff, now time.Time, watermark int64) (string, time.Time, bool) {
	st := taskState(t)
	prev := cur.States[strconv.FormatInt(t.ID, 10)]
	switch {
	case baseline:
		if c.backfill > 0 && !occurredCreated(t, now).Before(cutoff) {
			return TypeTaskCreated, occurredCreated(t, now), true
		}
	case t.ID > watermark:
		return TypeTaskCreated, occurredCreated(t, now), true
	case known:
		if typ, ok := taskTransition(prev, st); ok {
			return typ, occurredTransition(t, typ, now), true
		}
	}
	return "", time.Time{}, false
}

func taskState(t task) string {
	if t.Active {
		return "open"
	}
	return "closed"
}

func taskTransition(prev, st string) (string, bool) {
	switch {
	case st == "closed" && prev == "open":
		return TypeTaskClosed, true
	case st == "open" && prev == "closed":
		return TypeTaskReopened, true
	default:
		return "", false
	}
}

func occurredCreated(t task, fallback time.Time) time.Time {
	if !t.DateCreation.IsZero() {
		return t.DateCreation
	}
	return fallback
}

func occurredTransition(t task, typ string, fallback time.Time) time.Time {
	if typ == TypeTaskClosed && !t.DateCompleted.IsZero() {
		return t.DateCompleted
	}
	return fallback
}
