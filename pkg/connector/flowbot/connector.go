// Package flowbot polls Flowbot's automate JSON API for terminal pipeline and workflow runs.
package flowbot

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

// Pipeline and workflow terminal states, from Flowbot's types package
// (pkg/types/run_state.go). They are inlined so Lynx does not import Flowbot.
const (
	pipelineDone   = 2
	pipelineCancel = 3
	pipelineFailed = 4
	workflowDone   = 2
	workflowFailed = 3
)

// TypePipelineSucceeded is emitted when a Flowbot pipeline run status is PipelineDone (2).
const TypePipelineSucceeded = "flowbot.pipeline.succeeded"

// TypePipelineFailed is emitted when a Flowbot pipeline run status is PipelineFailed (4).
const TypePipelineFailed = "flowbot.pipeline.failed"

// TypePipelineCanceled is emitted when a Flowbot pipeline run status is PipelineCancel (3).
const TypePipelineCanceled = "flowbot.pipeline.canceled"

// TypeWorkflowSucceeded is emitted when a Flowbot workflow run status is WorkflowRunDone (2).
const TypeWorkflowSucceeded = "flowbot.workflow.succeeded"

// TypeWorkflowFailed is emitted when a Flowbot workflow run status is WorkflowRunFailed (3).
const TypeWorkflowFailed = "flowbot.workflow.failed"

// DefaultInterval is used when the config sets no interval.
const DefaultInterval = time.Minute

// Connector polls Flowbot's automate JSON API for terminal pipeline and workflow runs.
type Connector struct {
	client   *client
	interval time.Duration
	backfill time.Duration
}

// New constructs a Flowbot connector from its config section.
func New(cfg config.FlowbotConfig) (*Connector, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("flowbot: endpoint is required")
	}
	if cfg.Token == "" {
		return nil, errors.New("flowbot: token is required")
	}
	return &Connector{
		client:   newClient(cfg.Endpoint, cfg.Token),
		interval: cfg.IntervalDuration(DefaultInterval),
		backfill: cfg.BackfillDuration(),
	}, nil
}

// Name returns the connector name.
func (*Connector) Name() string { return "flowbot" }

// Interval returns the poll interval.
func (c *Connector) Interval() time.Duration { return c.interval }

// CatalogEntries returns the Flowbot event types.
func (*Connector) CatalogEntries() []event.TypeCatalogEntry {
	return []event.TypeCatalogEntry{
		{Type: TypePipelineSucceeded, Severity: event.SeverityInfo},
		{Type: TypePipelineFailed, Severity: event.SeverityWarning},
		{Type: TypePipelineCanceled, Severity: event.SeverityInfo},
		{Type: TypeWorkflowSucceeded, Severity: event.SeverityInfo},
		{Type: TypeWorkflowFailed, Severity: event.SeverityWarning},
	}
}

type cursor struct {
	Initialized    bool  `json:"initialized"`
	PipelineLastID int64 `json:"pipeline_last_id"`
	WorkflowLastID int64 `json:"workflow_last_id"`
}

// Poll implements connector.Connector. Pipeline and workflow run IDs
// come from separate tables, so each has its own watermark.
func (c *Connector) Poll(ctx context.Context, raw json.RawMessage) (connector.Result, error) {
	var cur cursor
	if err := connector.DecodeCursor(raw, &cur); err != nil {
		return connector.Result{}, err
	}
	runs, err := c.client.listTerminalRuns(ctx)
	if err != nil {
		return connector.Result{}, err
	}
	now := time.Now().UTC()
	items := applyRuns(&cur, runs, now, now.Add(-c.backfill), c.backfill)
	cur.Initialized = true
	next, err := connector.EncodeCursor(cur)
	if err != nil {
		return connector.Result{}, err
	}
	return connector.Result{Items: items, NextCursor: next}, nil
}

func applyRuns(cur *cursor, runs []run, now, cutoff time.Time, backfill time.Duration) []event.IngestItem {
	var items []event.IngestItem
	var maxP, maxW int64
	for _, r := range runs {
		maxP, maxW = advanceMaxIDs(maxP, maxW, r)
		if !shouldEmit(cur, r, cutoff, backfill) {
			continue
		}
		items = append(items, runToItem(r, now))
	}
	if maxP > cur.PipelineLastID {
		cur.PipelineLastID = maxP
	}
	if maxW > cur.WorkflowLastID {
		cur.WorkflowLastID = maxW
	}
	return items
}

func advanceMaxIDs(maxP, maxW int64, r run) (int64, int64) {
	if r.Kind == "pipeline" && r.ID > maxP {
		return r.ID, maxW
	}
	if r.Kind == "workflow" && r.ID > maxW {
		return maxP, r.ID
	}
	return maxP, maxW
}

func shouldEmit(cur *cursor, r run, cutoff time.Time, backfill time.Duration) bool {
	if r.EventType == "" {
		return false
	}
	switch r.Kind {
	case "pipeline":
		if r.ID <= cur.PipelineLastID {
			return false
		}
	case "workflow":
		if r.ID <= cur.WorkflowLastID {
			return false
		}
	default:
		return false
	}
	if !cur.Initialized && (backfill <= 0 || r.Occurred.Before(cutoff)) {
		return false
	}
	return true
}
