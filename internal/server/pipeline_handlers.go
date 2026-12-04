package server

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/gofiber/fiber/v3"
	"github.com/sysatom/lynx/internal/store"
	views "github.com/sysatom/lynx/internal/views/pages"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/flog"
	"github.com/sysatom/lynx/pkg/pipeline"
)

func (a *App) handlePipelineEditorPage(c fiber.Ctx) error {
	def, err := a.store.GetPipelineByName(c.Context(), c.Params("name"))
	if err != nil {
		return err
	}
	if def == nil {
		return fiber.NewError(fiber.StatusNotFound, "pipeline not found")
	}
	defJSON, err := sonic.MarshalIndent(def, "", "  ")
	if err != nil {
		return err
	}
	steps := make([]views.PipelineStepView, 0, len(def.Steps))
	for _, step := range def.Steps {
		view, err := pipelineStepView(step)
		if err != nil {
			return err
		}
		steps = append(steps, view)
	}
	until := time.Now().UTC()
	since := until.AddDate(0, 0, -a.cfg.Panel.DefaultDays)
	recent, err := a.store.ListEvents(c.Context(), event.ListEventsQuery{Since: since, Until: until, Limit: 50})
	if err != nil {
		return err
	}
	tryEvents := make([]views.PipelineTryEvent, 0, len(recent))
	for _, ev := range recent {
		tryEvents = append(tryEvents, views.PipelineTryEvent{
			EventID: ev.ID, RawEventID: ev.RawEventID, Title: ev.Title,
			Type: ev.Type, Source: ev.Source, OccurredAt: ev.OccurredAt,
		})
	}
	retry := pipeline.ResolveRetry(pipeline.RetryConfig{
		Enabled:  a.cfg.Pipelines.Retry.EnabledOrDefault(),
		Attempts: a.cfg.Pipelines.Retry.Attempts,
		Interval: a.cfg.Pipelines.Retry.IntervalDuration(),
	}, def.Retry)
	return a.render(c, views.PipelineEditorPage(views.PipelineEditorData{
		CSRFToken:       csrfFromLocals(c),
		Name:            def.Name,
		Enabled:         def.Enabled,
		TriggerType:     def.Trigger.Type,
		TriggerSeverity: def.Trigger.Severity,
		CooldownEnabled: def.Trigger.CooldownEnabled,
		CooldownSeconds: def.Trigger.CooldownSeconds,
		RetryEnabled:    retry.Enabled,
		RetryAttempts:   retry.Attempts,
		Steps:           steps,
		DefinitionJSON:  string(defJSON),
		RecentEvents:    tryEvents,
	}))
}

func pipelineStepView(step pipeline.Step) (views.PipelineStepView, error) {
	view := views.PipelineStepView{
		Name:       step.Name,
		Action:     step.Action,
		HTTPMethod: "POST",
		ConfigJSON: prettyJSON(step.Config),
	}
	switch step.Action {
	case pipeline.ActionNotify:
		var cfg pipeline.NotifyConfig
		if err := sonic.Unmarshal(step.Config, &cfg); err != nil {
			return views.PipelineStepView{}, fmt.Errorf("step %s: decode notify config: %w", step.Name, err)
		}
		view.NotifyTitle = cfg.Title
		view.NotifyBody = cfg.Body
		view.NotifyChannel = cfg.Channel
	case pipeline.ActionHTTPRequest:
		var cfg pipeline.HTTPRequestConfig
		if err := sonic.Unmarshal(step.Config, &cfg); err != nil {
			return views.PipelineStepView{}, fmt.Errorf("step %s: decode http_request config: %w", step.Name, err)
		}
		view.HTTPURL = cfg.URL
		if cfg.Method != "" {
			view.HTTPMethod = cfg.Method
		}
		view.HTTPBody = cfg.Body
		if len(cfg.Headers) > 0 {
			raw, err := sonic.MarshalIndent(cfg.Headers, "", "  ")
			if err != nil {
				return views.PipelineStepView{}, fmt.Errorf("step %s: encode headers: %w", step.Name, err)
			}
			view.HTTPHeaders = string(raw)
		}
	case pipeline.ActionSet:
		var cfg pipeline.SetConfig
		if err := sonic.Unmarshal(step.Config, &cfg); err != nil {
			return views.PipelineStepView{}, fmt.Errorf("step %s: decode set config: %w", step.Name, err)
		}
		view.SetName = cfg.Name
		view.SetValue = cfg.Value
	case pipeline.ActionCondition:
		var cfg pipeline.ConditionConfig
		if err := sonic.Unmarshal(step.Config, &cfg); err != nil {
			return views.PipelineStepView{}, fmt.Errorf("step %s: decode condition config: %w", step.Name, err)
		}
		view.ConditionWhen = cfg.When
		view.ConditionOnFalse = string(cfg.OnFalse)
		view.ConditionGoto = cfg.Goto
		view.ConditionReason = cfg.Reason
	case pipeline.ActionStop:
		var cfg pipeline.StopConfig
		if err := sonic.Unmarshal(step.Config, &cfg); err != nil {
			return views.PipelineStepView{}, fmt.Errorf("step %s: decode stop config: %w", step.Name, err)
		}
		view.StopReason = cfg.Reason
	}
	return view, nil
}

