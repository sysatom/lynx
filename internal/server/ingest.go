package server

import (
	"sync"

	"github.com/bytedance/sonic"
	"github.com/gofiber/fiber/v3"
	"github.com/sysatom/lynx/pkg/auth"
	"github.com/sysatom/lynx/pkg/event"
	"golang.org/x/time/rate"
)

type ingestBody struct {
	Events []event.IngestItem `json:"events"`
}

var ingestLimiters sync.Map

func (a *App) requireIngestToken(c fiber.Ctx) error {
	plain := bearerToken(c)
	if plain == "" {
		return fiber.NewError(fiber.StatusUnauthorized, "missing bearer token")
	}
	hash := auth.HashAPIToken(plain)
	id, ok, err := a.store.LookupAPIToken(c.Context(), hash)
	if err != nil {
		return err
	}
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "invalid token")
	}
	c.Locals("token_id", id)
	limAny, _ := ingestLimiters.LoadOrStore(id, rate.NewLimiter(rate.Limit(a.cfg.Ingest.RatePerMinute/60.0), int(a.cfg.Ingest.RatePerMinute/10)+1))
	lim := limAny.(*rate.Limiter)
	if !lim.Allow() {
		return fiber.NewError(fiber.StatusTooManyRequests, "rate limit")
	}
	return c.Next()
}

func (a *App) handleIngest(c fiber.Ctx) error {
	var body ingestBody
	if err := sonic.Unmarshal(c.Body(), &body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid json")
	}
	if len(body.Events) == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "events required")
	}
	if len(body.Events) > a.cfg.Ingest.MaxBatch {
		return fiber.NewError(fiber.StatusBadRequest, "batch too large")
	}
	results, err := a.events.WriteRawEventBatch(c.Context(), body.Events)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	for _, item := range body.Events {
		if err := a.store.TouchHeartbeat(c.Context(), item.Source, item.ExternalID); err != nil {
			return err
		}
	}
	return c.JSON(fiber.Map{"results": results})
}
