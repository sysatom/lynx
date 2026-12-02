package server

import (
	"time"

	"github.com/a-h/templ"
	"github.com/gofiber/fiber/v3"
	"github.com/sysatom/lynx/internal/views"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/flog"
)

const eventsPageLimit = 50

func (*App) render(c fiber.Ctx, component templ.Component) error {
	c.Type("html")
	return component.Render(c.Context(), c.Response().BodyWriter())
}

func csrfFromLocals(c fiber.Ctx) string {
	for _, key := range []string{"csrf", "csrf_token", "csrf-token"} {
		if v, ok := c.Locals(key).(string); ok && v != "" {
			return v
		}
	}
	return ""
}

func toEventRows(items []event.Event) []views.EventRow {
	rows := make([]views.EventRow, 0, len(items))
	for _, e := range items {
		rows = append(rows, views.EventRow{
			ID: e.ID, Icon: e.Icon, Title: e.Title, Type: e.Type,
			Severity: string(e.Severity), Status: string(e.Status), OccurredAt: e.OccurredAt,
		})
	}
	return rows
}

func (a *App) listEventsPage(c fiber.Ctx, cursorTime *time.Time, cursorID string) ([]views.EventRow, string, bool, error) {
	until := time.Now().UTC()
	since := until.AddDate(0, 0, -a.cfg.Panel.DefaultDays)
	items, err := a.store.ListEvents(c.Context(), event.ListEventsQuery{
		Since:      since,
		Until:      until,
		CursorTime: cursorTime,
		CursorID:   cursorID,
		Limit:      eventsPageLimit,
	})
	if err != nil {
		return nil, "", false, err
	}
	rows := toEventRows(items)
	next, hasMore := views.NextCursorFromRows(rows, eventsPageLimit)
	return rows, next, hasMore, nil
}

func (a *App) handleLoginPage(c fiber.Ctx) error {
	u, err := a.store.GetUser(c.Context())
	if err != nil {
		return err
	}
	return a.render(c, views.LoginPage(csrfFromLocals(c), u == nil))
}

func (a *App) handleSetupPage(c fiber.Ctx) error {
	u, err := a.store.GetUser(c.Context())
	if err != nil {
		return err
	}
	if u != nil {
		return c.Redirect().To("/app/login")
	}
	return a.render(c, views.SetupPage(csrfFromLocals(c)))
}

// handleRoot sends the bare origin to the web UI entry; /app then forwards
// to Events when signed in or to the login page when not.
func (*App) handleRoot(c fiber.Ctx) error {
	return c.Redirect().To("/app/")
}

func (*App) handleHome(c fiber.Ctx) error {
	return c.Redirect().To("/app/events")
}

func (a *App) handleEventsPage(c fiber.Ctx) error {
	rows, next, hasMore, err := a.listEventsPage(c, nil, "")
	if err != nil {
		return err
	}
	return a.render(c, views.EventsPage(views.EventsPageData{
		CSRFToken:  csrfFromLocals(c),
		Rows:       rows,
		NextCursor: next,
		HasMore:    hasMore,
	}))
}

func (a *App) handleEventsRows(c fiber.Ctx) error {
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
	rows, next, hasMore, err := a.listEventsPage(c, &ct, cursorID)
	if err != nil {
		return err
	}
	return a.render(c, views.EventRowsFragment(views.EventsRowsData{
		Rows:       rows,
		NextCursor: next,
		HasMore:    hasMore,
	}))
}

func (a *App) handleEventDetailPage(c fiber.Ctx) error {
	ev, err := a.store.GetEvent(c.Context(), c.Params("id"))
	if err != nil {
		return err
	}
	if ev == nil {
		return fiber.NewError(fiber.StatusNotFound, "not found")
	}
	if err := a.store.UpdateEventStatus(c.Context(), ev.ID, event.EventStatusRead); err != nil {
		return err
	}
	return a.render(c, views.EventDetailPage(views.EventDetailData{
		CSRFToken:  csrfFromLocals(c),
		ID:         ev.ID,
		Title:      ev.Title,
		Type:       ev.Type,
		Severity:   string(ev.Severity),
		Icon:       ev.Icon,
		RawEventID: ev.RawEventID,
		OccurredAt: ev.OccurredAt,
	}))
}

