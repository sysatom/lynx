package server

import (
	"time"

	"github.com/bytedance/sonic"
	"github.com/gofiber/fiber/v3"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/flog"
	"github.com/sysatom/lynx/pkg/pipeline"
)

func (a *App) handleListEventsAPI(c fiber.Ctx) error {
	until := time.Now().UTC()
	since := until.AddDate(0, 0, -a.cfg.Panel.DefaultDays)
	items, err := a.store.ListEvents(c.Context(), event.ListEventsQuery{
		Since: since,
		Until: until,
		Limit: 50,
	})
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"events": items})
}

func (a *App) handleMarkRead(c fiber.Ctx) error {
	if err := a.store.UpdateEventStatus(c.Context(), c.Params("id"), event.EventStatusRead); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"ok": true})
}

func (a *App) handleStatsAPI(c fiber.Ctx) error {
	until := time.Now().UTC()
	since := until.AddDate(0, 0, -a.cfg.Panel.DefaultDays)
	rows, err := a.store.ListRollups(c.Context(), since, until)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"rollups": rows})
}

func (a *App) handleListPipelinesAPI(c fiber.Ctx) error {
	items, err := a.store.ListPipelines(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"pipelines": items})
}

func (a *App) handleSavePipelineAPI(c fiber.Ctx) error {
	var def pipeline.Definition
	if err := sonic.Unmarshal(c.Body(), &def); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid pipeline")
	}
	if def.Name == "" {
		return fiber.NewError(fiber.StatusBadRequest, "name required")
	}
	if err := validatePipelineSteps(def); err != nil {
		return err
	}
	if err := a.store.SavePipeline(c.Context(), def); err != nil {
		return err
	}
	flog.Module("pipeline").Info().Str("pipeline", def.Name).Bool("enabled", def.Enabled).Int("steps", len(def.Steps)).Msg("pipeline saved")
	return c.JSON(fiber.Map{"ok": true})
}

func (a *App) handleNotificationsAPI(c fiber.Ctx) error {
	items, err := a.store.ListNotifications(c.Context(), 50)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"notifications": items})
}

func (a *App) handleSaveNotifyChannel(c fiber.Ctx) error {
	var body struct {
		Name    string `json:"name"`
		Kind    string `json:"kind"`
		Config  any    `json:"config"`
		Enabled bool   `json:"enabled"`
	}
	if err := sonic.Unmarshal(c.Body(), &body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	cfg, err := sonic.Marshal(body.Config)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid config")
	}
	if err := a.store.SaveNotifyChannel(c.Context(), "", body.Name, body.Kind, cfg, body.Enabled); err != nil {
		return err
	}
	flog.Module("server").Info().Str("channel", body.Name).Str("kind", body.Kind).Bool("enabled", body.Enabled).Msg("notify channel saved")
	return c.JSON(fiber.Map{"ok": true})
}
