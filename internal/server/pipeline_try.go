package server

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/gofiber/fiber/v3"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/flog"
	"github.com/sysatom/lynx/pkg/pipeline"
)

type pipelineTryRequest struct {
	Definition pipeline.Definition `json:"definition"`
	RawEventID string              `json:"raw_event_id"`
	Payload    json.RawMessage     `json:"payload"`
	Type       string              `json:"type"`
	Source     string              `json:"source"`
	Title      string              `json:"title"`
	Mode       string              `json:"mode"`
	StepIndex  int                 `json:"step_index"`
	Deliver    bool                `json:"deliver"`
}

func (a *App) handleTryPipelineAPI(c fiber.Ctx) error {
	var req pipelineTryRequest
	if err := sonic.Unmarshal(c.Body(), &req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid try request")
	}
	name := c.Params("name")
	if req.Definition.Name == "" {
		req.Definition.Name = name
	}
	if req.Definition.Name != name {
		return fiber.NewError(fiber.StatusBadRequest, "definition name does not match this pipeline")
	}
	re, err := a.tryRawEvent(c, req)
	if err != nil {
		return err
	}
	opts := pipeline.TryOptions{
		Mode:      pipeline.NormalizeTryMode(req.Mode),
		StepIndex: req.StepIndex,
		Deliver:   req.Deliver,
	}
	out, err := a.runner.TrySteps(c.Context(), req.Definition.Steps, re, opts)
	if err != nil {
		return err
	}
	if req.Deliver {
		flog.Module("pipeline").Info().Str("pipeline", name).Bool("deliver", true).Msg("pipeline editor live try")
	}
	return c.JSON(out)
}

func (a *App) tryRawEvent(c fiber.Ctx, req pipelineTryRequest) (event.RawEvent, error) {
	if id := strings.TrimSpace(req.RawEventID); id != "" {
		re, err := a.store.GetRawEvent(c.Context(), id)
		if err != nil {
			return event.RawEvent{}, err
		}
		if re == nil {
			return event.RawEvent{}, fiber.NewError(fiber.StatusNotFound, "raw event not found")
		}
		return *re, nil
	}
	payload := []byte(req.Payload)
	if len(payload) == 0 || string(payload) == "null" {
		return event.RawEvent{}, fiber.NewError(fiber.StatusBadRequest, "choose a RawEvent or paste a payload JSON object")
	}
	var check any
	if err := sonic.Unmarshal(payload, &check); err != nil {
		return event.RawEvent{}, fiber.NewError(fiber.StatusBadRequest, "payload is not valid JSON")
	}
	if _, ok := check.(map[string]any); !ok {
		return event.RawEvent{}, fiber.NewError(fiber.StatusBadRequest, "payload must be a JSON object")
	}
	return event.RawEvent{
		ID:         "try",
		Type:       strings.TrimSpace(req.Type),
		Source:     strings.TrimSpace(req.Source),
		Title:      strings.TrimSpace(req.Title),
		Payload:    payload,
		OccurredAt: time.Now().UTC(),
	}, nil
}

type pipelineRetryRunRequest struct {
	RunID string `json:"run_id"`
}

func (a *App) handleRetryPipelineRun(c fiber.Ctx) error {
	var req pipelineRetryRunRequest
	if err := sonic.Unmarshal(c.Body(), &req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid retry request")
	}
	name := c.Params("name")
	runID := strings.TrimSpace(req.RunID)
	if runID == "" {
		return fiber.NewError(fiber.StatusBadRequest, "run_id required")
	}
	run, err := a.store.GetPipelineRun(c.Context(), runID)
	if err != nil {
		return err
	}
	if run == nil || run.PipelineName != name {
		return fiber.NewError(fiber.StatusNotFound, "run not found")
	}
	if run.Status != pipeline.RunStatusFailed {
		return fiber.NewError(fiber.StatusBadRequest, "only failed runs can be retried with the current definition")
	}
	def, err := a.store.GetPipelineByName(c.Context(), name)
	if err != nil {
		return err
	}
	if def == nil {
		return fiber.NewError(fiber.StatusNotFound, "pipeline not found")
	}
	re, err := a.store.GetRawEvent(c.Context(), run.RawEventID)
	if err != nil {
		return err
	}
	if re == nil {
		return fiber.NewError(fiber.StatusNotFound, "raw event not found")
	}
	if err := a.runner.RunDefinition(c.Context(), *def, *re); err != nil {
		flog.Module("pipeline").Warn().Str("pipeline", name).Str("raw_event_id", re.ID).Str("run_id", runID).Msg("pipeline run retry failed")
		return c.JSON(fiber.Map{"ok": false, "retried": true, "error": err.Error()})
	}
	flog.Module("pipeline").Info().Str("pipeline", name).Str("raw_event_id", re.ID).Str("run_id", runID).Msg("pipeline run retry succeeded")
	return c.JSON(fiber.Map{"ok": true})
}