func (a *App) handleStatsPage(c fiber.Ctx) error {
	until := time.Now().UTC()
	since := until.AddDate(0, 0, -a.cfg.Panel.DefaultDays)
	items, err := a.store.ListRollups(c.Context(), since, until)
	if err != nil {
		return err
	}
	rows := make([]views.StatRow, 0, len(items))
	for _, r := range items {
		rows = append(rows, views.StatRow{
			Bucket: r.Bucket, Type: r.Type, Source: r.Source,
			Severity: string(r.Severity), Count: r.Count,
		})
	}
	return a.render(c, views.StatsPage(views.StatsPageData{CSRFToken: csrfFromLocals(c), Rows: rows}))
}

func (a *App) handlePipelinesPage(c fiber.Ctx) error {
	items, err := a.store.ListPipelines(c.Context())
	if err != nil {
		return err
	}
	byPipeline, total, err := a.store.PipelineRunSummaries(c.Context())
	if err != nil {
		return err
	}
	rows := make([]views.PipelineRow, 0, len(items))
	for _, p := range items {
		summary := byPipeline[p.Name]
		rows = append(rows, views.PipelineRow{
			Name: p.Name, Enabled: p.Enabled, TriggerType: p.Trigger.Type, Steps: len(p.Steps),
			Runs: summary.Total, FailedRuns: summary.Failed,
			LastRunAt: summary.LastRunAt, LastRunStatus: summary.LastStatus,
		})
	}
	return a.render(c, views.PipelinesPage(views.PipelinesPageData{
		CSRFToken:      csrfFromLocals(c),
		Rows:           rows,
		TotalPipelines: len(items),
		Summary: views.RunSummary{
			Total: total.Total, Successful: total.Successful, Failed: total.Failed,
		},
	}))
}

func (a *App) handleNotificationsPage(c fiber.Ctx) error {
	items, err := a.store.ListNotifications(c.Context(), 50)
	if err != nil {
		return err
	}
	rows := make([]views.NotificationRow, 0, len(items))
	for _, n := range items {
		rows = append(rows, views.NotificationRow{
			Title: n.Title, Body: n.Body, Read: n.Read, CreatedAt: n.CreatedAt,
		})
	}
	return a.render(c, views.NotificationsPage(views.NotificationsPageData{CSRFToken: csrfFromLocals(c), Rows: rows}))
}

func (a *App) handleHealthPage(c fiber.Ctx) error {
	depth, err := a.outbox.QueueDepth(c.Context())
	if err != nil {
		return err
	}
	rawN, err := a.store.CountRawEvents(c.Context())
	if err != nil {
		return err
	}
	evN, err := a.store.CountEvents(c.Context())
	if err != nil {
		return err
	}
	errRows := make([]views.HealthErrorRow, 0)
	for _, entry := range flog.RecentErrors() {
		errRows = append(errRows, views.HealthErrorRow{
			Time: entry.Time, Message: entry.Message, Caller: entry.Caller,
		})
	}
	return a.render(c, views.HealthPage(views.HealthPageData{
		CSRFToken:    csrfFromLocals(c),
		OutboxDepth:  depth,
		RawEvents:    rawN,
		Events:       evN,
		RecentErrors: errRows,
	}))
}

func (a *App) handleAuthPage(c fiber.Ctx) error {
	tokens, err := a.store.ListAPITokens(c.Context())
	if err != nil {
		return err
	}
	rows := make([]views.TokenRow, 0, len(tokens))
	for _, t := range tokens {
		rows = append(rows, views.TokenRow{
			ID: t.ID, Name: t.Name, CreatedAt: t.CreatedAt, LastUsedAt: t.LastUsedAt,
		})
	}
	return a.render(c, views.AuthPage(views.AuthPageData{CSRFToken: csrfFromLocals(c), Tokens: rows}))
}

func (a *App) handleOAuthPage(c fiber.Ctx) error {
	return a.render(c, views.OAuthPage(views.OAuthPageData{
		CSRFToken: csrfFromLocals(c),
		Enabled:   a.cfg.Connectors.GitHub.Enabled,
	}))
}
