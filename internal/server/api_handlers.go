package server

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"errors"
	"net/http"

	"github.com/bytedance/sonic"
	"github.com/gofiber/fiber/v3"
	"github.com/sysatom/lynx/internal/store"
	views "github.com/sysatom/lynx/internal/views/pages"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/flog"
	"github.com/sysatom/lynx/pkg/notify"
	"github.com/sysatom/lynx/pkg/pipeline"
)

const listEventsAPIMax = 50

func parseListEventsAPIQuery(limitRaw, severityRaw string) (int, event.Severity, error) {
	limit := listEventsAPIMax
	if raw := strings.TrimSpace(limitRaw); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return 0, "", fiber.NewError(fiber.StatusBadRequest, "limit must be a positive integer")
		}
		if n > listEventsAPIMax {
			n = listEventsAPIMax
		}
		limit = n
	}
	var sev event.Severity
	if raw := strings.TrimSpace(severityRaw); raw != "" {
		switch event.Severity(strings.ToLower(raw)) {
		case event.SeverityInfo, event.SeverityWarning, event.SeverityError, event.SeverityCritical:
			sev = event.Severity(strings.ToLower(raw))
		default:
			return 0, "", fiber.NewError(fiber.StatusBadRequest, "invalid severity")
		}
	}
	return limit, sev, nil
}

func (a *App) handleListEventsAPI(c fiber.Ctx) error {
	limit, sev, err := parseListEventsAPIQuery(c.Query("limit"), c.Query("severity"))
	if err != nil {
		return err
	}
	until := time.Now().UTC()
	since := until.AddDate(0, 0, -a.cfg.Panel.DefaultDays)
	items, err := a.store.ListEvents(c.Context(), event.ListEventsQuery{
		Since:    since,
		Until:    until,
		Severity: sev,
		Limit:    limit,
	})
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"events": items})
}

// handlePipelineDLQDepthAPI returns the current pipeline DLQ depth.
// Session and read-only tokens may call it; mutations stay on the
// session+CSRF routes under /pipeline-dlq/*.
func (a *App) handlePipelineDLQDepthAPI(c fiber.Ctx) error {
	if a.outbox == nil {
		return fiber.NewError(http.StatusServiceUnavailable, "outbox unavailable")
	}
	depth, err := a.outbox.DLQDepth(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"depth": depth})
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
	if rng, ok := views.ParseRequestedStatsRange(c.Query("range")); ok {
		since = views.StatsRangeSince(rng, until)
	}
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
	def.Trigger.Normalize()
	if err := validatePipelineSteps(def); err != nil {
		return err
	}
	if err := a.store.SavePipeline(c.Context(), def); err != nil {
		return err
	}
	flog.Module("pipeline").Info().Str("pipeline", def.Name).Bool("enabled", def.Enabled).Int("steps", len(def.Steps)).Msg("pipeline saved")
	a.recordAudit(c, store.AuditEvent{Action: "pipeline.update", TargetType: "pipeline", TargetName: def.Name})
	return c.JSON(fiber.Map{"ok": true})
}

func (a *App) handleNotificationsAPI(c fiber.Ctx) error {
	items, err := a.store.ListNotifications(c.Context(), 50)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"notifications": items})
}

func (a *App) handleMarkNotificationRead(c fiber.Ctx) error {
	ok, err := a.store.MarkNotificationRead(c.Context(), c.Params("id"))
	if err != nil {
		return err
	}
	if !ok {
		return fiber.NewError(fiber.StatusNotFound, "notification not found")
	}
	return c.JSON(fiber.Map{"ok": true})
}

func (a *App) handleMarkAllNotificationsRead(c fiber.Ctx) error {
	n, err := a.store.MarkAllNotificationsRead(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"ok": true, "updated": n})
}

type notifyChannelBody struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Config  any    `json:"config"`
	Enabled *bool  `json:"enabled"`
}

func notifyChannelEnabled(enabled *bool, fallback bool) bool {
	if enabled != nil {
		return *enabled
	}
	return fallback
}

func notifyChannelNameConflict(saveID string, byName *store.NotifyChannel) error {
	if byName == nil {
		return nil
	}
	if saveID == "" || byName.ID != saveID {
		return fiber.NewError(fiber.StatusConflict, "a channel with this name already exists")
	}
	return nil
}

