// Package netalertx polls the NetAlertX API for device presence
// transitions on the LAN.
package netalertx

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

// Event types emitted by the NetAlertX connector.
const (
	TypeDeviceConnected    = "netalertx.device.connected"
	TypeDeviceDisconnected = "netalertx.device.disconnected"
)

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = time.Minute

// Connector polls device presence and emits connect/disconnect edges.
type Connector struct {
	client   *client
	interval time.Duration
	backfill time.Duration
}

// New constructs a NetAlertX connector from its config section.
func New(cfg config.NetAlertXConfig) (*Connector, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("netalertx: endpoint is required")
	}
	return &Connector{
		client:   newClient(cfg.Endpoint, cfg.Token),
		interval: cfg.IntervalDuration(DefaultInterval),
		backfill: cfg.BackfillDuration(),
	}, nil
}

// Name returns the connector name.
func (*Connector) Name() string { return "netalertx" }

// Interval returns the poll interval.
func (c *Connector) Interval() time.Duration { return c.interval }

// CatalogEntries returns the NetAlertX event types.
func (*Connector) CatalogEntries() []event.TypeCatalogEntry {
	return []event.TypeCatalogEntry{
		{Type: TypeDeviceConnected, Icon: "netalertx", Severity: event.SeverityInfo},
		{Type: TypeDeviceDisconnected, Icon: "netalertx", Severity: event.SeverityWarning},
	}
}

// Poll implements connector.Connector. An edge is emitted only when
// a poll observes a device become present or stop being present; a
// device first seen present (at baseline or later) is recorded
// silently, because its arrival was never observed. With backfill,
// the baseline instead reports devices currently present whose last
// connection is inside the window.
func (c *Connector) Poll(ctx context.Context, raw json.RawMessage) (connector.Result, error) {
	now := time.Now().UTC()
	cutoff := now.Add(-c.backfill)
	return connector.PollTransitions(ctx, raw, c.fetchDevices, func(d device, prev bool, known bool, baseline bool) (event.IngestItem, bool) {
		switch {
		case baseline:
			if c.backfill > 0 && d.Present && !connector.OccurredOr(d.LastConnection, now).Before(cutoff) {
				return deviceItem(d, TypeDeviceConnected, connector.OccurredOr(d.LastConnection, now)), true
			}
		case known && d.Present && !prev:
			return deviceItem(d, TypeDeviceConnected, connector.OccurredOr(d.LastConnection, now)), true
		case known && !d.Present && prev:
			return deviceItem(d, TypeDeviceDisconnected, now), true
		}
		return event.IngestItem{}, false
	})
}

func (c *Connector) fetchDevices(ctx context.Context) ([]connector.TransitionRecord[bool, device], error) {
	devices, err := c.client.fetchDevices(ctx)
	if err != nil {
		return nil, err
	}
	sort.Slice(devices, func(i, j int) bool { return devices[i].MAC < devices[j].MAC })
	out := make([]connector.TransitionRecord[bool, device], 0, len(devices))
	for _, d := range devices {
		out = append(out, connector.TransitionRecord[bool, device]{Key: d.MAC, State: d.Present, Value: d})
	}
	return out, nil
}
