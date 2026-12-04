package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sysatom/lynx/internal/store"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/flog"
	"github.com/sysatom/lynx/pkg/pipeline"
)

// handleMCP serves the MCP surface via the official Go SDK's Streamable
// HTTP transport (stateless), behind the ingest-token-or-session middleware.
// The SDK handles initialize / tools/list / tools/call JSON-RPC; Lynx only
// registers its tools.
func (a *App) handleMCP(c fiber.Ctx) error {
	switch c.Method() {
	case http.MethodGet, http.MethodDelete:
		return fiber.NewError(fiber.StatusMethodNotAllowed, "MCP Streamable HTTP requires POST")
	}
	scope, _ := c.Locals("token_scope").(string)
	handler := mcpsdk.NewStreamableHTTPHandler(func(r *http.Request) *mcpsdk.Server {
		reqScope := scope
		if reqScope == "" {
			reqScope = mcpTokenScope(r.Context())
		}
		return a.newMCPServer(reqScope)
	}, &mcpsdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	return adaptor.HTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if scope != "" {
			r = r.WithContext(context.WithValue(r.Context(), mcpTokenScopeKey{}, scope))
		}
		handler.ServeHTTP(w, r)
	}))(c)
}

type mcpTokenScopeKey struct{}

func mcpTokenScope(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	s, _ := ctx.Value(mcpTokenScopeKey{}).(string)
	return s
}

func (a *App) newMCPServer(scope string) *mcpsdk.Server {
	instructions := "Lynx event hub. Tools list Events, pipelines, pipeline runs, and pipeline dead letters; fetch one Event with its complete RawEvent payload; summarize Events in a time window; dry-run a stored pipeline against a historical RawEvent without side effects; and re-run one named existing pipeline. Pipeline definitions, DLQ retry or delete, tokens, and settings are not available over MCP."
	if store.IsReadAPIToken(scope) {
		instructions = "Lynx event hub (read-only token). Tools list Events, pipelines, pipeline runs, and pipeline dead letters; fetch one Event with its complete RawEvent payload; summarize Events in a time window; and dry-run a stored pipeline against a historical RawEvent without side effects. trigger_pipeline and all mutations are denied. Pipeline definitions, DLQ retry or delete, tokens, and settings are not available over MCP."
	}
	srv := mcpsdk.NewServer(&mcpsdk.Implementation{
		Name:    "lynx",
		Version: "0.1.0",
	}, &mcpsdk.ServerOptions{
		Instructions: instructions,
	})
	srv.AddTool(&mcpsdk.Tool{
		Name:        "list_events",
		Description: "List recent Events",
		InputSchema: mcpEmptyInputSchema(),
	}, a.mcpListEvents)
	srv.AddTool(&mcpsdk.Tool{
		Name:        "list_pipelines",
		Description: "List pipelines",
		InputSchema: mcpEmptyInputSchema(),
	}, a.mcpListPipelines)
	srv.AddTool(&mcpsdk.Tool{
		Name:        "get_event",
		Description: "Fetch one Event and its complete RawEvent payload (not a truncated preview). Pass the Event id, or raw_event_id from a run or DLQ entry.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"id":           map[string]any{"type": "string", "description": "Event id (also accepted as event_id)"},
				"raw_event_id": map[string]any{"type": "string", "description": "RawEvent id, when the Event id is not known"},
			},
		},
	}, a.mcpGetEvent)
	srv.AddTool(&mcpsdk.Tool{
		Name:        "list_pipeline_runs",
		Description: "List recorded pipeline runs, newest first. Filter by pipeline name and status (ok, failed, stopped, suppressed). Read-only; does not change pipelines or rerun work.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name":              map[string]any{"type": "string", "description": "Pipeline name (also accepted as pipeline or id). Omit to list runs for every pipeline."},
				"status":            map[string]any{"type": "string", "description": "ok, failed, stopped, or suppressed"},
				"limit":             map[string]any{"type": "integer", "description": "Page size (default 20, max 50)"},
				"cursor_id":         map[string]any{"type": "string", "description": "ID of the last run from the previous page; pass with cursor_created_at"},
				"cursor_created_at": map[string]any{"type": "string", "description": "RFC3339 created_at of the last run from the previous page; pass with cursor_id"},
			},
		},
	}, a.mcpListPipelineRuns)
	srv.AddTool(&mcpsdk.Tool{
		Name:        "list_dlq_entries",
		Description: "List pipeline dead-letter entries, newest first. Filter by pipeline name. Read-only; does not retry or delete entries.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name":   map[string]any{"type": "string", "description": "Pipeline name (also accepted as pipeline or id). Omit to list every entry."},
				"limit":  map[string]any{"type": "integer", "description": "Page size (default 20, max 50)"},
				"cursor": map[string]any{"type": "string", "description": "Redis stream id of the last entry from the previous page (also accepted as before_id)"},
			},
		},
	}, a.mcpListDLQEntries)
	srv.AddTool(&mcpsdk.Tool{
		Name:        "summarize_events",
		Description: "Count Events in a time window by type, source, and severity, plus a short latest-error sample without payloads. Default window is the last 24 hours. Optional since/until (RFC3339); the window must be at most 7 days.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"since": map[string]any{"type": "string", "description": "Window start (RFC3339). Default: until minus 24 hours."},
				"until": map[string]any{"type": "string", "description": "Window end (RFC3339). Default: now."},
			},
		},
	}, a.mcpSummarizeEvents)
	srv.AddTool(&mcpsdk.Tool{
		Name:        "dry_run_pipeline",
		Description: "Read-only try-run of a stored pipeline against a historical RawEvent. Matches the panel try-run with live delivery off: templates and HTTP policy are evaluated, nothing is sent, and no pipeline_runs or DLQ rows are written. Does not change pipeline definitions.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name":         map[string]any{"type": "string", "description": "Pipeline name (also accepted as pipeline or id)"},
				"raw_event_id": map[string]any{"type": "string", "description": "Stored RawEvent id to evaluate against"},
				"mode":         map[string]any{"type": "string", "description": "through (default) or only, matching the panel try-run"},
				"step_index":   map[string]any{"type": "integer", "description": "0-based inclusive target step; out of range means the last step"},
			},
			"required": []string{"name", "raw_event_id"},
		},
	}, a.mcpDryRunPipeline)
	if !store.IsReadAPIToken(scope) {
		srv.AddTool(&mcpsdk.Tool{
			Name:        "trigger_pipeline",
			Description: "Load a RawEvent by id and run one named enabled pipeline. Natural ingest still runs every matching enabled pipeline. This is the only MCP tool that writes; it does not edit pipeline definitions.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"raw_event_id": map[string]any{"type": "string", "description": "RawEvent id"},
					"name":         map[string]any{"type": "string", "description": "Pipeline name (also accepted as pipeline or id)"},
				},
				"required": []string{"raw_event_id", "name"},
			},
		}, a.mcpTriggerPipelineTool)
	}
	return srv
}

