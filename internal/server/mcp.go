package server

import (
	"context"
	"net/http"
	"time"

	"github.com/bytedance/sonic"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/flog"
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
		Instructions: "Lynx event hub. Tools list projected Events and pipelines, and re-run pipelines for a stored RawEvent.",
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
		Description: "Load a RawEvent by id and run matching pipelines",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"raw_event_id": map[string]any{"type": "string", "description": "RawEvent id"},
			},
			"required": []string{"raw_event_id"},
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

func (a *App) mcpTriggerPipelineTool(ctx context.Context, req *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	var args struct {
		RawEventID string `json:"raw_event_id"`
	}
	if req != nil && req.Params != nil && len(req.Params.Arguments) > 0 {
		if err := sonic.Unmarshal(req.Params.Arguments, &args); err != nil {
			return mcpToolError("arguments must be a JSON object"), nil
		}
	}
	if args.RawEventID == "" {
		return mcpToolError("raw_event_id required"), nil
	}
	re, err := a.store.GetRawEvent(ctx, args.RawEventID)
	if err != nil {
		flog.Module("mcp").Error().Err(err).Str("tool", "trigger_pipeline").Str("raw_event_id", args.RawEventID).Msg("mcp tool failed")
		return mcpToolError("get raw event: " + err.Error()), nil
	}
	if re == nil {
		flog.Module("mcp").Warn().Str("tool", "trigger_pipeline").Str("raw_event_id", args.RawEventID).Msg("mcp raw event not found")
		return mcpToolError("raw event not found"), nil
	}
	if a.runner == nil {
		return mcpToolError("pipeline runner unavailable"), nil
	}
	result, err := a.runner.HandleRawEvent(ctx, *re)
	if err != nil {
		flog.Module("mcp").Error().Err(err).Str("tool", "trigger_pipeline").Str("raw_event_id", args.RawEventID).Msg("mcp tool failed")
		return mcpToolError("run pipelines: " + err.Error()), nil
	}
	failed := make([]map[string]any, 0, len(result.Failed))
	for _, f := range result.Failed {
		errMsg := ""
		if f.Err != nil {
			errMsg = f.Err.Error()
		}
		failed = append(failed, map[string]any{"pipeline": f.PipelineName, "error": errMsg})
		if a.outbox != nil {
			if derr := a.outbox.PublishDLQ(ctx, f.PipelineName, f.RawEventID, errMsg); derr != nil {
				flog.Module("mcp").Error().Err(derr).Str("tool", "trigger_pipeline").Str("pipeline", f.PipelineName).Msg("mcp publish dlq failed")
				return mcpToolError("publish dlq: " + derr.Error()), nil
			}
		}
	}
	flog.Module("mcp").Info().Str("tool", "trigger_pipeline").Str("raw_event_id", args.RawEventID).Int("failed", len(failed)).Msg("mcp pipeline run triggered")
	return mcpToolOK(map[string]any{"ok": true, "raw_event_id": args.RawEventID, "failed": failed})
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
