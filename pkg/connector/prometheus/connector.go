// Package prometheus polls the Prometheus alerts API for firing and resolved alerts.
package prometheus

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

// TypeAlertFiring is emitted when a Prometheus rule alert becomes firing.
const TypeAlertFiring = "prometheus.alert.firing"

// TypeAlertResolved is emitted when a previously firing Prometheus alert
// leaves the firing set.
const TypeAlertResolved = "prometheus.alert.resolved"

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = time.Minute

// Connector polls Prometheus /api/v1/alerts for firing/resolved edges.
type Connector struct {
	client   *client
	interval time.Duration
}

// New constructs a Prometheus connector from its config section.
func New(cfg config.PrometheusConfig) (*Connector, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("prometheus: endpoint is required")
	}
	return &Connector{
		client:   newClient(cfg.Endpoint, cfg.Username, cfg.Password),
		interval: cfg.IntervalDuration(DefaultInterval),
	}, nil
}

// Name returns the connector name.
func (*Connector) Name() string { return "prometheus" }

// Interval returns the poll interval.
func (c *Connector) Interval() time.Duration { return c.interval }

// CatalogEntries returns the Prometheus event types.
func (*Connector) CatalogEntries() []event.TypeCatalogEntry {
	return []event.TypeCatalogEntry{
		{Type: TypeAlertFiring, Severity: event.SeverityWarning},
		{Type: TypeAlertResolved, Severity: event.SeverityInfo},
	}
}

type cursor struct {
	Initialized bool            `json:"initialized"`
	States      map[string]bool `json:"states"`
}

// Poll implements connector.Connector. Pending alerts are tracked as
// not firing and do not emit an event.
func (c *Connector) Poll(ctx context.Context, raw json.RawMessage) (connector.Result, error) {
	var cur cursor
	if err := connector.DecodeCursor(raw, &cur); err != nil {
		return connector.Result{}, err
	}
	if cur.States == nil {
		cur.States = map[string]bool{}
	}
	records, err := c.client.listAlerts(ctx)
	if err != nil {
		return connector.Result{}, err
	}
	now := time.Now().UTC()
	firing, seen := classifyAlerts(records)
	items := emitAlertEdges(cur, firing, seen, now)
	cur.States = nextAlertStates(firing, seen)
	cur.Initialized = true
	next, err := connector.EncodeCursor(cur)
	if err != nil {
		return connector.Result{}, err
	}
	return connector.Result{Items: items, NextCursor: next}, nil
}

func classifyAlerts(records []connector.TransitionRecord[string, alert]) (map[string]alert, map[string]alert) {
	firing := map[string]alert{}
	seen := map[string]alert{}
	for _, rec := range records {
		if rec.Key == "" {
			continue
		}
		seen[rec.Key] = rec.Value
		if rec.State == "firing" {
			firing[rec.Key] = rec.Value
		}
	}
	return firing, seen
}

func emitAlertEdges(cur cursor, firing, seen map[string]alert, now time.Time) []event.IngestItem {
	if !cur.Initialized {
		return nil
	}
	var items []event.IngestItem
	for key, a := range firing {
		if !cur.States[key] {
			items = append(items, alertToItem(a, TypeAlertFiring, now))
		}
	}
	for key, wasFiring := range cur.States {
		if wasFiring && firing[key].Key == "" {
			a := seen[key]
			if a.Key == "" {
				a = alert{Key: key, Name: key}
			}
			items = append(items, alertToItem(a, TypeAlertResolved, now))
		}
	}
	return items
}

func nextAlertStates(firing, seen map[string]alert) map[string]bool {
	next := map[string]bool{}
	for key := range seen {
		_, isFiring := firing[key]
		next[key] = isFiring
	}
	return next
}