func prettyJSON(raw []byte) string {
	if len(raw) == 0 {
		return "{}"
	}
	var value any
	if err := sonic.Unmarshal(raw, &value); err != nil {
		return string(raw)
	}
	pretty, err := sonic.MarshalIndent(value, "", "  ")
	if err != nil {
		return string(raw)
	}
	return string(pretty)
}

const pipelineRunsPageLimit = 50

func normalizePipelineRunStatus(v string) pipeline.RunStatus {
	status := pipeline.RunStatus(strings.TrimSpace(v))
	switch status {
	case pipeline.RunStatusOK, pipeline.RunStatusFailed, pipeline.RunStatusStopped, pipeline.RunStatusSuppressed:
		return status
	default:
		return ""
	}
}

func (a *App) eventIDsByRawEvent(ctx context.Context, rawIDs []string) (map[string]string, error) {
	events, err := a.store.GetEventsByRawIDs(ctx, rawIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(events))
	for raw, ev := range events {
		out[raw] = ev.ID
	}
	return out, nil
}

func (a *App) listPipelineRunsPage(c fiber.Ctx, name string, status pipeline.RunStatus, cursorTime *time.Time, cursorID string) ([]views.PipelineRunRow, string, bool, error) {
	items, err := a.store.ListPipelineRuns(c.Context(), name, status, cursorTime, cursorID, pipelineRunsPageLimit)
	if err != nil {
		return nil, "", false, err
	}
	rawIDs := make([]string, 0, len(items))
	for _, run := range items {
		rawIDs = append(rawIDs, run.RawEventID)
	}
	eventIDs, err := a.eventIDsByRawEvent(c.Context(), rawIDs)
	if err != nil {
		return nil, "", false, err
	}
	rows := make([]views.PipelineRunRow, 0, len(items))
	for _, run := range items {
		rows = append(rows, views.PipelineRunRow{
			ID: run.ID, Pipeline: name, RawEventID: run.RawEventID, EventID: eventIDs[run.RawEventID],
			Status: run.Status, Error: run.Error, CreatedAt: run.CreatedAt, FinishedAt: run.FinishedAt,
		})
	}
	next, hasMore := views.NextCursorFromRunRows(name, rows, pipelineRunsPageLimit, status)
	return rows, next, hasMore, nil
}

func (a *App) handlePipelineRunsPage(c fiber.Ctx) error {
	name := c.Params("name")
	def, err := a.store.GetPipelineByName(c.Context(), name)
	if err != nil {
		return err
	}
	if def == nil {
		return fiber.NewError(fiber.StatusNotFound, "pipeline not found")
	}
	status := normalizePipelineRunStatus(c.Query("status"))
	rows, next, hasMore, err := a.listPipelineRunsPage(c, name, status, nil, "")
	if err != nil {
		return err
	}
	byPipeline, _, err := a.store.PipelineRunSummaries(c.Context())
	if err != nil {
		return err
	}
	summary := byPipeline[name]
	return a.render(c, views.PipelineRunsPage(views.PipelineRunsPageData{
		CSRFToken: csrfFromLocals(c),
		Name:      name,
		Status:    status,
		Rows:      rows,
		Summary: views.RunSummary{
			Total: summary.Total, Successful: summary.Successful, Failed: summary.Failed, Stopped: summary.Stopped, Suppressed: summary.Suppressed,
		},
		NextCursor: next,
		HasMore:    hasMore,
	}))
}

