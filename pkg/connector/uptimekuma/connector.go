// Package uptimekuma polls an Uptime Kuma status page's heartbeat
// feed for monitor down/recovery and maintenance transitions. Uptime
// Kuma has no complete official API; the public status page heartbeat
// endpoint is the mechanism this connector is built on, so the status
// page must be published for the configured slug.
package uptimekuma

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

// Event types emitted by the Uptime Kuma connector.
const (
	TypeMonitorWentDown           = "uptimekuma.monitor.went_down"
	TypeMonitorRecovered          = "uptimekuma.monitor.recovered"
	TypeMonitorEnteredMaintenance = "uptimekuma.monitor.entered_maintenance"
	TypeMonitorLeftMaintenance    = "uptimekuma.monitor.left_maintenance"
)

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = time.Minute

// DefaultSlug is used when the config sets no status page slug.
const DefaultSlug = "default"

// Connector polls monitor heartbeats and emits down/recovery and
// maintenance edges.
type Connector struct {
	client   *client
	interval time.Duration
	backfill time.Duration
}

// New constructs an Uptime Kuma connector from its config section.
func New(cfg config.UptimeKumaConfig) (*Connector, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("uptimekuma: endpoint is required")
	}
	slug := cfg.Slug
	if slug == "" {
		slug = DefaultSlug
	}
	return &Connector{
		client:   newClient(cfg.Endpoint, slug),
		interval: cfg.IntervalDuration(DefaultInterval),
		backfill: cfg.BackfillDuration(),
	}, nil
}

// Name returns the connector name.
func (*Connector) Name() string { return "uptimekuma" }

// Interval returns the poll interval.
func (c *Connector) Interval() time.Duration { return c.interval }

// CatalogEntries returns the Uptime Kuma event types.
func (*Connector) CatalogEntries() []event.TypeCatalogEntry {
	return []event.TypeCatalogEntry{
		{Type: TypeMonitorWentDown, Icon: "uptimekuma", Severity: event.SeverityCritical},
		{Type: TypeMonitorRecovered, Icon: "uptimekuma", Severity: event.SeverityInfo},
		{Type: TypeMonitorEnteredMaintenance, Icon: "uptimekuma", Severity: event.SeverityWarning},
		{Type: TypeMonitorLeftMaintenance, Icon: "uptimekuma", Severity: event.SeverityInfo},
	}
}

// Poll implements connector.Connector. An edge is emitted only when
// a poll observes a monitor enter or leave the down or maintenance
// state; a monitor first seen in one of those states (at baseline
// or later) is recorded silently, because its transition was never
// observed. With backfill, the baseline instead reports monitors
// currently down whose latest heartbeat is inside the window.
// Pending is recorded but emits nothing.
func (c *Connector) Poll(ctx context.Context, raw json.RawMessage) (connector.Result, error) {
	now := time.Now().UTC()
	cutoff := now.Add(-c.backfill)
	return connector.PollTransitions(ctx, raw, c.fetchMonitors, func(m monitor, prev int, known bool, baseline bool) (event.IngestItem, bool) {
		return c.emitMonitor(m, prev, known, baseline, now, cutoff)
	})
}

func (c *Connector) emitMonitor(m monitor, prev int, known, baseline bool, now, cutoff time.Time) (event.IngestItem, bool) {
	occurred := connector.OccurredOr(m.Time, now)
	switch {
	case baseline:
		if c.backfill > 0 && m.Status == StatusDown && !occurred.Before(cutoff) {
			return monitorItem(m, TypeMonitorWentDown, occurred), true
		}
	case !known:
		return event.IngestItem{}, false
	case m.Status == StatusDown && prev != StatusDown:
		return monitorItem(m, TypeMonitorWentDown, occurred), true
	case m.Status == StatusUp && prev == StatusDown:
		return monitorItem(m, TypeMonitorRecovered, occurred), true
	case m.Status == StatusMaintenance && prev != StatusMaintenance:
		return monitorItem(m, TypeMonitorEnteredMaintenance, occurred), true
	case prev == StatusMaintenance && m.Status != StatusMaintenance && m.Status != StatusDown:
		// maintenance -> down is reported as went_down only, so the
		// more severe edge is not paired with a leave event.
		return monitorItem(m, TypeMonitorLeftMaintenance, occurred), true
	}
	return event.IngestItem{}, false
}

func (c *Connector) fetchMonitors(ctx context.Context) ([]connector.TransitionRecord[int, monitor], error) {
	monitors, err := c.client.fetchMonitors(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]connector.TransitionRecord[int, monitor], 0, len(monitors))
	for _, m := range monitors {
		out = append(out, connector.TransitionRecord[int, monitor]{Key: m.ID, State: m.Status, Value: m})
	}
	return out, nil
}
