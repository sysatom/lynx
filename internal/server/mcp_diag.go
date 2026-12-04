package server

import (
	"context"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sysatom/lynx/pkg/flog"
	"github.com/sysatom/lynx/pkg/pipeline"
)

const (
	mcpListDefaultLimit = 20
	mcpListMaxLimit     = 50
)

func mcpClampLimit(n int) int {
	if n <= 0 {
		return mcpListDefaultLimit
	}
	if n > mcpListMaxLimit {
		return mcpListMaxLimit
	}
	return n
}

func parseMCPGetEventArgs(raw []byte) (eventID, rawEventID, errMsg string) {
	var args struct {
		ID         string `json:"id"`
		EventID    string `json:"event_id"`
		RawEventID string `json:"raw_event_id"`
	}
	if len(raw) > 0 {
		if err := sonic.Unmarshal(raw, &args); err != nil {
			return "", "", "arguments must be a JSON object"
		}
	}
	eventID = mcpPipelineName(args.ID, args.EventID)
	rawEventID = strings.TrimSpace(args.RawEventID)
	if eventID == "" && rawEventID == "" {
		return "", "", "id or raw_event_id required"
	}
	return eventID, rawEventID, ""
}

func (a *App) mcpGetEvent(ctx context.Context, req *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	eventID, rawEventID, errMsg := parseMCPGetEventArgs(mcpArgs(req))
	if errMsg != "" {
		return mcpToolError(errMsg), nil
	}
	if eventID != "" {
		ev, err := a.store.GetEvent(ctx, eventID)
		if err != nil {
			flog.Module("mcp").Error().Err(err).Str("tool", "get_event").Str("event_id", eventID).Msg("mcp tool failed")
			return mcpToolError("get event: " + err.Error()), nil
		}
		if ev == nil {
			return mcpToolError("event not found"), nil
		}
		if rawEventID != "" && ev.RawEventID != rawEventID {
			return mcpToolError("raw_event_id does not match event"), nil
		}
		re, err := a.store.GetRawEvent(ctx, ev.RawEventID)
		if err != nil {
			flog.Module("mcp").Error().Err(err).Str("tool", "get_event").Str("raw_event_id", ev.RawEventID).Msg("mcp tool failed")
			return mcpToolError("get raw event: " + err.Error()), nil
		}
		return mcpToolOK(map[string]any{"event": ev, "raw_event": re})
	}
	re, err := a.store.GetRawEvent(ctx, rawEventID)
	if err != nil {
		flog.Module("mcp").Error().Err(err).Str("tool", "get_event").Str("raw_event_id", rawEventID).Msg("mcp tool failed")
		return mcpToolError("get raw event: " + err.Error()), nil
	}
	if re == nil {
		return mcpToolError("raw event not found"), nil
	}
	ev, err := a.store.GetEventByRawID(ctx, rawEventID)
	if err != nil {
		flog.Module("mcp").Error().Err(err).Str("tool", "get_event").Str("raw_event_id", rawEventID).Msg("mcp tool failed")
		return mcpToolError("get event: " + err.Error()), nil
	}
	return mcpToolOK(map[string]any{"event": ev, "raw_event": re})
}

type mcpListRunsQuery struct {
	Name       string
	Status     pipeline.RunStatus
	Limit      int
	CursorTime *time.Time
	CursorID   string
}

func parseMCPListPipelineRunsArgs(raw []byte) (mcpListRunsQuery, string) {
	var args struct {
		Name            string `json:"name"`
		Pipeline        string `json:"pipeline"`
		ID              string `json:"id"`
		Status          string `json:"status"`
		Limit           int    `json:"limit"`
		CursorID        string `json:"cursor_id"`
		CursorCreatedAt string `json:"cursor_created_at"`
	}
	if len(raw) > 0 {
		if err := sonic.Unmarshal(raw, &args); err != nil {
			return mcpListRunsQuery{}, "arguments must be a JSON object"
		}
	}
	q := mcpListRunsQuery{
		Name:     mcpPipelineName(args.Name, args.Pipeline, args.ID),
		Status:   normalizePipelineRunStatus(args.Status),
		Limit:    mcpClampLimit(args.Limit),
		CursorID: strings.TrimSpace(args.CursorID),
	}
	if strings.TrimSpace(args.Status) != "" && q.Status == "" {
		return mcpListRunsQuery{}, "status must be ok, failed, stopped, or suppressed"
	}
	cursorAt := strings.TrimSpace(args.CursorCreatedAt)
	if (q.CursorID == "") != (cursorAt == "") {
		return mcpListRunsQuery{}, "cursor_id and cursor_created_at are required together"
	}
	if cursorAt != "" {
		t, err := time.Parse(time.RFC3339Nano, cursorAt)
		if err != nil {
			t, err = time.Parse(time.RFC3339, cursorAt)
		}
		if err != nil {
			return mcpListRunsQuery{}, "cursor_created_at must be RFC3339"
		}
		utc := t.UTC()
		q.CursorTime = &utc
	}
	return q, ""
}

