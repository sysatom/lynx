// Package grafana polls Grafana unified alerting for firing and resolved alerts.
package grafana

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

// TypeAlertFiring is emitted when a Grafana unified-alerting instance becomes active.
const TypeAlertFiring = event.TypeGrafanaAlertFiring

// TypeAlertResolved is emitted when a previously active Grafana alert
// leaves the firing set (it is returned as resolved, or it disappears).
const TypeAlertResolved = event.TypeGrafanaAlertResolved

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = time.Minute

// Connector polls Grafana's built-in Alertmanager for alert instance transitions.
type Connector struct {
	client   *client
	interval time.Duration
}

// New constructs a Grafana connector from its config section.
func New(cfg config.GrafanaConfig) (*Connector, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("grafana: endpoint is required")
	}
	if cfg.Token == "" {
		return nil, errors.New("grafana: token is required")
	}
	return &Connector{
		client:   newClient(cfg.Endpoint, cfg.Token),
		interval: cfg.IntervalDuration(DefaultInterval),
	}, nil
}

// Name returns the connector name.
func (*Connector) Name() string { return "grafana" }

// Interval returns the poll interval.
func (c *Connector) Interval() time.Duration { return c.interval }

// CatalogEntries returns the Grafana event types.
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

// Poll implements connector.Connector.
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
	firing, payloads := classifyAlerts(records)
	items := emitAlertEdges(cur, firing, payloads, now)
	cur.States = nextAlertStates(firing, payloads)
	cur.Initialized = true
	next, err := connector.EncodeCursor(cur)
	if err != nil {
		return connector.Result{}, err
	}
	return connector.Result{Items: items, NextCursor: next}, nil
}

func classifyAlerts(records []connector.TransitionRecord[string, alert]) (map[string]alert, map[string]alert) {
	firing := map[string]alert{}
	payloads := map[string]alert{}
	for _, rec := range records {
		if rec.Key == "" {
			continue
		}
		payloads[rec.Key] = rec.Value
		if rec.State == "firing" {
			firing[rec.Key] = rec.Value
		}
	}
	return firing, payloads
}

func emitAlertEdges(cur cursor, firing, payloads map[string]alert, now time.Time) []event.IngestItem {
	if !cur.Initialized {
		return nil
	}
	var items []event.IngestItem
	for fp, a := range firing {
		if !cur.States[fp] {
			items = append(items, alertToItem(a, TypeAlertFiring, now))
		}
	}
	for fp, wasFiring := range cur.States {
		if wasFiring && firing[fp].Fingerprint == "" {
			a := payloads[fp]
			if a.Fingerprint == "" {
				a = alert{Fingerprint: fp, Name: fp}
			}
			items = append(items, alertToItem(a, TypeAlertResolved, now))
		}
	}
	return items
}

func nextAlertStates(firing, payloads map[string]alert) map[string]bool {
	next := map[string]bool{}
	for fp := range payloads {
		_, isFiring := firing[fp]
		next[fp] = isFiring
	}
	return next
}
