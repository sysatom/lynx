package server

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/gofiber/fiber/v3"
	"github.com/sysatom/lynx/internal/views"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/flog"
	"github.com/sysatom/lynx/pkg/version"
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

func toEventRows(items []event.Event, rawByID map[string]event.RawEvent) []views.EventRow {
	rows := make([]views.EventRow, 0, len(items))
	for _, e := range items {
		row := views.EventRow{
			ID: e.ID, Source: e.Source, Icon: event.IconForSource(e.Source), Title: e.Title, Type: e.Type,
			Severity: string(e.Severity), Status: string(e.Status), OccurredAt: e.OccurredAt,
		}
		if raw, ok := rawByID[e.RawEventID]; ok {
			row.UpstreamURL = event.UpstreamURL(e.Source, e.Type, raw.Payload)
		}
		rows = append(rows, row)
	}
	return rows
}

func rawEventIDs(items []event.Event) []string {
	ids := make([]string, 0, len(items))
	for _, e := range items {
		if e.RawEventID != "" {
			ids = append(ids, e.RawEventID)
		}
	}
	return ids
}

// parseEventFilter reads the events search and filter query parameters.
// Unknown severity or status values are ignored rather than rejected, so a
// hand-edited URL still renders the unfiltered dimension.
func parseEventFilter(c fiber.Ctx) views.EventFilter {
	f := views.EventFilter{
		Search:   strings.TrimSpace(c.Query("q")),
		Type:     strings.TrimSpace(c.Query("type")),
		Source:   strings.TrimSpace(c.Query("source")),
		Severity: strings.TrimSpace(c.Query("severity")),
		Status:   strings.TrimSpace(c.Query("status")),
		Group:    views.NormalizeEventGroup(c.Query("group")),
		Hidden:   views.ParseHiddenGroups(c.Query("hide")),
	}
	if !slices.Contains(views.EventSeverities(), f.Severity) {
		f.Severity = ""
	}
	if !slices.Contains(views.EventStatuses(), f.Status) {
		f.Status = ""
	}
	if f.Group == "" {
		f.Hidden = nil
	}
	return f
}

func parsePage(c fiber.Ctx) int {
	page, err := strconv.Atoi(c.Query("page"))
	if err != nil || page < 1 {
		return 1
	}
	return page
}

func (a *App) eventsPageData(c fiber.Ctx) (views.EventsPageData, error) {
	until := time.Now().UTC()
	since := until.AddDate(0, 0, -a.cfg.Panel.DefaultDays)
	filter := parseEventFilter(c)
	page := parsePage(c)
	query := event.ListEventsQuery{
		Since:    since,
		Until:    until,
		Type:     filter.Type,
		Source:   filter.Source,
		Severity: event.Severity(filter.Severity),
		Status:   event.EventStatus(filter.Status),
		Search:   filter.Search,
		Limit:    eventsPageLimit,
	}
	total, err := a.store.CountEventsMatching(c.Context(), query)
	if err != nil {
		return views.EventsPageData{}, err
	}
	totalPages := int((total + eventsPageLimit - 1) / eventsPageLimit)
	if totalPages < 1 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
	}
	query.Offset = (page - 1) * eventsPageLimit
	items, err := a.store.ListEvents(c.Context(), query)
	if err != nil {
		return views.EventsPageData{}, err
	}
	types, err := a.store.ListEventTypes(c.Context(), since, until)
	if err != nil {
		return views.EventsPageData{}, err
	}
	sources, err := a.store.ListEventSources(c.Context(), since, until)
	if err != nil {
		return views.EventsPageData{}, err
	}
	types = views.EnsureFilterOption(types, filter.Type)
	sources = views.EnsureFilterOption(sources, filter.Source)
	var groupCounts map[string]int64
	if filter.Group != "" {
		groupCounts, err = a.store.CountEventsGrouped(c.Context(), query, filter.Group)
		if err != nil {
			return views.EventsPageData{}, err
		}
	}
	rawByID, err := a.store.GetRawEvents(c.Context(), rawEventIDs(items))
	if err != nil {
		return views.EventsPageData{}, err
	}
	data := views.EventsPageData{
		CSRFToken:   csrfFromLocals(c),
		Rows:        toEventRows(items, rawByID),
		Filter:      filter,
		Types:       types,
		Sources:     sources,
		GroupCounts: groupCounts,
		Page:        page,
		PageSize:    eventsPageLimit,
		TotalPages:  totalPages,
		Total:       total,
		Pages:       views.EventPageLinks(filter, page, totalPages),
	}
	if page > 1 {
		data.PrevURL = views.EventsURL(filter, page-1)
	}
	if page < totalPages {
		data.NextURL = views.EventsURL(filter, page+1)
	}
	return data, nil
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

func (a *App) handleAboutPage(c fiber.Ctx) error {
	return a.render(c, views.AboutPage(csrfFromLocals(c), version.String()))
}

