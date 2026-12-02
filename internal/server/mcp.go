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
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/flog"
	"github.com/sysatom/lynx/pkg/pipeline"
)

// handleMCP serves the MCP surface via the official Go SDK's Streamable
// HTTP transport (stateless), behind the ingest-token-or-session middleware.
// The SDK handles initialize / tools/list / tools/call JSON-RPC; Lynx only
// registers its three tools.
func (a *App) handleMCP(c fiber.Ctx) error {
	switch c.Method() {
	case http.MethodGet, http.MethodDelete:
		return fiber.NewError(fiber.StatusMethodNotAllowed, "MCP Streamable HTTP requires POST")
	}
	handler := mcpsdk.NewStreamableHTTPHandler(func(*http.Request) *mcpsdk.Server {
		return a.newMCPServer()
	}, &mcpsdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	return adaptor.HTTPHandler(handler)(c)
}

func (a *App) newMCPServer() *mcpsdk.Server {
	srv := mcpsdk.NewServer(&mcpsdk.Implementation{
		Name:    "lynx",
		Version: "0.1.0",
	}, &mcpsdk.ServerOptions{
		Instructions: "Lynx event hub. Tools list projected Events and pipelines, and re-run one named pipeline for a stored RawEvent.",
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
		Name:        "trigger_pipeline",
		Description: "Load a RawEvent by id and run one named enabled pipeline. Natural ingest still runs every matching enabled pipeline.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"raw_event_id": map[string]any{"type": "string", "description": "RawEvent id"},
				"name":         map[string]any{"type": "string", "description": "Pipeline name (also accepted as pipeline or id)"},
			},
			"required": []string{"raw_event_id", "name"},
		},
	}, a.mcpTriggerPipelineTool)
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
