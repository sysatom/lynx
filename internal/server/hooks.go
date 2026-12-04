package server

import (
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/sysatom/lynx/internal/store"
	"github.com/sysatom/lynx/pkg/auth"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/flog"
	"github.com/sysatom/lynx/pkg/webhook"
)

func (a *App) handleIngestHook(c fiber.Ctx) error {
	if !a.cfg.Ingest.Hooks.EnabledOrDefault() {
		return fiber.NewError(fiber.StatusNotFound, "not found")
	}
	preset := webhook.NormalizePreset(c.Params("preset"))
	if !webhook.KnownPreset(preset) {
		return fiber.NewError(fiber.StatusNotFound, "unknown hook preset")
	}
	if limit := a.cfg.Ingest.MaxBodyBytes; limit > 0 && int64(len(c.Body())) > limit {
		return fiber.NewError(fiber.StatusRequestEntityTooLarge, "body too large")
	}

	tok, hmacOK, err := a.authenticateHook(c)
	if err != nil {
		return err
	}

	items, err := webhook.Map(webhook.Request{
		Preset:  preset,
		Body:    c.Body(),
		Headers: hookHeader(c),
		Query:   hookQuery(c),
	}, webhook.MapOptions{})
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if len(items) > a.cfg.Ingest.MaxBatch {
		return fiber.NewError(fiber.StatusBadRequest, "batch too large")
	}
	if len(items) == 0 {
		// Empty Alertmanager/Grafana alerts[] is a successful no-op.
		flog.Module("ingest").Info().Str("preset", preset).Int("received", 0).Msg("hook batch empty")
		return c.JSON(fiber.Map{"results": []struct{}{}})
	}

	return a.writeHookBatch(c, preset, items, tok, hmacOK)
}

func hookIdempotencyPrincipal(tok *store.APITokenMeta, hmacOK bool) string {
	if tok != nil && tok.ID != "" {
		return tok.ID
	}
	if hmacOK {
		return "hook-hmac"
	}
	return ""
}

func (a *App) touchHookTokenLastUsed(c fiber.Ctx, tok *store.APITokenMeta) {
	if tok == nil {
		return
	}
	if err := a.store.TouchAPITokenLastUsed(c.Context(), tok.ID); err != nil {
		flog.Module("ingest").Warn().Err(err).Str("token_id", tok.ID).Msg("failed to record token last used")
	}
}

func (a *App) respondHookReplay(c fiber.Ctx, preset string, tok *store.APITokenMeta, replay []event.WriteResult) error {
	created, dup := writeResultCounts(replay)
	observeIngest(len(replay), created, dup)
	a.touchHookTokenLastUsed(c, tok)
	flog.Module("ingest").Info().Str("preset", preset).Int("received", len(replay)).Int("created", created).Int("duplicates", dup).Msg("hook idempotency replay")
	return c.JSON(fiber.Map{"results": replay, "replayed": true})
}

func (a *App) writeHookBatch(c fiber.Ctx, preset string, items []event.IngestItem, tok *store.APITokenMeta, hmacOK bool) error {
	principal := hookIdempotencyPrincipal(tok, hmacOK)
	idemKey, err := ingestIdempotencyHeader(c)
	if err != nil {
		return err
	}
	if replay, ok, err := a.lookupIngestIdempotency(c, principal, idemKey); err != nil {
		return err
	} else if ok {
		return a.respondHookReplay(c, preset, tok, replay)
	}
	if tok != nil {
		for _, item := range items {
			if !store.TokenAllowsSource(tok.AllowedSources, item.Source) {
				flog.Module("ingest").Warn().Str("token_id", tok.ID).Str("source", item.Source).Msg("hook rejected: source not allowed for this token")
				return fiber.NewError(fiber.StatusForbidden, "source not allowed for this token")
			}
		}
	}
	results, err := a.events.WriteRawEventBatch(c.Context(), items)
	if err != nil {
		return ingestStoreError(c, err)
	}
	created, dup := writeResultCounts(results)
	observeIngest(len(items), created, dup)
	a.storeIngestIdempotency(c, principal, idemKey, results)
	for _, item := range items {
		if err := a.store.TouchHeartbeat(c.Context(), item.Source, item.ExternalID); err != nil {
			return err
		}
	}
	a.touchHookTokenLastUsed(c, tok)
	logEvent := flog.Module("ingest").Info().Str("preset", preset).Int("received", len(items)).Int("created", created).Int("duplicates", dup)
	if tok != nil {
		logEvent = logEvent.Str("token_id", tok.ID)
	}
	if hmacOK {
		logEvent = logEvent.Bool("hmac", true)
	}
	logEvent.Msg("hook batch stored")
	return c.JSON(fiber.Map{"results": results})
}