func mcpEmptyInputSchema() map[string]any {
	return map[string]any{"type": "object", "properties": map[string]any{}}
}

func (a *App) mcpListEvents(ctx context.Context, _ *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	until := time.Now().UTC()
	since := until.AddDate(0, 0, -a.cfg.Panel.DefaultDays)
	items, err := a.store.ListEvents(ctx, event.ListEventsQuery{Since: since, Until: until, Limit: 20})
	if err != nil {
		flog.Module("mcp").Error().Err(err).Str("tool", "list_events").Msg("mcp tool failed")
		return mcpToolError("list events: " + err.Error()), nil
	}
	return mcpToolOK(map[string]any{"events": items})
}

func (a *App) mcpListPipelines(ctx context.Context, _ *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	items, err := a.store.ListPipelines(ctx)
	if err != nil {
		flog.Module("mcp").Error().Err(err).Str("tool", "list_pipelines").Msg("mcp tool failed")
		return mcpToolError("list pipelines: " + err.Error()), nil
	}
	return mcpToolOK(map[string]any{"pipelines": items})
}

func parseMCPTriggerPipelineArgs(raw []byte) (rawEventID, name, errMsg string) {
	var args struct {
		RawEventID string `json:"raw_event_id"`
		Name       string `json:"name"`
		Pipeline   string `json:"pipeline"`
		ID         string `json:"id"`
	}
	if len(raw) > 0 {
		if err := sonic.Unmarshal(raw, &args); err != nil {
			return "", "", "arguments must be a JSON object"
		}
	}
	if args.RawEventID == "" {
		return "", "", "raw_event_id required"
	}
	name = mcpPipelineName(args.Name, args.Pipeline, args.ID)
	if name == "" {
		return args.RawEventID, "", "pipeline name required"
	}
	return args.RawEventID, name, ""
}

