// Package duplicati polls Duplicati for finished backup runs.
package duplicati

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

// TypeBackupCompleted is emitted when a backup job's LastBackupFinished
// advances and that run is not associated with a newer LastErrorDate.
const TypeBackupCompleted = "duplicati.backup.completed"

// TypeBackupFailed is emitted when a backup job's LastErrorDate
// advances to cover the latest finished run.
const TypeBackupFailed = "duplicati.backup.failed"

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = time.Minute

// Connector polls Duplicati for finished backup runs.
type Connector struct {
	client   *client
	interval time.Duration
	backfill time.Duration
}

// New constructs a Duplicati connector from its config section.
func New(cfg config.DuplicatiConfig) (*Connector, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("duplicati: endpoint is required")
	}
	if cfg.Password == "" {
		return nil, errors.New("duplicati: password is required")
	}
	return &Connector{
		client:   newClient(cfg.Endpoint, cfg.Password),
		interval: cfg.IntervalDuration(DefaultInterval),
		backfill: cfg.BackfillDuration(),
	}, nil
}

// Name returns the connector name.
func (*Connector) Name() string { return "duplicati" }

// Interval returns the poll interval.
func (c *Connector) Interval() time.Duration { return c.interval }

// CatalogEntries returns the Duplicati event types.
func (*Connector) CatalogEntries() []event.TypeCatalogEntry {
	return []event.TypeCatalogEntry{
		{Type: TypeBackupCompleted, Severity: event.SeverityInfo},
		{Type: TypeBackupFailed, Severity: event.SeverityError},
	}
}

type cursor struct {
	Initialized bool              `json:"initialized"`
	Jobs        map[string]string `json:"jobs"`
}

// Poll implements connector.Connector. The backups list only exposes
// each job's latest metadata, so a poll can emit at most one new run
// per job (the current LastBackupFinished / LastErrorDate pair).
func (c *Connector) Poll(ctx context.Context, raw json.RawMessage) (connector.Result, error) {
	var cur cursor
	if err := connector.DecodeCursor(raw, &cur); err != nil {
		return connector.Result{}, err
	}
	if cur.Jobs == nil {
		cur.Jobs = map[string]string{}
	}
	jobs, err := c.client.listBackups(ctx)
	if err != nil {
		return connector.Result{}, err
	}
	now := time.Now().UTC()
	baseline := !cur.Initialized
	cutoff := now.Add(-c.backfill)
	var items []event.IngestItem
	for _, job := range jobs {
		if job.ID == "" || job.Finished.IsZero() {
			if job.ID != "" {
				cur.Jobs[job.ID] = stamp(job)
			}
			continue
		}
		prev := cur.Jobs[job.ID]
		cur.Jobs[job.ID] = stamp(job)
		if stamp(job) == prev {
			continue
		}
		if baseline && (c.backfill <= 0 || job.Finished.Before(cutoff)) {
			continue
		}
		items = append(items, backupToItem(job, now))
	}
	cur.Initialized = true
	next, err := connector.EncodeCursor(cur)
	if err != nil {
		return connector.Result{}, err
	}
	return connector.Result{Items: items, NextCursor: next}, nil
}

func stamp(j backup) string {
	return j.Finished.UTC().Format(time.RFC3339Nano) + "|" + j.ErrorDate.UTC().Format(time.RFC3339Nano)
}
