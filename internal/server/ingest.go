package server

import (
	"strings"
	"sync"

	"github.com/bytedance/sonic"
	"github.com/gofiber/fiber/v3"
	"github.com/sysatom/lynx/internal/store"
	"github.com/sysatom/lynx/pkg/auth"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/flog"
	"golang.org/x/time/rate"
)

type ingestBody struct {
	Events []event.IngestItem `json:"events"`
}

var ingestLimiters sync.Map

func (a *App) lookupBearerAPIToken(c fiber.Ctx) (*store.APITokenMeta, error) {
	plain := bearerToken(c)
	if plain == "" {
		flog.Module("auth").Warn().Str("ip", c.IP()).Str("path", c.Path()).Msg("api auth: missing bearer token")
		return nil, fiber.NewError(fiber.StatusUnauthorized, "missing bearer token")
	}
	hash := auth.HashAPIToken(plain)
	tok, err := a.store.LookupAPIToken(c.Context(), hash)
	if err != nil {
		return nil, err
	}
	if tok == nil {
		flog.Module("auth").Warn().Str("ip", c.IP()).Str("path", c.Path()).Msg("api auth: invalid token")
		return nil, fiber.NewError(fiber.StatusUnauthorized, "invalid token")
	}
	return tok, nil
}

func bindAPITokenLocals(c fiber.Ctx, tok *store.APITokenMeta) {
	c.Locals("token_id", tok.ID)
	c.Locals("token_scope", tok.Scope)
	c.Locals("token_allowed_sources", tok.AllowedSources)
}

func (a *App) allowIngestRate(key string) bool {
	limAny, _ := ingestLimiters.LoadOrStore(key, rate.NewLimiter(rate.Limit(a.cfg.Ingest.RatePerMinute/60.0), int(a.cfg.Ingest.RatePerMinute/10)+1))
	return limAny.(*rate.Limiter).Allow()
}

func (a *App) enforceAPITokenRateLimit(c fiber.Ctx, tokenID string) error {
	if !a.allowIngestRate(tokenID) {
		flog.Module("auth").Warn().Str("token_id", tokenID).Str("ip", c.IP()).Str("path", c.Path()).Msg("api token rate limited")
		return fiber.NewError(fiber.StatusTooManyRequests, "rate limit")
	}
	return nil
}

func (a *App) requireIngestToken(c fiber.Ctx) error {
	tok, err := a.lookupBearerAPIToken(c)
	if err != nil {
		return err
	}
	if !store.IsIngestAPIToken(tok.Scope) {
		flog.Module("ingest").Warn().Str("ip", c.IP()).Str("path", c.Path()).Str("token_id", tok.ID).Msg("ingest auth: read-only token cannot ingest")
		return fiber.NewError(fiber.StatusForbidden, "read-only token cannot ingest")
	}
	bindAPITokenLocals(c, tok)
	if err := a.enforceAPITokenRateLimit(c, tok.ID); err != nil {
		return err
	}
	return c.Next()
}

// requireSessionOrReadToken accepts a panel session or a Bearer read-only
// API token. Ingest tokens are rejected with 403 so they do not gain
// panel-read HTTP access. HTML /app routes stay session-only.
func (a *App) requireSessionOrReadToken(c fiber.Ctx) error {
	sid := c.Cookies("lynx_session")
	if sid != "" {
		uid, ok, err := a.store.GetSession(c.Context(), sid)
		if err != nil {
			return err
		}
		if ok {
			c.Locals("user_id", uid)
			c.Locals("session_id", sid)
			c.Locals("csrf_token", a.ensureCSRF(sid))
			return c.Next()
		}
	}
	if bearerToken(c) == "" {
		if sid != "" {
			return fiber.NewError(fiber.StatusUnauthorized, "session expired")
		}
		return fiber.NewError(fiber.StatusUnauthorized, "login required")
	}
	tok, err := a.lookupBearerAPIToken(c)
	if err != nil {
		return err
	}
	if !store.IsReadAPIToken(tok.Scope) {
		flog.Module("auth").Warn().Str("ip", c.IP()).Str("path", c.Path()).Str("token_id", tok.ID).Msg("read api auth: ingest token cannot access this resource")
		return fiber.NewError(fiber.StatusForbidden, "ingest token cannot access this resource")
	}
	bindAPITokenLocals(c, tok)
	if err := a.enforceAPITokenRateLimit(c, tok.ID); err != nil {
		return err
	}
	return c.Next()
}

