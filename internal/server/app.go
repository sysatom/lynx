// Package server wires Fiber HTTP surfaces and background workers.
package server

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/sysatom/lynx/internal/store"
	"github.com/sysatom/lynx/pkg/action"
	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/flog"
	"github.com/sysatom/lynx/pkg/notify"
	"github.com/sysatom/lynx/pkg/pipeline"
	"github.com/sysatom/lynx/pkg/redact"
	"github.com/sysatom/lynx/pkg/webhook"
)

// App is the running server.
type App struct {
	cfg     config.Config
	fiber   *fiber.App
	rdb     *redis.Client
	store   *store.Store
	events  *event.Service
	outbox  *RedisOutbox
	drainer *OutboxDrainer
	worker  *OutboxWorker
	runner  *pipeline.Runner
	notify  *notify.Service
	master  []byte
	cancel  context.CancelFunc
	connRun *connector.Runner
}

// New constructs the application.
func New(cfg config.Config) (*App, error) {
	st, err := store.Open(context.Background(), cfg.Postgres.DSN)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	pollers, catalogEntries, err := buildConnectors(cfg)
	if err != nil {
		_ = st.Close()
		return nil, fmt.Errorf("connectors: %w", err)
	}
	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.Redis.Addr,
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	})
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		_ = st.Close()
		return nil, fmt.Errorf("redis: %w", err)
	}

	outbox, err := NewRedisOutbox(rdb, int64(cfg.Retention.PipelineDLQMaxLen), cfg.Retention.PipelineDLQTTLDuration())
	if err != nil {
		_ = st.Close()
		_ = rdb.Close()
		return nil, fmt.Errorf("outbox: %w", err)
	}
	// Transactional PG outbox is the write-path durability; Redis publish is drained asynchronously.
	// Webhook types are always registered so hook ingest stays in the
	// catalog even when the matching poller is disabled. Enabled
	// connector entries that follow overwrite overlapping types.
	catalog := event.NewCatalog(append(webhook.CatalogEntries(), catalogEntries...))
	ev := event.NewService(st, st, nil, catalog, cfg.Ingest.MaxPayloadJSON)
	ev.SetStats(st)
	ev.SetRedaction(redact.Config{
		Enabled:  cfg.Ingest.Redaction.EnabledOrDefault(),
		Extra:    cfg.Ingest.Redaction.Keys,
		Patterns: redact.CompilePatterns(cfg.Ingest.Redaction.Patterns),
	})

	policy, err := action.NewHTTPPolicy(cfg.Action.HTTPAllowCIDRs, cfg.Action.HTTPAllowHosts)
	if err != nil {
		_ = outbox.Close()
		_ = st.Close()
		_ = rdb.Close()
		return nil, err
	}
	n := notify.NewService(st, func(ctx context.Context) ([]notify.Channel, error) {
		rows, err := st.ListNotifyChannels(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]notify.Channel, 0, len(rows))
		for _, r := range rows {
			out = append(out, notify.Channel{
				ID: r.ID, Name: r.Name, Kind: notify.ChannelKind(r.Kind), Config: r.Config, Enabled: r.Enabled,
			})
		}
		return out, nil
	}).WithGovernance(st, st)
	runner := pipeline.NewRunner(st, n, policy, st, cfg.Action.HTTPTimeoutDuration()).WithCatalog(catalog).WithCooldown(st).WithRetry(pipeline.RetryConfig{
		Enabled:  cfg.Pipelines.Retry.EnabledOrDefault(),
		Attempts: cfg.Pipelines.Retry.Attempts,
		Interval: cfg.Pipelines.Retry.IntervalDuration(),
	})
	worker, err := NewOutboxWorker(rdb, ev, runner, outbox)
	if err != nil {
		_ = outbox.Close()
		_ = st.Close()
		_ = rdb.Close()
		return nil, fmt.Errorf("outbox worker: %w", err)
	}

	master, err := cfg.Security.MasterKey()
	if err != nil {
		master = nil
	}

	a := &App{
		cfg:     cfg,
		rdb:     rdb,
		store:   st,
		events:  ev,
		outbox:  outbox,
		drainer: NewOutboxDrainer(st, outbox),
		worker:  worker,
		runner:  runner,
		notify:  n,
		master:  master,
		connRun: connector.NewRunner(st, ev, pollers...),
	}
	a.fiber = fiber.New(fiber.Config{
		AppName:      "lynx",
		BodyLimit:    int(cfg.Ingest.MaxBodyBytes),
		ErrorHandler: jsonError,
		ProxyHeader:  fiber.HeaderXForwardedFor,
	})
	a.fiber.Use(recover.New())
	a.fiber.Use(accessLog)
	a.fiber.Use(a.securityHeaders)
	a.routes()
	return a, nil
}