func (a *App) authenticateHook(c fiber.Ctx) (*store.APITokenMeta, bool, error) {
	secret := a.cfg.Ingest.Hooks.HMACSecret
	presented := webhook.HasSignatureHeader(hookHeader(c))
	hmacOK := secret != "" && webhook.ValidHMAC(secret, c.Body(), hookHeader(c))
	if presented && secret != "" && !hmacOK {
		flog.Module("ingest").Warn().Str("ip", c.IP()).Str("path", c.Path()).Msg("hook auth: invalid signature")
		return nil, false, fiber.NewError(fiber.StatusUnauthorized, "invalid signature")
	}

	plain := hookTokenPlain(c)
	var tok *store.APITokenMeta
	if plain != "" {
		hash := auth.HashAPIToken(plain)
		found, err := a.store.LookupAPIToken(c.Context(), hash)
		if err != nil {
			return nil, false, err
		}
		if found == nil {
			flog.Module("ingest").Warn().Str("ip", c.IP()).Str("path", c.Path()).Msg("hook auth: invalid token")
			return nil, false, fiber.NewError(fiber.StatusUnauthorized, "invalid token")
		}
		tok = found
		if !store.IsIngestAPIToken(tok.Scope) {
			flog.Module("ingest").Warn().Str("ip", c.IP()).Str("path", c.Path()).Str("token_id", tok.ID).Msg("hook auth: read-only token cannot ingest")
			return nil, false, fiber.NewError(fiber.StatusForbidden, "read-only token cannot ingest")
		}
		if !a.allowIngestRate(tok.ID) {
			flog.Module("ingest").Warn().Str("token_id", tok.ID).Str("ip", c.IP()).Msg("hook rate limited")
			return nil, false, fiber.NewError(fiber.StatusTooManyRequests, "rate limit")
		}
	}

	if tok == nil && hmacOK {
		if !a.allowIngestRate("hook-hmac:" + c.IP()) {
			flog.Module("ingest").Warn().Str("ip", c.IP()).Msg("hook hmac rate limited")
			return nil, false, fiber.NewError(fiber.StatusTooManyRequests, "rate limit")
		}
	}

	if tok == nil && !hmacOK {
		flog.Module("ingest").Warn().Str("ip", c.IP()).Str("path", c.Path()).Msg("hook auth: missing token or signature")
		return nil, false, fiber.NewError(fiber.StatusUnauthorized, "missing token or signature")
	}
	return tok, hmacOK, nil
}

func hookTokenPlain(c fiber.Ctx) string {
	if t := bearerToken(c); t != "" {
		return t
	}
	if t := strings.TrimSpace(c.Get("X-Lynx-Token")); t != "" {
		return t
	}
	return strings.TrimSpace(c.Query("token"))
}

func hookQuery(c fiber.Ctx) func(string) string {
	headerFor := map[string]string{
		"source":           "X-Lynx-Source",
		"type":             "X-Lynx-Type",
		"title":            "X-Lynx-Title",
		"severity":         "X-Lynx-Severity",
		"external_id":      "X-Lynx-External-Id",
		"source_path":      "X-Lynx-Source-Path",
		"type_path":        "X-Lynx-Type-Path",
		"title_path":       "X-Lynx-Title-Path",
		"severity_path":    "X-Lynx-Severity-Path",
		"external_id_path": "X-Lynx-External-Id-Path",
		"occurred_at_path": "X-Lynx-Occurred-At-Path",
	}
	return func(k string) string {
		if h, ok := headerFor[k]; ok {
			if v := strings.TrimSpace(c.Get(h)); v != "" {
				return v
			}
		}
		return strings.TrimSpace(c.Query(k))
	}
}

func hookHeader(c fiber.Ctx) func(string) string {
	return func(k string) string {
		return c.Get(k)
	}
}
