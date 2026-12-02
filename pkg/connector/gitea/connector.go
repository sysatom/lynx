// Package gitea polls the Gitea API for newly created issues and
// pull requests in the configured repositories.
package gitea

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

// Event types emitted by the Gitea connector.
const (
	TypeIssueCreated       = "gitea.issue.created"
	TypePullRequestCreated = "gitea.pull_request.created"
)

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = 5 * time.Minute

// Connector polls Gitea issues and pull requests by ascending id.
type Connector struct {
	client   *client
	interval time.Duration
	backfill time.Duration
}

// New constructs a Gitea connector from its config section.
func New(cfg config.GiteaConfig) (*Connector, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("gitea: endpoint is required")
	}
	if cfg.Token == "" {
		return nil, errors.New("gitea: token is required")
	}
	if len(cfg.Repos) == 0 {
		return nil, errors.New("gitea: at least one repo (owner/name) is required")
	}
	for _, repo := range cfg.Repos {
		if !strings.Contains(repo, "/") {
			return nil, errors.New("gitea: repos must be in owner/name form")
		}
	}
	return &Connector{
		client:   newClient(cfg.Endpoint, cfg.Token, cfg.Repos),
		interval: cfg.IntervalDuration(DefaultInterval),
		backfill: cfg.BackfillDuration(),
	}, nil
}

// Name returns the connector name.
func (*Connector) Name() string { return "gitea" }

// Interval returns the poll interval.
func (c *Connector) Interval() time.Duration { return c.interval }

// CatalogEntries returns the Gitea event types.
func (*Connector) CatalogEntries() []event.TypeCatalogEntry {
	return []event.TypeCatalogEntry{
		{Type: TypeIssueCreated, Icon: "gitea", Severity: event.SeverityInfo},
		{Type: TypePullRequestCreated, Icon: "gitea", Severity: event.SeverityInfo},
	}
}

// Poll implements connector.Connector.
func (c *Connector) Poll(ctx context.Context, raw json.RawMessage) (connector.Result, error) {
	return connector.PollIDRecords(ctx, raw, c.backfill, c.fetchAfter, c.client.latestID)
}

func (c *Connector) fetchAfter(ctx context.Context, afterID int64) ([]connector.IDRecord, error) {
	records, err := c.client.fetchAfter(ctx, afterID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	out := make([]connector.IDRecord, 0, len(records))
	for _, r := range records {
		out = append(out, connector.IDRecord{ID: r.ID, Item: recordToItem(r, now)})
	}
	return out, nil
}