func (a *App) handlePipelineRunsRows(c fiber.Ctx) error {
	name := c.Params("name")
	def, err := a.store.GetPipelineByName(c.Context(), name)
	if err != nil {
		return err
	}
	if def == nil {
		return fiber.NewError(fiber.StatusNotFound, "pipeline not found")
	}
	status := normalizePipelineRunStatus(c.Query("status"))
	cursorID := c.Query("cursor_id")
	cursorTimeRaw := c.Query("cursor_time")
	if cursorID == "" || cursorTimeRaw == "" {
		return fiber.NewError(fiber.StatusBadRequest, "cursor_time and cursor_id required")
	}
	cursorTime, err := time.Parse(time.RFC3339Nano, cursorTimeRaw)
	if err != nil {
		cursorTime, err = time.Parse(time.RFC3339, cursorTimeRaw)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "invalid cursor_time")
		}
	}
	ct := cursorTime.UTC()
	rows, next, hasMore, err := a.listPipelineRunsPage(c, name, status, &ct, cursorID)
	if err != nil {
		return err
	}
	return a.render(c, views.PipelineRunsRowsFragment(views.PipelineRunsRowsData{
		Name:       name,
		Rows:       rows,
		NextCursor: next,
		HasMore:    hasMore,
	}))
}

func validatePipelineSteps(def pipeline.Definition) error {
	if err := pipeline.ValidateTrigger(def.Trigger); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	return pipeline.ValidateSteps(def.Steps)
}

// handleCreatePipelineAPI creates a pipeline only when the name is free;
// unlike the save endpoint it never overwrites an existing definition.
func (a *App) handleCreatePipelineAPI(c fiber.Ctx) error {
	var def pipeline.Definition
	if err := sonic.Unmarshal(c.Body(), &def); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid pipeline")
	}
	if def.Name == "" {
		return fiber.NewError(fiber.StatusBadRequest, "name required")
	}
	def.Trigger.Normalize()
	existing, err := a.store.GetPipelineByName(c.Context(), def.Name)
	if err != nil {
		return err
	}
	if existing != nil {
		return fiber.NewError(fiber.StatusConflict, "a pipeline with this name already exists")
	}
	if err := validatePipelineSteps(def); err != nil {
		return err
	}
	if err := a.store.SavePipeline(c.Context(), def); err != nil {
		return err
	}
	flog.Module("pipeline").Info().Str("pipeline", def.Name).Bool("enabled", def.Enabled).Int("steps", len(def.Steps)).Msg("pipeline created")
	a.recordAudit(c, store.AuditEvent{Action: "pipeline.create", TargetType: "pipeline", TargetName: def.Name})
	return c.JSON(fiber.Map{"ok": true})
}

