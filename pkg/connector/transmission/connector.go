// Package transmission polls the Transmission RPC API for torrent
// additions, completions, and removals.
package transmission

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

// Event types emitted by the Transmission connector.
const (
	TypeTorrentAdded     = "transmission.torrent.added"
	TypeTorrentCompleted = "transmission.torrent.completed"
	TypeTorrentRemoved   = "transmission.torrent.removed"
)

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = time.Minute

// Connector polls torrent state and emits additions, completions,
// and removals.
type Connector struct {
	client   *client
	interval time.Duration
	backfill time.Duration
}

// New constructs a Transmission connector from its config section.
func New(cfg config.TransmissionConfig) (*Connector, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("transmission: endpoint is required")
	}
	return &Connector{
		client:   newClient(cfg.Endpoint, cfg.Username, cfg.Password),
		interval: cfg.IntervalDuration(DefaultInterval),
		backfill: cfg.BackfillDuration(),
	}, nil
}

// Name returns the connector name.
func (*Connector) Name() string { return "transmission" }

// Interval returns the poll interval.
func (c *Connector) Interval() time.Duration { return c.interval }

// CatalogEntries returns the Transmission event types.
func (*Connector) CatalogEntries() []event.TypeCatalogEntry {
	return []event.TypeCatalogEntry{
		{Type: TypeTorrentAdded, Icon: "transmission", Severity: event.SeverityInfo},
		{Type: TypeTorrentCompleted, Icon: "transmission", Severity: event.SeverityInfo},
		{Type: TypeTorrentRemoved, Icon: "transmission", Severity: event.SeverityInfo},
	}
}

type torrentState struct {
	Status    int    `json:"status"`
	Completed bool   `json:"completed"`
	Name      string `json:"name,omitempty"`
}

type cursor struct {
	Initialized bool                    `json:"initialized"`
	Torrents    map[string]torrentState `json:"torrents"`
}

// Poll implements connector.Connector.
func (c *Connector) Poll(ctx context.Context, raw json.RawMessage) (connector.Result, error) {
	cur := cursor{Torrents: map[string]torrentState{}}
	if err := connector.DecodeCursor(raw, &cur); err != nil {
		return connector.Result{}, err
	}
	if cur.Torrents == nil {
		cur.Torrents = map[string]torrentState{}
	}
	torrents, err := c.client.torrentGet(ctx)
	if err != nil {
		return connector.Result{}, err
	}
	now := time.Now().UTC()
	items := c.transitions(&cur, torrents, now)
	next, err := connector.EncodeCursor(cur)
	if err != nil {
		return connector.Result{}, err
	}
	return connector.Result{Items: items, NextCursor: next}, nil
}

// transitions diffs the fetched torrents against the cursor state,
// emitting added/completed/removed items and advancing the state in place.
func (c *Connector) transitions(cur *cursor, torrents []torrent, now time.Time) []event.IngestItem {
	baseline := !cur.Initialized
	cutoff := now.Add(-c.backfill)
	seen := make(map[string]bool, len(torrents))
	var items []event.IngestItem
	for _, t := range torrents {
		if t.Hash == "" {
			continue
		}
		seen[t.Hash] = true
		completed := isCompleted(t)
		prev, known := cur.Torrents[t.Hash]
		switch {
		case baseline:
			// A completion is only emitted when a later poll observes
			// the transition; a torrent first seen complete (here or
			// after the baseline) yields added, never a fabricated
			// completed edge.
			if c.backfill > 0 {
				if occurred := unixTime(t.DateCreated, now); !occurred.Before(cutoff) {
					items = append(items, torrentItem(t, TypeTorrentAdded, occurred))
				}
			}
		case !known:
			items = append(items, torrentItem(t, TypeTorrentAdded, unixTime(t.DateCreated, now)))
		case !prev.Completed && completed:
			items = append(items, torrentItem(t, TypeTorrentCompleted, unixTime(t.DoneDate, now)))
		}
		cur.Torrents[t.Hash] = torrentState{Status: t.Status, Completed: completed, Name: t.Name}
	}
	for hash, prev := range cur.Torrents {
		if !seen[hash] {
			if !baseline {
				items = append(items, removedItem(hash, prev.Name, now))
			}
			delete(cur.Torrents, hash)
		}
	}
	cur.Initialized = true
	return items
}

func isCompleted(t torrent) bool {
	return t.DoneDate > 0 || t.PercentDone >= 1
}

func unixTime(sec int64, fallback time.Time) time.Time {
	if sec <= 0 {
		return fallback
	}
	return time.Unix(sec, 0).UTC()
}
