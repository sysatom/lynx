// Package drone polls the Drone API for build creations and
// build status transitions in the configured repositories.
package drone

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

// Event types emitted by the Drone connector.
const (
	TypeBuildCreated   = "drone.build.created"
	TypeBuildStarted   = "drone.build.started"
	TypeBuildSucceeded = "drone.build.succeeded"
	TypeBuildFailed    = "drone.build.failed"
	TypeBuildErrored   = "drone.build.errored"
	TypeBuildKilled    = "drone.build.killed"
	TypeBuildSkipped   = "drone.build.skipped"
	TypeBuildDeclined  = "drone.build.declined"
)

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = time.Minute

// Connector polls build state and emits creations and outcome edges.
type Connector struct {
	client   *client
	interval time.Duration
	backfill time.Duration
}

// New constructs a Drone connector from its config section.
func New(cfg config.DroneConfig) (*Connector, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("drone: endpoint is required")
	}
	if cfg.Token == "" {
		return nil, errors.New("drone: token is required")
	}
	if len(cfg.Repos) == 0 {
		return nil, errors.New("drone: at least one repo (owner/name) is required")
	}
	for _, repo := range cfg.Repos {
		if !strings.Contains(repo, "/") {
			return nil, errors.New("drone: repos must be in owner/name form")
		}
	}
	return &Connector{
		client:   newClient(cfg.Endpoint, cfg.Token, cfg.Repos),
		interval: cfg.IntervalDuration(DefaultInterval),
		backfill: cfg.BackfillDuration(),
	}, nil
}

// Name returns the connector name.
func (*Connector) Name() string { return "drone" }

// Interval returns the poll interval.
func (c *Connector) Interval() time.Duration { return c.interval }

// CatalogEntries returns the Drone event types.
func (*Connector) CatalogEntries() []event.TypeCatalogEntry {
	return []event.TypeCatalogEntry{
		{Type: TypeBuildCreated, Icon: "drone", Severity: event.SeverityInfo},
		{Type: TypeBuildStarted, Icon: "drone", Severity: event.SeverityInfo},
		{Type: TypeBuildSucceeded, Icon: "drone", Severity: event.SeverityInfo},
		{Type: TypeBuildFailed, Icon: "drone", Severity: event.SeverityError},
		{Type: TypeBuildErrored, Icon: "drone", Severity: event.SeverityError},
		{Type: TypeBuildKilled, Icon: "drone", Severity: event.SeverityWarning},
		{Type: TypeBuildSkipped, Icon: "drone", Severity: event.SeverityInfo},
		{Type: TypeBuildDeclined, Icon: "drone", Severity: event.SeverityWarning},
	}
}

// Poll implements connector.Connector.
func (c *Connector) Poll(ctx context.Context, raw json.RawMessage) (connector.Result, error) {
	now := time.Now().UTC()
	cutoff := now.Add(-c.backfill)
	return connector.PollTransitions(ctx, raw, c.fetchBuilds, func(b build, prev string, known bool, baseline bool) (event.IngestItem, bool) {
		return c.emitBuild(b, prev, known, baseline, now, cutoff)
	})
}

func (c *Connector) emitBuild(b build, prev string, known bool, baseline bool, now, cutoff time.Time) (event.IngestItem, bool) {
	switch {
	case baseline:
		// A completion is only emitted when a later poll observes
		// the transition; backfill replays recent creations, never
		// fabricated outcome edges.
		if c.backfill > 0 && !connector.OccurredOr(b.Created, now).Before(cutoff) {
			return buildItem(b, TypeBuildCreated, connector.OccurredOr(b.Created, now)), true
		}
	case !known:
		return buildItem(b, TypeBuildCreated, connector.OccurredOr(b.Created, now)), true
	default:
		if typ, ok := buildTransition(prev, b.Status); ok {
			occurred := connector.OccurredOr(b.Finished, now)
			if typ == TypeBuildStarted {
				occurred = connector.OccurredOr(b.Started, connector.OccurredOr(b.Created, now))
			}
			return buildItem(b, typ, occurred), true
		}
	}
	return event.IngestItem{}, false
}

func (c *Connector) fetchBuilds(ctx context.Context) ([]connector.TransitionRecord[string, build], error) {
	builds, err := c.client.fetchAll(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]connector.TransitionRecord[string, build], 0, len(builds))
	for _, b := range builds {
		if b.ID <= 0 {
			continue
		}
		out = append(out, connector.TransitionRecord[string, build]{Key: buildKey(b), State: b.Status, Value: b})
	}
	return out, nil
}

func buildKey(b build) string {
	return b.Repo + ":" + strconv.FormatInt(b.ID, 10)
}

// buildTransition maps an observed status change to one event type.
// First sightings are handled by the caller; this only names the edge.
func buildTransition(prev, status string) (string, bool) {
	if typ, ok := terminalType(status); ok && !sameOutcome(prev, status) {
		return typ, true
	}
	_, alreadyTerminal := terminalType(prev)
	if status == "running" && prev != "running" && !alreadyTerminal {
		return TypeBuildStarted, true
	}
	return "", false
}

func terminalType(status string) (string, bool) {
	switch status {
	case "success":
		return TypeBuildSucceeded, true
	case "failure":
		return TypeBuildFailed, true
	case "error":
		return TypeBuildErrored, true
	case "killed":
		return TypeBuildKilled, true
	case "skipped":
		return TypeBuildSkipped, true
	case "declined":
		return TypeBuildDeclined, true
	default:
		return "", false
	}
}

func sameOutcome(prev, status string) bool {
	a, aok := terminalType(prev)
	b, bok := terminalType(status)
	return aok && bok && a == b
}
