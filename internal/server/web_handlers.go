package server

import (
	"fmt"
	"html"
	"time"

	"github.com/a-h/templ"
	"github.com/gofiber/fiber/v3"
	"github.com/sysatom/lynx/internal/views"
	"github.com/sysatom/lynx/pkg/event"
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
	body := fmt.Sprintf(`<h1 class="text-2xl font-semibold mb-2">%s</h1>
<p class="opacity-70">%s · %s · %s</p>
<p class="mt-4"><span class="badge">%s</span></p>
<p class="mt-4 text-sm">RawEvent: <code>%s</code></p>`,
		html.EscapeString(ev.Title), html.EscapeString(ev.Type), html.EscapeString(string(ev.Severity)),
		ev.OccurredAt.Format(time.RFC3339), html.EscapeString(ev.Icon), html.EscapeString(ev.RawEventID))
	return a.render(c, views.SimplePage("Event", csrfFromLocals(c), body))
}

func (a *App) handleStatsPage(c fiber.Ctx) error {
	until := time.Now().UTC()
	since := until.AddDate(0, 0, -a.cfg.Panel.DefaultDays)
	rows, err := a.store.ListRollups(c.Context(), since, until)
	if err != nil {
		return err
	}
	body := `<h1 class="text-2xl font-semibold mb-4">Stats</h1><table class="table bg-base-100"><thead><tr><th>Bucket</th><th>Type</th><th>Source</th><th>Severity</th><th>Count</th></tr></thead><tbody>`
	for _, r := range rows {
		body += fmt.Sprintf("<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%d</td></tr>",
			r.Bucket.Format(time.RFC3339), html.EscapeString(r.Type), html.EscapeString(r.Source), html.EscapeString(string(r.Severity)), r.Count)
	}
	body += `</tbody></table>`
	return a.render(c, views.SimplePage("Stats", csrfFromLocals(c), body))
}

func (a *App) handlePipelinesPage(c fiber.Ctx) error {
	items, err := a.store.ListPipelines(c.Context())
	if err != nil {
		return err
	}
	body := `<h1 class="text-2xl font-semibold mb-4">Pipelines</h1><ul class="menu bg-base-100 rounded-box">`
	for _, p := range items {
		body += fmt.Sprintf("<li><span>%s (enabled=%v) trigger=%s steps=%d</span></li>",
			html.EscapeString(p.Name), p.Enabled, html.EscapeString(p.Trigger.Type), len(p.Steps))
	}
	body += `</ul><p class="text-sm mt-4 opacity-70">Manage via POST /api/v1/pipelines</p>`
	return a.render(c, views.SimplePage("Pipelines", csrfFromLocals(c), body))
}

func (a *App) handleNotificationsPage(c fiber.Ctx) error {
	items, err := a.store.ListNotifications(c.Context(), 50)
	if err != nil {
		return err
	}
	body := `<h1 class="text-2xl font-semibold mb-4">Notifications</h1><ul class="space-y-2">`
	for _, n := range items {
		body += fmt.Sprintf(`<li class="card bg-base-100"><div class="card-body py-3"><h2 class="font-medium">%s</h2><p class="text-sm">%s</p></div></li>`,
			html.EscapeString(n.Title), html.EscapeString(n.Body))
	}
	body += `</ul>`
	return a.render(c, views.SimplePage("Notifications", csrfFromLocals(c), body))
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
	body := fmt.Sprintf(`<h1 class="text-2xl font-semibold mb-4">Health</h1>
<div class="stats shadow bg-base-100">
  <div class="stat"><div class="stat-title">Outbox depth</div><div class="stat-value text-lg">%d</div></div>
  <div class="stat"><div class="stat-title">RawEvents</div><div class="stat-value text-lg">%d</div></div>
  <div class="stat"><div class="stat-title">Events</div><div class="stat-value text-lg">%d</div></div>
</div>
<p class="mt-4 text-sm opacity-70">Do not port-forward Lynx to the public Internet without a TLS reverse proxy. Exporter status is inferred from ingest heartbeats, not local config.</p>
<p class="mt-2"><a class="link" href="/healthz">/healthz JSON</a></p>`, depth, rawN, evN)
	return a.render(c, views.SimplePage("Health", csrfFromLocals(c), body))
}

func (a *App) handleAuthPage(c fiber.Ctx) error {
	tokens, err := a.store.ListAPITokens(c.Context())
	if err != nil {
		return err
	}
	body := `<h1 class="text-2xl font-semibold mb-4">Auth</h1>
<p class="text-sm mb-4">Single user · TOTP required · ingest API tokens</p>
<ul class="menu bg-base-100 rounded-box">`
	for _, t := range tokens {
		body += fmt.Sprintf("<li><span>%s · %s</span></li>", html.EscapeString(t.Name), html.EscapeString(t.ID))
	}
	body += `</ul>
<p class="text-sm mt-4">Create token: <code>POST /api/v1/tokens</code>. Break-glass: see docs/developer-guide/break-glass.md.</p>`
	return a.render(c, views.SimplePage("Auth", csrfFromLocals(c), body))
}

func (a *App) handleOAuthPage(c fiber.Ctx) error {
	body := `<h1 class="text-2xl font-semibold mb-4">GitHub OAuth</h1>
<p class="text-sm opacity-70 mb-4">Requires HTTPS reverse proxy for callback and webhook. Configure github.* in lynx.yaml.</p>`
	if a.cfg.GitHub.Enabled {
		body += `<a class="btn btn-primary" href="/api/v1/oauth/github/start">Connect GitHub</a>`
	} else {
		body += `<div class="alert">GitHub integration disabled</div>`
	}
	return a.render(c, views.SimplePage("OAuth", csrfFromLocals(c), body))
}