func notifyChannelConfigView(kind string, cfg json.RawMessage) (map[string]any, bool, error) {
	hasPassword := emailConfigPassword(cfg) != ""
	raw := redactNotifyConfig(kind, cfg)
	if len(raw) == 0 {
		return map[string]any{}, hasPassword, nil
	}
	var m map[string]any
	if err := sonic.Unmarshal(raw, &m); err != nil {
		return nil, false, err
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, hasPassword, nil
}

func parseNotifyChannelBody(body notifyChannelBody) (id, name, kind string, cfg json.RawMessage, err error) {
	name = strings.TrimSpace(body.Name)
	kind = strings.TrimSpace(body.Kind)
	id = strings.TrimSpace(body.ID)
	if name == "" {
		return "", "", "", nil, fiber.NewError(fiber.StatusBadRequest, "name required")
	}
	if !validNotifyKind(kind) {
		return "", "", "", nil, fiber.NewError(fiber.StatusBadRequest, "kind must be inapp, webhook, ntfy, or email")
	}
	cfgMap, err := notifyConfigFromBody(kind, body.Config)
	if err != nil {
		return "", "", "", nil, err
	}
	cfg, err = sonic.Marshal(cfgMap)
	if err != nil {
		return "", "", "", nil, fiber.NewError(fiber.StatusBadRequest, "invalid config")
	}
	return id, name, kind, cfg, nil
}

func validNotifyKind(kind string) bool {
	switch notify.ChannelKind(kind) {
	case notify.KindInApp, notify.KindWebhook, notify.KindNtfy, notify.KindEmail:
		return true
	default:
		return false
	}
}

func notifyConfigFromBody(kind string, config any) (map[string]any, error) {
	raw := []byte("{}")
	if config != nil {
		var err error
		raw, err = sonic.Marshal(config)
		if err != nil {
			return nil, fiber.NewError(fiber.StatusBadRequest, "invalid config")
		}
	}
	var cfgMap map[string]any
	if err := sonic.Unmarshal(raw, &cfgMap); err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "invalid config")
	}
	if cfgMap == nil {
		cfgMap = map[string]any{}
	}
	return normalizeNotifyConfig(kind, cfgMap, config)
}

func configString(cfg map[string]any, key string) string {
	v, _ := cfg[key].(string)
	return strings.TrimSpace(v)
}

func normalizeNotifyConfig(kind string, cfg map[string]any, raw any) (map[string]any, error) {
	switch notify.ChannelKind(kind) {
	case notify.KindInApp:
		return map[string]any{}, nil
	case notify.KindWebhook:
		if configString(cfg, "url") == "" {
			return nil, fiber.NewError(fiber.StatusBadRequest, "webhook url required")
		}
		return map[string]any{"url": configString(cfg, "url")}, nil
	case notify.KindNtfy:
		if configString(cfg, "url") == "" || configString(cfg, "topic") == "" {
			return nil, fiber.NewError(fiber.StatusBadRequest, "ntfy url and topic required")
		}
		return map[string]any{"url": configString(cfg, "url"), "topic": configString(cfg, "topic")}, nil
	case notify.KindEmail:
		if configString(cfg, "smtp") == "" || configString(cfg, "from") == "" || configString(cfg, "to") == "" {
			return nil, fiber.NewError(fiber.StatusBadRequest, "email smtp, from, and to are required")
		}
		out := map[string]any{
			"smtp":     configString(cfg, "smtp"),
			"from":     configString(cfg, "from"),
			"to":       configString(cfg, "to"),
			"username": configString(cfg, "username"),
			"password": "",
		}
		if v, ok := raw.(map[string]any); ok {
			if pwd, ok := v["password"].(string); ok {
				out["password"] = pwd
			}
		}
		return out, nil
	default:
		return nil, fiber.NewError(fiber.StatusBadRequest, "kind must be inapp, webhook, ntfy, or email")
	}
}

