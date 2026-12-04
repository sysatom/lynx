// Package gitea polls the Gitea API for issue and pull request
// creations and later close, reopen, and merge transitions in the
// configured repositories.
package gitea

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

// Event types emitted by the Gitea connector (aliases of pkg/event).
const (
	TypeIssueCreated        = event.TypeGiteaIssueCreated
	TypeIssueClosed         = event.TypeGiteaIssueClosed
	TypeIssueReopened       = event.TypeGiteaIssueReopened
	TypePullRequestCreated  = event.TypeGiteaPullRequestCreated
	TypePullRequestClosed   = event.TypeGiteaPullRequestClosed
	TypePullRequestMerged   = event.TypeGiteaPullRequestMerged
	TypePullRequestReopened = event.TypeGiteaPullRequestReopened
)

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = 5 * time.Minute

// Connector polls Gitea issues and pull requests. Creations use the
// ascending-id watermark; later close, reopen, and merge edges use a
// per-record state map in the same cursor, so an existing last_id
// cursor keeps working after upgrade.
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
		{Type: TypeIssueCreated, Severity: event.SeverityInfo},
		{Type: TypeIssueClosed, Severity: event.SeverityInfo},
		{Type: TypeIssueReopened, Severity: event.SeverityInfo},
		{Type: TypePullRequestCreated, Severity: event.SeverityInfo},
		{Type: TypePullRequestClosed, Severity: event.SeverityInfo},
		{Type: TypePullRequestMerged, Severity: event.SeverityInfo},
		{Type: TypePullRequestReopened, Severity: event.SeverityInfo},
	}
}

// cursor keeps the creation watermark (last_id) and the last observed
// lifecycle state of each record. last_id alone is the pre-transition
// cursor; a missing states map is treated as an upgrade baseline.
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
	records, err := c.client.fetchAfter(ctx, 0)
	if err != nil {
		return connector.Result{}, err
	}
	now := time.Now().UTC()
	items := c.applyRecords(&cur, records, now)
	next, err := connector.EncodeCursor(cur)
	if err != nil {
		return connector.Result{}, err
	}
	return connector.Result{Items: items, NextCursor: next}, nil
}

func (c *Connector) applyRecords(cur *cursor, records []record, now time.Time) []event.IngestItem {
	baseline := !cur.Initialized
	cutoff := now.Add(-c.backfill)
	// Freeze the creation watermark so a full fetch (any order, as
	// Gitea's issue list is not required to be id-ascending) cannot
	// raise last_id mid-loop and hide a lower new id.
	watermark := cur.LastID
	seen := map[string]bool{}
	var items []event.IngestItem
	for _, r := range records {
		if r.ID <= 0 {
			continue
		}
		key := recordKey(r)
		seen[key] = true
		st := recordState(r)
		_, known := cur.States[key]
		if typ, occurred, ok := c.emitRecord(r, cur, known, baseline, cutoff, now, watermark); ok {
			items = append(items, recordToItem(r, typ, occurred))
		}
		cur.States[key] = st
		if r.ID > cur.LastID {
			cur.LastID = r.ID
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

func (c *Connector) emitRecord(r record, cur *cursor, known, baseline bool, cutoff, now time.Time, watermark int64) (string, time.Time, bool) {
	st := recordState(r)
	prev := cur.States[recordKey(r)]
	switch {
	case baseline:
		if c.backfill > 0 && !occurredCreated(r, now).Before(cutoff) {
			return createdType(r), occurredCreated(r, now), true
		}
	case r.ID > watermark:
		return createdType(r), occurredCreated(r, now), true
	case known:
		if typ, ok := giteaTransition(r.Kind, prev, st); ok {
			return typ, occurredTransition(r, typ, now), true
		}
	}
	return "", time.Time{}, false
}

func recordKey(r record) string {
	return r.Kind + ":" + r.Repo + ":" + strconv.FormatInt(r.ID, 10)
}

func createdType(r record) string {
	if r.Kind == "pulls" {
		return TypePullRequestCreated
	}
	return TypeIssueCreated
}

func recordState(r record) string {
	if r.Kind == "pulls" && r.Merged {
		return "merged"
	}
	if r.State == "closed" {
		return "closed"
	}
	return "open"
}

func giteaTransition(kind, prev, st string) (string, bool) {
	if prev == st {
		return "", false
	}
	if kind == "pulls" {
		switch {
		case st == "merged" && prev != "merged":
			return TypePullRequestMerged, true
		case st == "closed" && prev == "open":
			return TypePullRequestClosed, true
		case st == "open" && (prev == "closed" || prev == "merged"):
			return TypePullRequestReopened, true
		}
		return "", false
	}
	switch {
	case st == "closed" && prev == "open":
		return TypeIssueClosed, true
	case st == "open" && prev == "closed":
		return TypeIssueReopened, true
	}
	return "", false
}

func occurredCreated(r record, fallback time.Time) time.Time {
	if !r.CreatedAt.IsZero() {
		return r.CreatedAt
	}
	return fallback
}

func occurredTransition(r record, typ string, fallback time.Time) time.Time {
	switch typ {
	case TypePullRequestMerged:
		if !r.MergedAt.IsZero() {
			return r.MergedAt
		}
	case TypeIssueClosed, TypePullRequestClosed:
		if !r.ClosedAt.IsZero() {
			return r.ClosedAt
		}
	case TypeIssueReopened, TypePullRequestReopened:
		if !r.UpdatedAt.IsZero() {
			return r.UpdatedAt
		}
	}
	if !r.ClosedAt.IsZero() {
		return r.ClosedAt
	}
	if !r.UpdatedAt.IsZero() {
		return r.UpdatedAt
	}
	return fallback
}
