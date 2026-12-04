package server

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/sysatom/lynx/internal/store"
	views "github.com/sysatom/lynx/internal/views/pages"
)

const auditPageLimit = 50

func auditFilter(c fiber.Ctx) (action, result string) {
	return store.NormalizeAuditAction(c.Query("action")), store.NormalizeAuditResult(c.Query("result"))
}

func (a *App) handleAuditPage(c fiber.Ctx) error {
	action, result := auditFilter(c)
	rows, nextAt, nextID, hasMore, err := a.listAuditPage(c, action, result, nil, "")
	if err != nil {
		return err
	}
	return a.render(c, views.AuditPage(views.AuditPageData{
		CSRFToken:     csrfFromLocals(c),
		Action:        action,
		Result:        result,
		Rows:          rows,
		NextCursorAt:  nextAt,
		NextCursorID:  nextID,
		HasMore:       hasMore,
		RetentionDays: a.cfg.Retention.AuditDays,
	}))
}

func (a *App) handleAuditRows(c fiber.Ctx) error {
	action, result := auditFilter(c)
	cursorID := c.Query("cursor_id")
	cursorTimeRaw := c.Query("cursor_time")
	if cursorID == "" || cursorTimeRaw == "" {
		return fiber.NewError(fiber.StatusBadRequest, "cursor_time and cursor_id required")
	}
	cursorTime, err := time.Parse(time.RFC3339Nano, cursorTimeRaw)
	if err != nil {
		cursorTime, err = time.Parse(time.RFC3339, cursorTimeRaw)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "invalid cursor_time")
		}
	}
	ct := cursorTime.UTC()
	rows, nextAt, nextID, hasMore, err := a.listAuditPage(c, action, result, &ct, cursorID)
	if err != nil {
		return err
	}
	return a.render(c, views.AuditRowsFragment(views.AuditRowsData{
		Action:       action,
		Result:       result,
		Rows:         rows,
		NextCursorAt: nextAt,
		NextCursorID: nextID,
		HasMore:      hasMore,
	}))
}

func (a *App) listAuditPage(c fiber.Ctx, action, result string, cursorAt *time.Time, cursorID string) ([]views.AuditRow, string, string, bool, error) {
	items, err := a.store.ListAuditEvents(c.Context(), store.AuditListQuery{
		Action:   action,
		Result:   result,
		CursorAt: cursorAt,
		CursorID: cursorID,
		Limit:    auditPageLimit + 1,
	})
	if err != nil {
		return nil, "", "", false, err
	}
	hasMore := len(items) > auditPageLimit
	if hasMore {
		items = items[:auditPageLimit]
	}
	rows := make([]views.AuditRow, 0, len(items))
	for _, ev := range items {
		rows = append(rows, views.AuditRow{
			ID:         ev.ID,
			At:         ev.At,
			ActorID:    ev.ActorID,
			Action:     ev.Action,
			TargetType: ev.TargetType,
			TargetID:   ev.TargetID,
			TargetName: ev.TargetName,
			Result:     ev.Result,
			IP:         ev.IP,
			UserAgent:  ev.UserAgent,
			Context:    ev.Context,
		})
	}
	var nextAt, nextID string
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		nextAt = last.At.UTC().Format(time.RFC3339Nano)
		nextID = last.ID
	}
	return rows, nextAt, nextID, hasMore, nil
}
