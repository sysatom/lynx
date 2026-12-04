package server

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/flog"
	"github.com/sysatom/lynx/pkg/pipeline"
)

const (
	mcpSummarizeDefaultWindow = 24 * time.Hour
	mcpSummarizeMaxWindow     = 7 * 24 * time.Hour
	mcpSummarizeGroupCap      = 40
	mcpSummarizeSampleCap     = 8
)

type mcpSummarizeQuery struct {
	Since time.Time
	Until time.Time
}

func parseMCPSummarizeEventsArgs(raw []byte, now time.Time) (mcpSummarizeQuery, string) {
	var args struct {
		Since string `json:"since"`
		Until string `json:"until"`
	}
	if len(raw) > 0 {
		if err := sonic.Unmarshal(raw, &args); err != nil {
			return mcpSummarizeQuery{}, "arguments must be a JSON object"
		}
	}
	until := now.UTC()
	if strings.TrimSpace(args.Until) != "" {
		t, err := parseMCPTime(args.Until)
		if err != nil {
			return mcpSummarizeQuery{}, "until must be RFC3339"
		}
		until = t
	}
	since := until.Add(-mcpSummarizeDefaultWindow)
	if strings.TrimSpace(args.Since) != "" {
		t, err := parseMCPTime(args.Since)
		if err != nil {
			return mcpSummarizeQuery{}, "since must be RFC3339"
		}
		since = t
	}
	if !since.Before(until) {
		return mcpSummarizeQuery{}, "since must be before until"
	}
	if until.Sub(since) > mcpSummarizeMaxWindow {
		return mcpSummarizeQuery{}, "window must be at most 7 days"
	}
	return mcpSummarizeQuery{Since: since, Until: until}, ""
}

func parseMCPTime(v string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(v))
	if err != nil {
		t, err = time.Parse(time.RFC3339, strings.TrimSpace(v))
		if err != nil {
			return time.Time{}, err
		}
	}
	return t.UTC(), nil
}

func (a *App) mcpSummarizeEvents(ctx context.Context, req *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	q, errMsg := parseMCPSummarizeEventsArgs(mcpArgs(req), time.Now())
	if errMsg != "" {
		return mcpToolError(errMsg), nil
	}
	base := event.ListEventsQuery{Since: q.Since, Until: q.Until}
	total, err := a.store.CountEventsMatching(ctx, base)
	if err != nil {
		flog.Module("mcp").Error().Err(err).Msg("mcp tool failed")
		return mcpToolError("failed to summarize events"), nil
	}
	byType, err := a.store.CountEventsGrouped(ctx, base, "type")
	if err != nil {
		flog.Module("mcp").Error().Err(err).Msg("mcp tool failed")
		return mcpToolError("failed to summarize events"), nil
	}
	bySource, err := a.store.CountEventsGrouped(ctx, base, "source")
	if err != nil {
		flog.Module("mcp").Error().Err(err).Msg("mcp tool failed")
		return mcpToolError("failed to summarize events"), nil
	}
	bySeverity, err := a.store.CountEventsGrouped(ctx, base, "severity")
	if err != nil {
		flog.Module("mcp").Error().Err(err).Msg("mcp tool failed")
		return mcpToolError("failed to summarize events"), nil
	}
	sample, err := a.summarizeEventSample(ctx, base)
	if err != nil {
		flog.Module("mcp").Error().Err(err).Msg("mcp tool failed")
		return mcpToolError("failed to summarize events"), nil
	}
	typeRows, typeTrunc := rankCountGroups(byType, mcpSummarizeGroupCap)
	sourceRows, sourceTrunc := rankCountGroups(bySource, mcpSummarizeGroupCap)
	sevRows, sevTrunc := rankCountGroups(bySeverity, mcpSummarizeGroupCap)
	return mcpToolOK(map[string]any{
		"since":       q.Since.Format(time.RFC3339Nano),
		"until":       q.Until.Format(time.RFC3339Nano),
		"total":       total,
		"by_type":     typeRows,
		"by_source":   sourceRows,
		"by_severity": sevRows,
		"truncated":   typeTrunc || sourceTrunc || sevTrunc,
		"sample":      sample,
		"sample_note": "Latest error, critical, and warning Events in the window. Payloads are omitted.",
	})
}

