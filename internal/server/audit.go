package server

import (
	"github.com/gofiber/fiber/v3"
	"github.com/sysatom/lynx/internal/store"
	"github.com/sysatom/lynx/pkg/flog"
)

func (a *App) recordAudit(c fiber.Ctx, ev store.AuditEvent) {
	if ev.ActorID == "" {
		ev.ActorID, _ = c.Locals("user_id").(string)
	}
	if ev.Result == "" {
		ev.Result = store.AuditResultSuccess
	}
	ev.IP = c.IP()
	ev.UserAgent = c.Get("User-Agent")
	if err := a.store.InsertAuditEvent(c.Context(), ev); err != nil {
		flog.Module("audit").Error().Err(err).Str("action", ev.Action).Msg("failed to record audit event")
	}
}