func (a *App) mcpListPipelineRuns(ctx context.Context, req *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	q, errMsg := parseMCPListPipelineRunsArgs(mcpArgs(req))
	if errMsg != "" {
		return mcpToolError(errMsg), nil
	}
	items, err := a.store.ListPipelineRuns(ctx, q.Name, q.Status, q.CursorTime, q.CursorID, q.Limit+1)
	if err != nil {
		flog.Module("mcp").Error().Err(err).Str("tool", "list_pipeline_runs").Str("pipeline", q.Name).Msg("mcp tool failed")
		return mcpToolError("list pipeline runs: " + err.Error()), nil
	}
	hasMore := len(items) > q.Limit
	if hasMore {
		items = items[:q.Limit]
	}
	rawIDs := make([]string, 0, len(items))
	for _, run := range items {
		rawIDs = append(rawIDs, run.RawEventID)
	}
	eventIDs, err := a.eventIDsByRawEvent(ctx, rawIDs)
	if err != nil {
		flog.Module("mcp").Error().Err(err).Str("tool", "list_pipeline_runs").Msg("mcp tool failed")
		return mcpToolError("list pipeline runs: " + err.Error()), nil
	}
	runs := make([]map[string]any, 0, len(items))
	for _, run := range items {
		row := map[string]any{
			"id":           run.ID,
			"pipeline":     run.PipelineName,
			"raw_event_id": run.RawEventID,
			"status":       string(run.Status),
			"created_at":   run.CreatedAt,
		}
		if evID := eventIDs[run.RawEventID]; evID != "" {
			row["event_id"] = evID
		}
		if run.Error != "" {
			row["error"] = run.Error
		}
		if run.FinishedAt != nil {
			row["finished_at"] = run.FinishedAt
		}
		runs = append(runs, row)
	}
	out := map[string]any{"runs": runs, "has_more": hasMore}
	if hasMore && len(items) > 0 {
		last := items[len(items)-1]
		out["next_cursor_id"] = last.ID
		out["next_cursor_created_at"] = last.CreatedAt.UTC().Format(time.RFC3339Nano)
	}
	return mcpToolOK(out)
}

func parseMCPListDLQArgs(raw []byte) (pipelineName, cursor string, limit int, errMsg string) {
	var args struct {
		Name     string `json:"name"`
		Pipeline string `json:"pipeline"`
		ID       string `json:"id"`
		Limit    int    `json:"limit"`
		BeforeID string `json:"before_id"`
		Cursor   string `json:"cursor"`
	}
	if len(raw) > 0 {
		if err := sonic.Unmarshal(raw, &args); err != nil {
			return "", "", 0, "arguments must be a JSON object"
		}
	}
	return mcpPipelineName(args.Name, args.Pipeline, args.ID), mcpPipelineName(args.Cursor, args.BeforeID), mcpClampLimit(args.Limit), ""
}

func (a *App) mcpListDLQEntries(ctx context.Context, req *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	pipelineName, cursor, limit, errMsg := parseMCPListDLQArgs(mcpArgs(req))
	if errMsg != "" {
		return mcpToolError(errMsg), nil
	}
	if a.outbox == nil {
		return mcpToolError("pipeline dlq unavailable"), nil
	}
	items, err := a.outbox.ListDLQMatching(ctx, pipelineName, cursor, limit+1)
	if err != nil {
		flog.Module("mcp").Error().Err(err).Str("tool", "list_dlq_entries").Str("pipeline", pipelineName).Msg("mcp tool failed")
		return mcpToolError("list dlq entries: " + err.Error()), nil
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	entries := make([]map[string]any, 0, len(items))
	for _, entry := range items {
		row := map[string]any{
			"id":       entry.ID,
			"pipeline": entry.Pipeline,
			"time":     entry.Time,
		}
		if entry.RawEventID != "" {
			row["raw_event_id"] = entry.RawEventID
		}
		if entry.Error != "" {
			row["error"] = entry.Error
		}
		entries = append(entries, row)
	}
	out := map[string]any{"entries": entries, "has_more": hasMore}
	if hasMore && len(items) > 0 {
		out["next_cursor"] = items[len(items)-1].ID
	}
	return mcpToolOK(out)
}

func mcpArgs(req *mcpsdk.CallToolRequest) []byte {
	if req == nil || req.Params == nil {
		return nil
	}
	return req.Params.Arguments
}