func (a *App) handleSetPipelineEnabledAPI(c fiber.Ctx) error {
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := sonic.Unmarshal(c.Body(), &body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	def, err := a.store.GetPipelineByName(c.Context(), c.Params("name"))
	if err != nil {
		return err
	}
	if def == nil {
		return fiber.NewError(fiber.StatusNotFound, "pipeline not found")
	}
	def.Enabled = body.Enabled
	if err := a.store.SavePipeline(c.Context(), *def); err != nil {
		return err
	}
	flog.Module("pipeline").Info().Str("pipeline", def.Name).Bool("enabled", def.Enabled).Msg("pipeline enabled changed")
	action := "pipeline.disable"
	if def.Enabled {
		action = "pipeline.enable"
	}
	a.recordAudit(c, store.AuditEvent{Action: action, TargetType: "pipeline", TargetName: def.Name})
	return c.JSON(fiber.Map{"ok": true, "enabled": def.Enabled})
}

func (a *App) handleDeletePipelineAPI(c fiber.Ctx) error {
	deleted, err := a.store.DeletePipeline(c.Context(), c.Params("name"))
	if err != nil {
		return err
	}
	if !deleted {
		return fiber.NewError(fiber.StatusNotFound, "pipeline not found")
	}
	flog.Module("pipeline").Info().Str("pipeline", c.Params("name")).Msg("pipeline deleted")
	a.recordAudit(c, store.AuditEvent{Action: "pipeline.delete", TargetType: "pipeline", TargetName: c.Params("name")})
	return c.JSON(fiber.Map{"ok": true})
}

const pipelineDLQPageLimit = 50
const pipelineDLQBatchLimit = 1000

func pipelineDLQFilter(c fiber.Ctx) string {
	return strings.TrimSpace(c.Query("pipeline"))
}

func (a *App) handlePipelineDLQPage(c fiber.Ctx) error {
	depth, err := a.outbox.DLQDepth(c.Context())
	if err != nil {
		return err
	}
	filter := pipelineDLQFilter(c)
	rows, next, hasMore, err := a.listPipelineDLQPage(c, "")
	if err != nil {
		return err
	}
	matched := depth
	matchedCapped := false
	if filter != "" {
		matched, matchedCapped, err = a.countPipelineDLQ(c.Context(), filter)
		if err != nil {
			return err
		}
	}
	return a.render(c, views.PipelineDLQPage(views.PipelineDLQPageData{
		CSRFToken:     csrfFromLocals(c),
		Depth:         depth,
		Matched:       matched,
		MatchedCapped: matchedCapped,
		Pipeline:      filter,
		MaxLen:        a.cfg.Retention.PipelineDLQMaxLen,
		TTL:           a.cfg.Retention.PipelineDLQTTL,
		Rows:          rows,
		NextCursor:    next,
		HasMore:       hasMore,
	}))
}

func (a *App) handlePipelineDLQRows(c fiber.Ctx) error {
	filter := pipelineDLQFilter(c)
	rows, next, hasMore, err := a.listPipelineDLQPage(c, c.Query("cursor"))
	if err != nil {
		return err
	}
	return a.render(c, views.PipelineDLQRowsFragment(views.PipelineDLQRowsData{
		Pipeline:   filter,
		Rows:       rows,
		NextCursor: next,
		HasMore:    hasMore,
	}))
}

func (a *App) listPipelineDLQPage(c fiber.Ctx, beforeID string) ([]views.PipelineDLQRow, string, bool, error) {
	filter := pipelineDLQFilter(c)
	entries, err := a.outbox.ListDLQMatching(c.Context(), filter, beforeID, pipelineDLQPageLimit+1)
	if err != nil {
		return nil, "", false, err
	}
	hasMore := len(entries) > pipelineDLQPageLimit
	if hasMore {
		entries = entries[:pipelineDLQPageLimit]
	}
	rawIDs := make([]string, 0, len(entries))
	for _, e := range entries {
		rawIDs = append(rawIDs, e.RawEventID)
	}
	eventIDs, err := a.eventIDsByRawEvent(c.Context(), rawIDs)
	if err != nil {
		return nil, "", false, err
	}
	rows := make([]views.PipelineDLQRow, 0, len(entries))
	for _, e := range entries {
		rows = append(rows, views.PipelineDLQRow{
			ID: e.ID, Pipeline: e.Pipeline, RawEventID: e.RawEventID, EventID: eventIDs[e.RawEventID],
			Error: e.Error, Time: e.Time,
		})
	}
	next := ""
	if hasMore && len(rows) > 0 {
		next = views.PipelineDLQRowsURL(rows[len(rows)-1].ID, filter)
	}
	return rows, next, hasMore, nil
}

func (a *App) countPipelineDLQ(ctx context.Context, pipelineName string) (int64, bool, error) {
	entries, err := a.outbox.ListDLQMatching(ctx, pipelineName, "", pipelineDLQBatchLimit+1)
	if err != nil {
		return 0, false, err
	}
	n := int64(len(entries))
	if n > pipelineDLQBatchLimit {
		return pipelineDLQBatchLimit, true, nil
	}
	return n, false, nil
}

type pipelineDLQBatchRequest struct {
	IDs      []string `json:"ids"`
	All      bool     `json:"all"`
	Pipeline string   `json:"pipeline"`
}

func (a *App) collectPipelineDLQBatch(ctx context.Context, req pipelineDLQBatchRequest) ([]DLQEntry, error) {
	pipelineName := strings.TrimSpace(req.Pipeline)
	if req.All {
		return a.outbox.ListDLQMatching(ctx, pipelineName, "", pipelineDLQBatchLimit)
	}
	out := make([]DLQEntry, 0, len(req.IDs))
	seen := map[string]struct{}{}
	for _, id := range req.IDs {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		entry, ok, err := a.outbox.GetDLQ(ctx, id)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		if pipelineName != "" && entry.Pipeline != pipelineName {
			continue
		}
		out = append(out, entry)
		if len(out) >= pipelineDLQBatchLimit {
			break
		}
	}
	return out, nil
}

func (a *App) retryPipelineDLQEntry(ctx context.Context, entry DLQEntry) error {
	if entry.Pipeline == "" || entry.RawEventID == "" {
		return fiber.NewError(fiber.StatusBadRequest, "dlq message is missing pipeline or raw_event_id")
	}
	def, err := a.store.GetPipelineByName(ctx, entry.Pipeline)
	if err != nil {
		return err
	}
	if def == nil {
		return fiber.NewError(fiber.StatusNotFound, "pipeline not found")
	}
	re, err := a.store.GetRawEvent(ctx, entry.RawEventID)
	if err != nil {
		return err
	}
	if re == nil {
		return fiber.NewError(fiber.StatusNotFound, "raw event not found")
	}
	// Operator retry always uses the current saved definition, never a
	// historical snapshot, matching Runs retry.
	if err := a.runner.RunDefinition(ctx, *def, *re); err != nil {
		if derr := a.outbox.PublishDLQ(ctx, entry.Pipeline, entry.RawEventID, err.Error()); derr != nil {
			return derr
		}
		if _, derr := a.outbox.DeleteDLQ(ctx, entry.ID); derr != nil {
			flog.Module("pipeline").Error().Err(derr).Str("dlq_id", entry.ID).Msg("dlq retry failed; new entry published, old id not removed")
			return derr
		}
		flog.Module("pipeline").Warn().Str("pipeline", entry.Pipeline).Str("raw_event_id", entry.RawEventID).Msg("pipeline dlq retry failed")
		return err
	}
	if _, err := a.outbox.DeleteDLQ(ctx, entry.ID); err != nil {
		return err
	}
	flog.Module("pipeline").Info().Str("pipeline", entry.Pipeline).Str("raw_event_id", entry.RawEventID).Msg("pipeline dlq retry succeeded")
	return nil
}

func (a *App) handleRetryPipelineDLQ(c fiber.Ctx) error {
	id := c.Params("id")
	entry, ok, err := a.outbox.GetDLQ(c.Context(), id)
	if err != nil {
		return err
	}
	if !ok {
		return fiber.NewError(fiber.StatusNotFound, "dlq message not found")
	}
	if err := a.retryPipelineDLQEntry(c.Context(), entry); err != nil {
		if _, isFiber := err.(*fiber.Error); isFiber {
			return err
		}
		return c.JSON(fiber.Map{"ok": false, "retried": true, "error": err.Error()})
	}
	return c.JSON(fiber.Map{"ok": true})
}

func (a *App) handleRetryPipelineDLQBatch(c fiber.Ctx) error {
	var req pipelineDLQBatchRequest
	if err := sonic.Unmarshal(c.Body(), &req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	entries, err := a.collectPipelineDLQBatch(c.Context(), req)
	if err != nil {
		return err
	}
	succeeded, failed := 0, 0
	var first string
	for _, entry := range entries {
		if err := a.retryPipelineDLQEntry(c.Context(), entry); err != nil {
			// Leave the row in place when retry cannot run (and when a
			// fiber error is returned); count it as failed and continue.
			failed++
			if first == "" {
				first = err.Error()
			}
			continue
		}
		succeeded++
	}
	flog.Module("pipeline").Info().Int("attempted", len(entries)).Int("succeeded", succeeded).Int("failed", failed).Str("pipeline", strings.TrimSpace(req.Pipeline)).Bool("all", req.All).Msg("pipeline dlq batch retry")
	return c.JSON(fiber.Map{
		"ok": failed == 0, "attempted": len(entries), "succeeded": succeeded, "failed": failed, "error": first,
	})
}

func (a *App) handleDeletePipelineDLQBatch(c fiber.Ctx) error {
	var req pipelineDLQBatchRequest
	if err := sonic.Unmarshal(c.Body(), &req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	pipelineName := strings.TrimSpace(req.Pipeline)
	if req.All && pipelineName == "" {
		if err := a.outbox.ClearDLQ(c.Context()); err != nil {
			return err
		}
		flog.Module("pipeline").Info().Msg("pipeline dlq cleared")
		return c.JSON(fiber.Map{"ok": true, "cleared": true})
	}
	entries, err := a.collectPipelineDLQBatch(c.Context(), req)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		ids = append(ids, entry.ID)
	}
	n, err := a.outbox.DeleteDLQ(c.Context(), ids...)
	if err != nil {
		return err
	}
	flog.Module("pipeline").Info().Int64("deleted", n).Str("pipeline", pipelineName).Bool("all", req.All).Msg("pipeline dlq batch deleted")
	return c.JSON(fiber.Map{"ok": true, "deleted": n})
}

func (a *App) handleDeletePipelineDLQ(c fiber.Ctx) error {
	id := c.Params("id")
	n, err := a.outbox.DeleteDLQ(c.Context(), id)
	if err != nil {
		return err
	}
	if n == 0 {
		return fiber.NewError(fiber.StatusNotFound, "dlq message not found")
	}
	flog.Module("pipeline").Info().Str("dlq_id", id).Msg("pipeline dlq message deleted")
	return c.JSON(fiber.Map{"ok": true})
}

func (a *App) handleClearPipelineDLQ(c fiber.Ctx) error {
	if err := a.outbox.ClearDLQ(c.Context()); err != nil {
		return err
	}
	flog.Module("pipeline").Info().Msg("pipeline dlq cleared")
	return c.JSON(fiber.Map{"ok": true})
}