func (a *App) summarizeEventSample(ctx context.Context, base event.ListEventsQuery) ([]map[string]any, error) {
	seen := map[string]struct{}{}
	out := make([]map[string]any, 0, mcpSummarizeSampleCap)
	for _, sev := range []event.Severity{event.SeverityCritical, event.SeverityError, event.SeverityWarning} {
		if len(out) >= mcpSummarizeSampleCap {
			break
		}
		q := base
		q.Severity = sev
		q.Limit = mcpSummarizeSampleCap
		rows, err := a.store.ListEvents(ctx, q)
		if err != nil {
			return nil, err
		}
		for _, ev := range rows {
			if _, ok := seen[ev.ID]; ok {
				continue
			}
			seen[ev.ID] = struct{}{}
			out = append(out, map[string]any{
				"id":           ev.ID,
				"raw_event_id": ev.RawEventID,
				"title":        ev.Title,
				"type":         ev.Type,
				"source":       ev.Source,
				"severity":     ev.Severity,
				"occurred_at":  ev.OccurredAt.UTC().Format(time.RFC3339Nano),
			})
			if len(out) >= mcpSummarizeSampleCap {
				break
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i]["occurred_at"].(string) > out[j]["occurred_at"].(string)
	})
	if len(out) > mcpSummarizeSampleCap {
		out = out[:mcpSummarizeSampleCap]
	}
	return out, nil
}

func rankCountGroups(counts map[string]int64, capN int) ([]map[string]any, bool) {
	type kv struct {
		Key   string
		Count int64
	}
	rows := make([]kv, 0, len(counts))
	for k, n := range counts {
		rows = append(rows, kv{Key: k, Count: n})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Count == rows[j].Count {
			return rows[i].Key < rows[j].Key
		}
		return rows[i].Count > rows[j].Count
	})
	truncated := len(rows) > capN
	if truncated {
		rows = rows[:capN]
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, map[string]any{"key": row.Key, "count": row.Count})
	}
	return out, truncated
}

func parseMCPDryRunPipelineArgs(raw []byte) (name, rawEventID, mode string, stepIndex int, errMsg string) {
	var args struct {
		Name       string `json:"name"`
		Pipeline   string `json:"pipeline"`
		ID         string `json:"id"`
		RawEventID string `json:"raw_event_id"`
		Mode       string `json:"mode"`
		StepIndex  int    `json:"step_index"`
	}
	if len(raw) > 0 {
		if err := sonic.Unmarshal(raw, &args); err != nil {
			return "", "", "", 0, "arguments must be a JSON object"
		}
	}
	name = mcpPipelineName(args.Name, args.Pipeline, args.ID)
	rawEventID = strings.TrimSpace(args.RawEventID)
	if name == "" {
		return "", "", "", 0, "name required"
	}
	if rawEventID == "" {
		return "", "", "", 0, "raw_event_id required"
	}
	return name, rawEventID, args.Mode, args.StepIndex, ""
}

func (a *App) mcpDryRunPipeline(ctx context.Context, req *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	name, rawEventID, mode, stepIndex, errMsg := parseMCPDryRunPipelineArgs(mcpArgs(req))
	if errMsg != "" {
		return mcpToolError(errMsg), nil
	}
	def, err := a.store.GetPipelineByName(ctx, name)
	if err != nil {
		flog.Module("mcp").Error().Err(err).Str("tool", "dry_run_pipeline").Str("pipeline", name).Msg("mcp tool failed")
		return mcpToolError("failed to load pipeline"), nil
	}
	if def == nil {
		return mcpToolError("pipeline not found"), nil
	}
	re, err := a.store.GetRawEvent(ctx, rawEventID)
	if err != nil {
		flog.Module("mcp").Error().Err(err).Str("tool", "dry_run_pipeline").Str("raw_event_id", rawEventID).Msg("mcp tool failed")
		return mcpToolError("failed to load raw event"), nil
	}
	if re == nil {
		return mcpToolError("raw event not found"), nil
	}
	sev := event.SeverityInfo
	if ev, evErr := a.store.GetEventByRawID(ctx, rawEventID); evErr != nil {
		flog.Module("mcp").Error().Err(evErr).Str("tool", "dry_run_pipeline").Str("raw_event_id", rawEventID).Msg("mcp tool failed")
		return mcpToolError("failed to load event"), nil
	} else if ev != nil {
		sev = ev.Severity
	}
	out, err := a.runner.TrySteps(ctx, def.Steps, *re, pipeline.TryOptions{
		Mode:      pipeline.NormalizeTryMode(mode),
		StepIndex: stepIndex,
		Deliver:   false,
	})
	if err != nil {
		flog.Module("mcp").Error().Err(err).Str("tool", "dry_run_pipeline").Str("pipeline", name).Msg("mcp tool failed")
		return mcpToolError("failed to dry-run pipeline"), nil
	}
	return mcpToolOK(map[string]any{
		"pipeline":        def.Name,
		"enabled":         def.Enabled,
		"raw_event_id":    re.ID,
		"trigger_matched": def.Trigger.Matches(re.Type, sev),
		"delivered":       false,
		"status":          out.Status,
		"error":           out.Error,
		"steps":           out.Steps,
		"vars":            out.Vars,
		"note":            "Read-only try-run. Templates and HTTP policy are evaluated; notify and http_request are not sent. No pipeline_runs row and no DLQ entry are written. Action retry is not applied.",
	})
}
