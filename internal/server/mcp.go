package server

import (
	"time"

	"github.com/bytedance/sonic"
	"github.com/gofiber/fiber/v3"
	"github.com/sysatom/lynx/pkg/event"
)

var mcpTools = []fiber.Map{
	{"name": "list_events", "description": "List recent Events"},
	{"name": "list_pipelines", "description": "List pipelines"},
	{"name": "trigger_pipeline", "description": "Load a RawEvent by id and run matching pipelines", "params": []string{"raw_event_id"}},
}

// Minimal JSON-RPC-ish MCP surface for external agents.
func (a *App) handleMCP(c fiber.Ctx) error {
	if c.Method() == fiber.MethodGet {
		return c.JSON(fiber.Map{
			"name":    "lynx",
			"version": "0.1.0",
			"tools":   mcpTools,
		})
	}
	var req struct {
		Method string         `json:"method"`
		Params map[string]any `json:"params"`
	}
	if err := sonic.Unmarshal(c.Body(), &req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid json")
	}
	switch req.Method {
	case "tools/list":
		return c.JSON(fiber.Map{"tools": mcpTools})
	case "tools/call":
		name, _ := req.Params["name"].(string)
		switch name {
		case "list_events":
			until := time.Now().UTC()
			since := until.AddDate(0, 0, -a.cfg.Panel.DefaultDays)
			items, err := a.store.ListEvents(c.Context(), event.ListEventsQuery{Since: since, Until: until, Limit: 20})
			if err != nil {
				return err
			}
			return c.JSON(fiber.Map{"content": items})
		case "list_pipelines":
			items, err := a.store.ListPipelines(c.Context())
			if err != nil {
				return err
			}
			return c.JSON(fiber.Map{"content": items})
		case "trigger_pipeline":
			return a.mcpTriggerPipeline(c, req.Params)
		default:
			return fiber.NewError(fiber.StatusBadRequest, "unknown tool")
		}
	default:
		return fiber.NewError(fiber.StatusBadRequest, "unknown method")
	}
}

func (a *App) mcpTriggerPipeline(c fiber.Ctx, params map[string]any) error {
	id := mcpStringParam(params, "raw_event_id")
	if id == "" {
		return fiber.NewError(fiber.StatusBadRequest, "raw_event_id required")
	}
	re, err := a.store.GetRawEvent(c.Context(), id)
	if err != nil {
		return err
	}
	if re == nil {
		return fiber.NewError(fiber.StatusNotFound, "raw event not found")
	}
	if a.runner == nil {
		return fiber.NewError(fiber.StatusInternalServerError, "pipeline runner unavailable")
	}
	result, err := a.runner.HandleRawEvent(c.Context(), *re)
	if err != nil {
		return err
	}
	failed := make([]fiber.Map, 0, len(result.Failed))
	for _, f := range result.Failed {
		errMsg := ""
		if f.Err != nil {
			errMsg = f.Err.Error()
		}
		failed = append(failed, fiber.Map{"pipeline": f.PipelineName, "error": errMsg})
		if a.outbox != nil {
			if derr := a.outbox.PublishDLQ(c.Context(), f.PipelineName, f.RawEventID, errMsg); derr != nil {
				return derr
			}
		}
	}
	return c.JSON(fiber.Map{"ok": true, "raw_event_id": id, "failed": failed})
}

func mcpStringParam(params map[string]any, key string) string {
	if v, ok := params[key].(string); ok && v != "" {
		return v
	}
	args, _ := params["arguments"].(map[string]any)
	if args == nil {
		return ""
	}
	v, _ := args[key].(string)
	return v
}
