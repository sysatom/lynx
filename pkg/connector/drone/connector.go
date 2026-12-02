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
	TypeBuildSucceeded = "drone.build.succeeded"
	TypeBuildFailed    = "drone.build.failed"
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
		{Type: TypeBuildSucceeded, Icon: "drone", Severity: event.SeverityInfo},
		{Type: TypeBuildFailed, Icon: "drone", Severity: event.SeverityError},
	}
}

// Poll implements connector.Connector.
func (c *Connector) Poll(ctx context.Context, raw json.RawMessage) (connector.Result, error) {
	now := time.Now().UTC()
	cutoff := now.Add(-c.backfill)
	return connector.PollTransitions(ctx, raw, c.fetchBuilds, func(b build, prev string, known bool, baseline bool) (event.IngestItem, bool) {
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
		case isSuccess(b.Status) && !isSuccess(prev):
			return buildItem(b, TypeBuildSucceeded, connector.OccurredOr(b.Finished, now)), true
		case isFailure(b.Status) && !isFailure(prev):
			return buildItem(b, TypeBuildFailed, connector.OccurredOr(b.Finished, now)), true
		}
		return event.IngestItem{}, false
	})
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

func isSuccess(status string) bool { return status == "success" }

func isFailure(status string) bool {
	switch status {
	case "failure", "error", "killed":
		return true
	default:
		return false
	}
}