// touchReadTokenLastUsed updates last_used_at after a successful read
// HTTP API call by a token. Sessions and failed responses are skipped.
// Debounce lives in the store (at most once a minute).
func (a *App) touchReadTokenLastUsed(c fiber.Ctx) error {
	err := c.Next()
	if err != nil {
		return err
	}
	if c.Response().StatusCode() >= 400 {
		return nil
	}
	tokenID, _ := c.Locals("token_id").(string)
	if tokenID == "" {
		return nil
	}
	if terr := a.store.TouchAPITokenLastUsed(c.Context(), tokenID); terr != nil {
		flog.Module("auth").Warn().Err(terr).Str("token_id", tokenID).Msg("failed to record token last used")
	}
	return nil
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
	tokenID, _ := c.Locals("token_id").(string)
	idemKey, err := ingestIdempotencyHeader(c)
	if err != nil {
		return err
	}
	if replay, ok, err := a.lookupIngestIdempotency(c, tokenID, idemKey); err != nil {
		return err
	} else if ok {
		created, dup := writeResultCounts(replay)
		observeIngest(len(replay), created, dup)
		if err := a.store.TouchAPITokenLastUsed(c.Context(), tokenID); err != nil {
			flog.Module("ingest").Warn().Err(err).Str("token_id", tokenID).Msg("failed to record token last used")
		}
		flog.Module("ingest").Info().Str("token_id", tokenID).Int("received", len(replay)).Int("created", created).Int("duplicates", dup).Msg("ingest idempotency replay")
		return c.JSON(fiber.Map{"results": replay, "replayed": true})
	}
	allowed, _ := c.Locals("token_allowed_sources").([]string)
	for _, item := range body.Events {
		if !store.TokenAllowsSource(allowed, item.Source) {
			tokenID, _ := c.Locals("token_id").(string)
			flog.Module("ingest").Warn().Str("token_id", tokenID).Str("source", item.Source).Msg("ingest rejected: source not allowed for token")
			return fiber.NewError(fiber.StatusForbidden, "source not allowed for this token")
		}
	}
	results, err := a.events.WriteRawEventBatch(c.Context(), body.Events)
	if err != nil {
		return ingestStoreError(c, err)
	}
	for _, item := range body.Events {
		if err := a.store.TouchHeartbeat(c.Context(), item.Source, item.ExternalID); err != nil {
			return err
		}
	}
	created, dup := writeResultCounts(results)
	observeIngest(len(body.Events), created, dup)
	a.storeIngestIdempotency(c, tokenID, idemKey, results)
	if err := a.store.TouchAPITokenLastUsed(c.Context(), tokenID); err != nil {
		flog.Module("ingest").Warn().Err(err).Str("token_id", tokenID).Msg("failed to record token last used")
	}
	flog.Module("ingest").Info().
		Str("token_id", tokenID).
		Int("received", len(body.Events)).Int("created", created).Int("duplicates", dup).
		Msg("ingest batch stored")
	return c.JSON(fiber.Map{"results": results})
}

type ingestHeartbeatBody struct {
	Source string `json:"source"`
}

// handleIngestHeartbeat records exporter process liveness for a source.
// It does not write RawEvents; Apps uses last_alive_at for Connected.
func (a *App) handleIngestHeartbeat(c fiber.Ctx) error {
	var body ingestHeartbeatBody
	if err := sonic.Unmarshal(c.Body(), &body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid json")
	}
	source := strings.TrimSpace(body.Source)
	if source == "" {
		return fiber.NewError(fiber.StatusBadRequest, "source required")
	}
	allowed, _ := c.Locals("token_allowed_sources").([]string)
	if !store.TokenAllowsSource(allowed, source) {
		tokenID, _ := c.Locals("token_id").(string)
		flog.Module("ingest").Warn().Str("token_id", tokenID).Str("source", source).Msg("heartbeat rejected: source not allowed for token")
		return fiber.NewError(fiber.StatusForbidden, "source not allowed for this token")
	}
	if err := a.store.TouchAlive(c.Context(), source); err != nil {
		return err
	}
	tokenID, _ := c.Locals("token_id").(string)
	if err := a.store.TouchAPITokenLastUsed(c.Context(), tokenID); err != nil {
		flog.Module("ingest").Warn().Err(err).Str("token_id", tokenID).Msg("failed to record token last used")
	}
	flog.Module("ingest").Debug().Str("token_id", tokenID).Str("source", source).Msg("exporter heartbeat")
	return c.SendStatus(fiber.StatusNoContent)
}