func redactNotifyConfig(kind string, cfg json.RawMessage) json.RawMessage {
	if notify.ChannelKind(kind) != notify.KindEmail || len(cfg) == 0 {
		return cfg
	}
	var m map[string]any
	if err := sonic.Unmarshal(cfg, &m); err != nil || m == nil {
		return cfg
	}
	if _, ok := m["password"]; ok {
		m["password"] = ""
	}
	out, err := sonic.Marshal(m)
	if err != nil {
		return cfg
	}
	return out
}

func emailConfigPassword(cfg json.RawMessage) string {
	var m map[string]any
	if err := sonic.Unmarshal(cfg, &m); err != nil {
		return ""
	}
	pwd, _ := m["password"].(string)
	return pwd
}

func (a *App) handleListNotifyChannels(c fiber.Ctx) error {
	items, err := a.store.ListNotifyChannels(c.Context())
	if err != nil {
		return err
	}
	out := make([]fiber.Map, 0, len(items))
	for _, ch := range items {
		cfg, hasPassword, err := notifyChannelConfigView(ch.Kind, ch.Config)
		if err != nil {
			return err
		}
		out = append(out, fiber.Map{
			"id":           ch.ID,
			"name":         ch.Name,
			"kind":         ch.Kind,
			"config":       cfg,
			"enabled":      ch.Enabled,
			"has_password": hasPassword,
		})
	}
	return c.JSON(fiber.Map{"channels": out})
}

