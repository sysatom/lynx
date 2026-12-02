// Package memos polls the Memos API for newly created memos.
package memos

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"time"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

// TypeMemoCreated is the event type for a new memo.
const TypeMemoCreated = "memos.memo.created"

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = 5 * time.Minute

// Connector polls Memos for new memos.
type Connector struct {
	client   *client
	interval time.Duration
	backfill time.Duration
}

// New constructs a Memos connector from its config section.
func New(cfg config.MemosConfig) (*Connector, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("memos: endpoint is required")
	}
	if cfg.Token == "" {
		return nil, errors.New("memos: token is required")
	}
	return &Connector{
		client:   newClient(cfg.Endpoint, cfg.Token),
		interval: cfg.IntervalDuration(DefaultInterval),
		backfill: cfg.BackfillDuration(),
	}, nil
}

// Name returns the connector name.
func (*Connector) Name() string { return "memos" }

// Interval returns the poll interval.
func (c *Connector) Interval() time.Duration { return c.interval }

// CatalogEntries returns the Memos event types.
func (*Connector) CatalogEntries() []event.TypeCatalogEntry {
	return []event.TypeCatalogEntry{
		{Type: TypeMemoCreated, Icon: "memos", Severity: event.SeverityInfo},
	}
}

// cursor is a createTime watermark. LastNames holds every memo name
// already seen at LastCreateTime, so several memos sharing one
// timestamp cannot be re-emitted on every poll.
type cursor struct {
	Initialized    bool      `json:"initialized"`
	LastCreateTime time.Time `json:"last_create_time"`
	LastNames      []string  `json:"last_names"`
}

// Poll implements connector.Connector.
func (c *Connector) Poll(ctx context.Context, raw json.RawMessage) (connector.Result, error) {
	var cur cursor
	if err := connector.DecodeCursor(raw, &cur); err != nil {
		return connector.Result{}, err
	}
	now := time.Now().UTC()
	if !cur.Initialized {
		return c.baseline(ctx, now)
	}
	memos, err := c.client.fetchUntil(ctx, cur.LastCreateTime)
	if err != nil {
		return connector.Result{}, err
	}
	orig := cur
	var items []event.IngestItem
	for _, m := range memos {
		if isNew(m, orig) {
			items = append(items, memoToItem(m, now))
		}
		cur = advance(cur, m)
	}
	sortByOccurred(items)
	next, err := connector.EncodeCursor(cur)
	if err != nil {
		return connector.Result{}, err
	}
	return connector.Result{Items: items, NextCursor: next}, nil
}

func (c *Connector) baseline(ctx context.Context, now time.Time) (connector.Result, error) {
	var memos []memo
	var err error
	if c.backfill > 0 {
		memos, err = c.client.fetchUntil(ctx, now.Add(-c.backfill))
	} else {
		memos, _, err = c.client.fetchPage(ctx, "")
	}
	if err != nil {
		return connector.Result{}, err
	}
	cur := cursor{Initialized: true}
	for _, m := range memos {
		cur = advance(cur, m)
	}
	next, err := connector.EncodeCursor(cur)
	if err != nil {
		return connector.Result{}, err
	}
	if c.backfill <= 0 {
		// First contact only establishes the baseline; history is not replayed.
		return connector.Result{NextCursor: next}, nil
	}
	cutoff := now.Add(-c.backfill)
	var items []event.IngestItem
	for _, m := range memos {
		if !m.CreateTime.Before(cutoff) {
			items = append(items, memoToItem(m, now))
		}
	}
	sortByOccurred(items)
	return connector.Result{Items: items, NextCursor: next}, nil
}

func sortByOccurred(items []event.IngestItem) {
	sort.Slice(items, func(i, j int) bool {
		return items[i].OccurredAt.Before(*items[j].OccurredAt)
	})
}

func isNew(m memo, cur cursor) bool {
	if m.CreateTime.After(cur.LastCreateTime) {
		return true
	}
	if !m.CreateTime.Equal(cur.LastCreateTime) || m.Name == "" {
		return false
	}
	return !slices.Contains(cur.LastNames, m.Name)
}

func advance(cur cursor, m memo) cursor {
	switch {
	case m.CreateTime.After(cur.LastCreateTime):
		cur.LastCreateTime = m.CreateTime
		cur.LastNames = []string{m.Name}
	case m.CreateTime.Equal(cur.LastCreateTime):
		if m.Name != "" && !slices.Contains(cur.LastNames, m.Name) {
			cur.LastNames = append(cur.LastNames, m.Name)
		}
	}
	return cur
}