func (a *App) handleEventsPage(c fiber.Ctx) error {
	data, err := a.eventsPageData(c)
	if err != nil {
		return err
	}
	// Filter, chip, type-link, and pagination requests refresh the panel
	// (form plus results) so the controls stay in sync with the URL.
	if c.Get("HX-Request") == "true" {
		return a.render(c, views.EventsPanel(data))
	}
	return a.render(c, views.EventsPage(data))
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
	raw, err := a.store.GetRawEvent(c.Context(), ev.RawEventID)
	if err != nil {
		return err
	}
	payload := ""
	upstream := ""
	if raw != nil {
		payload = prettyJSON(raw.Payload)
		upstream = event.UpstreamURL(ev.Source, ev.Type, raw.Payload)
	}
	return a.render(c, views.EventDetailPage(views.EventDetailData{
		CSRFToken:   csrfFromLocals(c),
		ID:          ev.ID,
		Title:       ev.Title,
		Type:        ev.Type,
		Severity:    string(ev.Severity),
		Source:      ev.Source,
		Icon:        event.IconForSource(ev.Source),
		UpstreamURL: upstream,
		RawEventID:  ev.RawEventID,
		Payload:     payload,
		OccurredAt:  ev.OccurredAt,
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
	return a.render(c, views.StatsPage(views.StatsPageData{
		CSRFToken:   csrfFromLocals(c),
		Rows:        rows,
		DetailsPage: parsePage(c),
	}))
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
			Name: p.Name, Enabled: p.Enabled, TriggerType: p.Trigger.Type, TriggerSeverity: p.Trigger.Severity, Steps: len(p.Steps),
			Runs: summary.Total, FailedRuns: summary.Failed, StoppedRuns: summary.Stopped, SuppressedRuns: summary.Suppressed,
			LastRunAt: summary.LastRunAt, LastRunStatus: summary.LastStatus,
		})
	}
	var dlqDepth int64
	if a.outbox != nil {
		dlqDepth, err = a.outbox.DLQDepth(c.Context())
		if err != nil {
			return err
		}
	}
	return a.render(c, views.PipelinesPage(views.PipelinesPageData{
		CSRFToken:      csrfFromLocals(c),
		Rows:           rows,
		TotalPipelines: len(items),
		DLQDepth:       dlqDepth,
		Summary: views.RunSummary{
			Total: total.Total, Successful: total.Successful, Failed: total.Failed, Stopped: total.Stopped, Suppressed: total.Suppressed,
		},
	}))
}

func (a *App) handleNotificationsPage(c fiber.Ctx) error {
	items, err := a.store.ListNotifications(c.Context(), 50)
	if err != nil {
		return err
	}
	channels, err := a.store.ListNotifyChannels(c.Context())
	if err != nil {
		return err
	}
	rows := make([]views.NotificationRow, 0, len(items))
	unread := 0
	for _, n := range items {
		rows = append(rows, views.NotificationRow{
			ID: n.ID, Title: n.Title, Body: n.Body, Read: n.Read, CreatedAt: n.CreatedAt,
		})
		if !n.Read {
			unread++
		}
	}
	channelRows := make([]views.NotifyChannelRow, 0, len(channels))
	for _, ch := range channels {
		redacted := views.RedactNotifyChannelConfig(ch.Kind, ch.Config)
		channelRows = append(channelRows, views.NotifyChannelRow{
			ID:          ch.ID,
			Name:        ch.Name,
			Kind:        ch.Kind,
			Summary:     views.NotifyChannelSummary(ch.Kind, ch.Config),
			ConfigJSON:  string(redacted),
			Enabled:     ch.Enabled,
			HasPassword: views.NotifyChannelHasPassword(ch.Kind, ch.Config),
		})
	}
	settings, err := a.store.GetNotifySettings(c.Context())
	if err != nil {
		return err
	}
	held, err := a.store.CountNotifyHolds(c.Context())
	if err != nil {
		return err
	}
	return a.render(c, views.NotificationsPage(views.NotificationsPageData{
		CSRFToken:   csrfFromLocals(c),
		Channels:    channelRows,
		Rows:        rows,
		UnreadCount: unread,
		Settings: views.NotifySettingsView{
			QuietEnabled:   settings.QuietEnabled,
			QuietStart:     settings.QuietStart,
			QuietEnd:       settings.QuietEnd,
			Timezone:       settings.Timezone,
			StormEnabled:   settings.StormEnabled,
			StormWindowSec: settings.StormWindowSec,
			StormMax:       settings.StormMax,
			HeldCount:      held,
		},
	}))
}

func (a *App) handleHealthPage(c fiber.Ctx) error {
	pgUp, redisUp := a.dependencyFlags(c)
	var depth, dlqDepth, rawN, evN int64
	if redisUp && a.outbox != nil {
		if n, err := a.outbox.QueueDepth(c.Context()); err == nil {
			depth = n
		}
		if n, err := a.outbox.DLQDepth(c.Context()); err == nil {
			dlqDepth = n
		}
	}
	if pgUp {
		if n, err := a.store.CountRawEvents(c.Context()); err == nil {
			rawN = n
		}
		if n, err := a.store.CountEvents(c.Context()); err == nil {
			evN = n
		}
	}
	errRows := make([]views.HealthErrorRow, 0)
	for _, entry := range flog.RecentErrors() {
		errRows = append(errRows, views.HealthErrorRow{
			Time: entry.Time, Message: entry.Message, Caller: entry.Caller,
		})
	}
	return a.render(c, views.HealthPage(views.HealthPageData{
		CSRFToken:     csrfFromLocals(c),
		OutboxDepth:   depth,
		DLQDepth:      dlqDepth,
		RawEvents:     rawN,
		Events:        evN,
		RecentErrors:  errRows,
		GeneratedAt:   time.Now(),
		PostgresUp:    boolPtr(pgUp),
		RedisStreamUp: boolPtr(redisUp),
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
			ID: t.ID, Name: t.Name, Note: t.Note, Scope: t.Scope, AllowedSources: t.AllowedSources,
			CreatedAt: t.CreatedAt, LastUsedAt: t.LastUsedAt,
		})
	}
	return a.render(c, views.AuthPage(views.AuthPageData{CSRFToken: csrfFromLocals(c), Tokens: rows}))
}