func mcpPipelineName(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func (a *App) mcpTriggerPipelineTool(ctx context.Context, req *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	if store.IsReadAPIToken(mcpTokenScope(ctx)) {
		return mcpToolError("read-only token cannot trigger pipelines"), nil
	}
	var raw []byte
	if req != nil && req.Params != nil {
		raw = req.Params.Arguments
	}
	rawEventID, name, errMsg := parseMCPTriggerPipelineArgs(raw)
	if errMsg != "" {
		return mcpToolError(errMsg), nil
	}
	re, def, errMsg := a.lookupTriggerPipeline(ctx, rawEventID, name)
	if errMsg != "" {
		return mcpToolError(errMsg), nil
	}
	if a.runner == nil {
		return mcpToolError("pipeline runner unavailable"), nil
	}
	result, err := a.runner.TriggerDefinition(ctx, *def, *re)
	if err != nil {
		return mcpTriggerDefinitionError(err, rawEventID, name), nil
	}
	return a.mcpTriggerPipelineResult(ctx, rawEventID, name, result)
}

func (a *App) lookupTriggerPipeline(ctx context.Context, rawEventID, name string) (*event.RawEvent, *pipeline.Definition, string) {
	re, err := a.store.GetRawEvent(ctx, rawEventID)
	if err != nil {
		flog.Module("mcp").Error().Err(err).Str("tool", "trigger_pipeline").Str("raw_event_id", rawEventID).Msg("mcp tool failed")
		return nil, nil, "get raw event: " + err.Error()
	}
	if re == nil {
		flog.Module("mcp").Warn().Str("tool", "trigger_pipeline").Str("raw_event_id", rawEventID).Msg("mcp raw event not found")
		return nil, nil, "raw event not found"
	}
	def, err := a.store.GetPipelineByName(ctx, name)
	if err != nil {
		flog.Module("mcp").Error().Err(err).Str("tool", "trigger_pipeline").Str("pipeline", name).Msg("mcp tool failed")
		return nil, nil, "get pipeline: " + err.Error()
	}
	if def == nil {
		flog.Module("mcp").Warn().Str("tool", "trigger_pipeline").Str("pipeline", name).Msg("mcp pipeline not found")
		return nil, nil, "pipeline not found"
	}
	return re, def, ""
}

func mcpTriggerDefinitionError(err error, rawEventID, name string) *mcpsdk.CallToolResult {
	switch {
	case errors.Is(err, pipeline.ErrPipelineNotEnabled):
		return mcpToolError("pipeline not enabled")
	case errors.Is(err, pipeline.ErrPipelineTriggerMismatch):
		return mcpToolError("pipeline trigger does not match raw event")
	default:
		flog.Module("mcp").Error().Err(err).Str("tool", "trigger_pipeline").Str("raw_event_id", rawEventID).Str("pipeline", name).Msg("mcp tool failed")
		return mcpToolError("run pipeline: " + err.Error())
	}
}

func (a *App) mcpTriggerPipelineResult(ctx context.Context, rawEventID, name string, result pipeline.HandleResult) (*mcpsdk.CallToolResult, error) {
	failed := make([]map[string]any, 0, len(result.Failed))
	for _, f := range result.Failed {
		failMsg := ""
		if f.Err != nil {
			failMsg = f.Err.Error()
		}
		failed = append(failed, map[string]any{"pipeline": f.PipelineName, "error": failMsg})
		if a.outbox != nil {
			if derr := a.outbox.PublishDLQ(ctx, f.PipelineName, f.RawEventID, failMsg); derr != nil {
				flog.Module("mcp").Error().Err(derr).Str("tool", "trigger_pipeline").Str("pipeline", f.PipelineName).Msg("mcp publish dlq failed")
				return mcpToolError("publish dlq: " + derr.Error()), nil
			}
		}
	}
	flog.Module("mcp").Info().Str("tool", "trigger_pipeline").Str("raw_event_id", rawEventID).Str("pipeline", name).Int("failed", len(failed)).Msg("mcp pipeline run triggered")
	return mcpToolOK(map[string]any{"ok": true, "raw_event_id": rawEventID, "pipeline": name, "failed": failed})
}

// mcpToolOK marshals payload as both the text content and structured content.
func mcpToolOK(payload map[string]any) (*mcpsdk.CallToolResult, error) {
	raw, err := sonic.Marshal(payload)
	if err != nil {
		return mcpToolError("marshal result: " + err.Error()), nil
	}
	return &mcpsdk.CallToolResult{
		Content:           []mcpsdk.Content{&mcpsdk.TextContent{Text: string(raw)}},
		StructuredContent: payload,
	}, nil
}

func mcpToolError(msg string) *mcpsdk.CallToolResult {
	return &mcpsdk.CallToolResult{
		Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: msg}},
		IsError: true,
	}
}
