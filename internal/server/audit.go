package server

import (
	"context"

	"github.com/gofiber/fiber/v3"
	"github.com/sysatom/lynx/internal/store"
	"github.com/sysatom/lynx/pkg/flog"
)

// insertAuditEvent persists one audit row. Tests may replace this to
// simulate a store failure without opening Postgres; production keeps
// the default below.
var insertAuditEvent = func(s *store.Store, ctx context.Context, ev store.AuditEvent) error {
	return s.InsertAuditEvent(ctx, ev)
}

func (a *App) recordAudit(c fiber.Ctx, ev store.AuditEvent) {
	if ev.ActorID == "" {
		ev.ActorID, _ = c.Locals("user_id").(string)
	}
	if ev.Result == "" {
		ev.Result = store.AuditResultSuccess
	}
	ev.IP = c.IP()
	ev.UserAgent = c.Get("User-Agent")
	if err := insertAuditEvent(a.store, c.Context(), ev); err != nil {
		flog.Module("audit").Error().Err(err).Str("action", ev.Action).Msg("failed to record audit event")
	}
}