// Listen starts HTTP and the outbox worker.
func (a *App) Listen() error {
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	go func() {
		if err := a.drainer.Run(ctx); err != nil && ctx.Err() == nil {
			flog.Module("outbox").Error().Err(err).Msg("outbox drainer")
		}
	}()
	go func() {
		if err := a.worker.Run(ctx); err != nil && ctx.Err() == nil {
			flog.Module("outbox").Error().Err(err).Msg("outbox worker")
		}
	}()
	go a.connRun.Run(ctx)
	go a.retentionLoop(ctx)
	go a.notifyFlushLoop(ctx)
	flog.Module("server").Info().Msgf("lynx listening on %s (LAN; do not expose to the public Internet without a TLS reverse proxy)", a.cfg.Listen)
	return a.fiber.Listen(a.cfg.Listen)
}

// PollConnectors runs one poll cycle of every enabled connector.
func (a *App) PollConnectors(ctx context.Context) error {
	if a.connRun == nil {
		return nil
	}
	return a.connRun.PollAll(ctx)
}

// Shutdown stops background work and closes resources.
func (a *App) Shutdown() {
	flog.Module("server").Info().Msg("lynx shutting down")
	if a.cancel != nil {
		a.cancel()
	}
	if a.worker != nil {
		if err := a.worker.Close(); err != nil {
			flog.Module("server").Error().Err(err).Msg("close outbox worker")
		}
	}
	if a.outbox != nil {
		if err := a.outbox.Close(); err != nil {
			flog.Module("server").Error().Err(err).Msg("close outbox")
		}
	}
	if err := a.fiber.Shutdown(); err != nil {
		flog.Module("server").Error().Err(err).Msg("shutdown http server")
	}
	if err := a.store.Close(); err != nil {
		flog.Module("server").Error().Err(err).Msg("close store")
	}
	if err := a.rdb.Close(); err != nil {
		flog.Module("server").Error().Err(err).Msg("close redis")
	}
}

func (a *App) notifyFlushLoop(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := a.notify.Flush(ctx, time.Now().UTC()); err != nil && ctx.Err() == nil {
				flog.Module("notify").Error().Err(err).Msg("notify digest flush")
			}
		}
	}
}

func (a *App) retentionLoop(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			now := time.Now().UTC()
			cutoff := now.AddDate(0, 0, -a.cfg.Retention.EventDays)
			n, err := a.store.DeleteEventsOlderThan(ctx, cutoff)
			if err != nil {
				flog.Module("server").Error().Err(err).Msg("retention")
				continue
			}
			if n > 0 {
				flog.Module("server").Info().Msgf("retention: deleted %d events older than %s", n, cutoff.Format(time.RFC3339))
			}
			auditCutoff := now.AddDate(0, 0, -a.cfg.Retention.AuditDays)
			if an, aerr := a.store.DeleteAuditEventsOlderThan(ctx, auditCutoff); aerr != nil {
				flog.Module("server").Error().Err(aerr).Msg("audit retention")
			} else if an > 0 {
				flog.Module("server").Info().Msgf("retention: deleted %d audit events older than %s", an, auditCutoff.Format(time.RFC3339))
			}
			if kn, kerr := a.store.DeleteExpiredIdempotency(ctx, now); kerr != nil {
				flog.Module("server").Error().Err(kerr).Msg("idempotency retention")
			} else if kn > 0 {
				flog.Module("server").Info().Int64("n", kn).Msg("retention: deleted expired ingest idempotency keys")
			}
		}
	}
}

// jsonError is the single log point for handler errors: handlers return
// errors instead of logging them, so server errors land here once.
func jsonError(c fiber.Ctx, err error) error {
	code := fiber.StatusInternalServerError
	payload := fiber.Map{"error": err.Error()}
	var stepErr *pipeline.StepError
	if errors.As(err, &stepErr) {
		code = fiber.StatusBadRequest
		payload["error"] = stepErr.Error()
		payload["step_index"] = stepErr.Index
		payload["step_name"] = stepErr.Name
	} else if e, ok := err.(*fiber.Error); ok {
		code = e.Code
	}
	if code >= fiber.StatusInternalServerError {
		flog.Module("server").Error().Err(err).
			Str("method", c.Method()).Str("path", c.Path()).Int("status", code).
			Msg("http handler error")
	} else {
		flog.Module("server").Debug().Err(err).
			Str("method", c.Method()).Str("path", c.Path()).Int("status", code).
			Msg("http handler rejected")
	}
	return c.Status(code).JSON(payload)
}

func newID() string { return uuid.NewString() }

func bearerToken(c fiber.Ctx) string {
	h := c.Get("Authorization")
	if strings.HasPrefix(strings.ToLower(h), "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}