func (a *App) handleSaveNotifyChannel(c fiber.Ctx) error {
	var body notifyChannelBody
	if err := sonic.Unmarshal(c.Body(), &body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	id, name, kind, cfg, err := parseNotifyChannelBody(body)
	if err != nil {
		return err
	}
	existing, cfg, err := a.loadNotifyChannelConfig(c.Context(), id, kind, cfg)
	if err != nil {
		return err
	}
	byName, err := a.store.GetNotifyChannelByName(c.Context(), name)
	if err != nil {
		return err
	}
	if err := notifyChannelNameConflict(id, byName); err != nil {
		return err
	}
	fallback := true
	if existing != nil {
		fallback = existing.Enabled
	}
	enabled := notifyChannelEnabled(body.Enabled, fallback)
	if err := a.store.SaveNotifyChannel(c.Context(), id, name, kind, cfg, enabled); err != nil {
		if errors.Is(err, store.ErrNotifyChannelNameTaken) {
			return fiber.NewError(fiber.StatusConflict, "a channel with this name already exists")
		}
		return err
	}
	flog.Module("server").Info().Str("channel", name).Str("kind", kind).Bool("enabled", enabled).Msg("notify channel saved")
	action := "channel.create"
	if existing != nil {
		action = "channel.update"
	}
	a.recordAudit(c, store.AuditEvent{Action: action, TargetType: "channel", TargetID: id, TargetName: name, Context: map[string]any{"kind": kind, "enabled": enabled}})
	return c.JSON(fiber.Map{"ok": true})
}

func (a *App) handleDeleteNotifyChannel(c fiber.Ctx) error {
	deleted, err := a.store.DeleteNotifyChannel(c.Context(), c.Params("id"))
	if err != nil {
		return err
	}
	if !deleted {
		return fiber.NewError(fiber.StatusNotFound, "channel not found")
	}
	flog.Module("server").Info().Str("channel_id", c.Params("id")).Msg("notify channel deleted")
	a.recordAudit(c, store.AuditEvent{Action: "channel.delete", TargetType: "channel", TargetID: c.Params("id")})
	return c.JSON(fiber.Map{"ok": true})
}

// loadNotifyChannelConfig loads a stored channel when id is set and
// keeps the stored email password if the request left it blank.
func (a *App) loadNotifyChannelConfig(ctx context.Context, id, kind string, cfg json.RawMessage) (*store.NotifyChannel, json.RawMessage, error) {
	if id == "" {
		return nil, cfg, nil
	}
	existing, err := a.store.GetNotifyChannel(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if existing == nil {
		return nil, nil, fiber.NewError(fiber.StatusNotFound, "channel not found")
	}
	if notify.ChannelKind(kind) == notify.KindEmail && emailConfigPassword(cfg) == "" {
		merged := map[string]any{}
		if err := sonic.Unmarshal(cfg, &merged); err != nil {
			return nil, nil, fiber.NewError(fiber.StatusBadRequest, "invalid config")
		}
		merged["password"] = emailConfigPassword(existing.Config)
		cfg, err = sonic.Marshal(merged)
		if err != nil {
			return nil, nil, fiber.NewError(fiber.StatusBadRequest, "invalid config")
		}
	}
	return existing, cfg, nil
}

func (a *App) handleTestNotifyChannel(c fiber.Ctx) error {
	var body notifyChannelBody
	if err := sonic.Unmarshal(c.Body(), &body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	id, name, kind, cfg, err := parseNotifyChannelBody(body)
	if err != nil {
		return err
	}
	_, cfg, err = a.loadNotifyChannelConfig(c.Context(), id, kind, cfg)
	if err != nil {
		return err
	}
	ch := notify.Channel{
		ID: id, Name: name, Kind: notify.ChannelKind(kind), Config: cfg, Enabled: true,
	}
	if err := a.notify.Test(c.Context(), ch, notify.TestTitle, notify.TestBody); err != nil {
		return fiber.NewError(fiber.StatusBadGateway, err.Error())
	}
	flog.Module("server").Info().Str("channel", name).Str("kind", kind).Msg("notify channel test sent")
	return c.JSON(fiber.Map{"ok": true})
}

func (a *App) handleGetNotifySettings(c fiber.Ctx) error {
	settings, err := a.store.GetNotifySettings(c.Context())
	if err != nil {
		return err
	}
	held, err := a.store.CountNotifyHolds(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{
		"settings": fiber.Map{
			"quiet_enabled":    settings.QuietEnabled,
			"quiet_start":      settings.QuietStart,
			"quiet_end":        settings.QuietEnd,
			"timezone":         settings.Timezone,
			"storm_enabled":    settings.StormEnabled,
			"storm_window_sec": settings.StormWindowSec,
			"storm_max":        settings.StormMax,
		},
		"held_count": held,
	})
}

func (a *App) handleSaveNotifySettings(c fiber.Ctx) error {
	var body struct {
		QuietEnabled   bool   `json:"quiet_enabled"`
		QuietStart     string `json:"quiet_start"`
		QuietEnd       string `json:"quiet_end"`
		Timezone       string `json:"timezone"`
		StormEnabled   bool   `json:"storm_enabled"`
		StormWindowSec int    `json:"storm_window_sec"`
		StormMax       int    `json:"storm_max"`
	}
	if err := sonic.Unmarshal(c.Body(), &body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	settings := notify.Settings{
		QuietEnabled:   body.QuietEnabled,
		QuietStart:     body.QuietStart,
		QuietEnd:       body.QuietEnd,
		Timezone:       body.Timezone,
		StormEnabled:   body.StormEnabled,
		StormWindowSec: body.StormWindowSec,
		StormMax:       body.StormMax,
	}
	if err := settings.Validate(); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if err := a.store.SaveNotifySettings(c.Context(), settings); err != nil {
		return err
	}
	flog.Module("server").Info().
		Bool("quiet_enabled", settings.QuietEnabled).
		Bool("storm_enabled", settings.StormEnabled).
		Msg("notify settings saved")
	return c.JSON(fiber.Map{"ok": true})
}

func (a *App) handleTestSavedNotifyChannel(c fiber.Ctx) error {
	id := c.Params("id")
	existing, err := a.store.GetNotifyChannel(c.Context(), id)
	if err != nil {
		return err
	}
	if existing == nil {
		return fiber.NewError(fiber.StatusNotFound, "channel not found")
	}
	ch := notify.Channel{
		ID:      existing.ID,
		Name:    existing.Name,
		Kind:    notify.ChannelKind(existing.Kind),
		Config:  existing.Config,
		Enabled: existing.Enabled,
	}
	if err := a.notify.Test(c.Context(), ch, notify.TestTitle, notify.TestBody); err != nil {
		return fiber.NewError(fiber.StatusBadGateway, err.Error())
	}
	flog.Module("server").Info().Str("channel", existing.Name).Str("kind", existing.Kind).Msg("notify channel test sent")
	return c.JSON(fiber.Map{"ok": true, "kind": existing.Kind})
}
