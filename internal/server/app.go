// Package server wires Fiber HTTP surfaces and background workers.
package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/pprof"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	oauth "github.com/sysatom/lynx/internal/server/oauth"
	oauthgithub "github.com/sysatom/lynx/internal/server/oauth/github"
	oauthslack "github.com/sysatom/lynx/internal/server/oauth/slack"
	oauthtrello "github.com/sysatom/lynx/internal/server/oauth/trello"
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
	"github.com/sysatom/lynx/version"
)

// App is the running server.
type App struct {
	cfg         config.Config
	fiber       *fiber.App
	rdb         *redis.Client
	store       *store.Store
	events      *event.Service
	outbox      *RedisOutbox
	drainer     *OutboxDrainer
	worker      *OutboxWorker
	runner      *pipeline.Runner
	notify      *notify.Service
	master      []byte
	cancel      context.CancelFunc
	connRun     *connector.Runner
	bg          sync.WaitGroup
	pprofSrv    *http.Server
	githubOAuth *oauthgithub.Handler
	slackOAuth  *oauthslack.Handler
	trelloOAuth *oauthtrello.Handler
}

// New constructs the application.
func New(cfg config.Config) (*App, error) {
	st, err := store.Open(context.Background(), cfg.Postgres.DSN, store.Pool{
		MaxOpen:     cfg.Postgres.MaxOpenConns,
		MaxIdle:     cfg.Postgres.MaxIdleConns,
		MaxLifetime: cfg.Postgres.ConnMaxLifetimeDuration(),
	})
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	st.SetCleanup(cfg.Retention.CleanupBatch, cfg.Retention.CleanupSleepDuration())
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

	redisOpts := &redis.Options{
		Addr:     cfg.Redis.Addr,
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	}
	outbox, err := NewRedisOutbox(rdb, int64(cfg.Retention.PipelineDLQMaxLen), cfg.Retention.PipelineDLQTTLDuration(), redisOpts)
	if err != nil {
		_ = st.Close()
		_ = rdb.Close()
		return nil, fmt.Errorf("outbox: %w", err)
	}
	outbox = outbox.WithStreamMaxLen(int64(cfg.Retention.StreamMaxLen))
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
	runner := pipeline.NewRunner(st, n, policy, st, cfg.Action.HTTPTimeoutDuration()).WithHTTPMaxBody(cfg.Action.HTTPMaxBodyOrDefault()).WithCatalog(catalog).WithCooldown(st).WithRetry(pipeline.RetryConfig{
		Enabled:  cfg.Pipelines.Retry.EnabledOrDefault(),
		Attempts: cfg.Pipelines.Retry.Attempts,
		Interval: cfg.Pipelines.Retry.IntervalDuration(),
	})
	worker, err := NewOutboxWorker(rdb, ev, runner, outbox, OutboxWorkerConfig{
		Workers:       cfg.Pipelines.Workers,
		RunTimeout:    cfg.Pipelines.RunTimeoutDuration(),
		MaxDeliveries: cfg.Pipelines.MaxDeliveries,
		ClaimIdle:     cfg.Pipelines.ClaimIdleDuration(),
		RedisOptions:  redisOpts,
	})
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

	ingest := oauth.IngestHooks{
		Lookup:       a.lookupIngestIdempotency,
		Store:        a.storeIngestIdempotency,
		OnWriteError: ingestStoreError,
		Observe:      observeIngest,
	}
	a.githubOAuth = oauthgithub.New(cfg.Connectors.GitHub, st, ev, master, ingest)
	a.slackOAuth = oauthslack.New(cfg.Connectors.Slack, st, ev, master, ingest)
	a.trelloOAuth = oauthtrello.New(cfg.Connectors.Trello, st, ev, master, ingest)
	ev.SetAfterWrite(a.drainer.Wake)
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
	a.startBackground(ctx, "outbox drainer", func() error { return a.drainer.Run(ctx) })
	a.startBackground(ctx, "outbox worker", func() error { return a.worker.Run(ctx) })
	a.startBackground(ctx, "connectors", func() error {
		a.connRun.Run(ctx)
		return nil
	})
	a.startBackground(ctx, "retention", func() error {
		a.retentionLoop(ctx)
		return nil
	})
	a.startBackground(ctx, "notify flush", func() error {
		a.notifyFlushLoop(ctx)
		return nil
	})
	a.startPprof()
	flog.Module("server").Info().
		Str("version", version.Buildtags).
		Str("buildstamp", version.Buildstamp).
		Msgf("lynx listening on %s (LAN; do not expose to the public Internet without a TLS reverse proxy)", a.cfg.Listen)
	return a.fiber.Listen(a.cfg.Listen)
}

func (a *App) startBackground(ctx context.Context, name string, fn func() error) {
	a.bg.Add(1)
	go func() {
		defer a.bg.Done()
		if err := fn(); err != nil && ctx.Err() == nil {
			flog.Module("server").Error().Err(err).Str("task", name).Msg("background task")
		}
	}()
}

func (a *App) startPprof() {
	addr := strings.TrimSpace(a.cfg.Pprof.Listen)
	if addr == "" {
		return
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	a.pprofSrv = &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		flog.Module("server").Info().Str("listen", addr).Msg("pprof endpoint enabled")
		if err := a.pprofSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			flog.Module("server").Error().Err(err).Msg("pprof server")
		}
	}()
}

// PollConnectors runs one poll cycle of every enabled connector.
func (a *App) PollConnectors(ctx context.Context) error {
	if a.connRun == nil {
		return nil
	}
	return a.connRun.PollAll(ctx)
}

// Shutdown stops HTTP and schedulers first, waits for in-flight work, then
// closes Redis and PostgreSQL. timeout bounds the wait if ctx is nil.
func (a *App) Shutdown(ctx context.Context) {
	flog.Module("server").Info().Msg("lynx shutting down")
	timeout := a.cfg.Pipelines.ShutdownTimeoutDuration()
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), timeout)
		defer cancel()
	}

	httpTimeout := timeout
	if deadline, ok := ctx.Deadline(); ok {
		if remain := time.Until(deadline); remain > 0 && remain < httpTimeout {
			httpTimeout = remain
		}
	}
	if err := a.fiber.ShutdownWithTimeout(httpTimeout); err != nil {
		flog.Module("server").Error().Err(err).Msg("shutdown http server")
	}
	if a.pprofSrv != nil {
		_ = a.pprofSrv.Shutdown(ctx)
	}
	if a.cancel != nil {
		a.cancel()
	}
	waitCtx, waitCancel := context.WithTimeout(ctx, timeout)
	defer waitCancel()
	a.waitInflight(waitCtx)
	a.closeDeps()
}

func (a *App) waitInflight(ctx context.Context) {
	if a.worker != nil {
		if err := a.worker.Wait(ctx); err != nil {
			flog.Module("server").Warn().Err(err).Msg("wait outbox worker")
		}
	}
	if a.drainer != nil {
		if err := a.drainer.Wait(ctx); err != nil {
			flog.Module("server").Warn().Err(err).Msg("wait outbox drainer")
		}
	}
	done := make(chan struct{})
	go func() {
		a.bg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		flog.Module("server").Warn().Msg("background tasks did not exit before shutdown timeout")
	}
}

func (a *App) closeDeps() {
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
	if err := a.store.Close(); err != nil {
		flog.Module("server").Error().Err(err).Msg("close store")
	}
	if a.rdb != nil {
		if err := a.rdb.Close(); err != nil {
			flog.Module("server").Error().Err(err).Msg("close redis")
		}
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
			runRetention(ctx, "events", now.AddDate(0, 0, -a.cfg.Retention.EventDays), a.store.DeleteEventsOlderThan)
			runRetention(ctx, "raw events", now.AddDate(0, 0, -a.cfg.Retention.RawEventDays), a.store.DeleteRawEventsOlderThan)
			runRetention(ctx, "pipeline runs", now.AddDate(0, 0, -a.cfg.Retention.PipelineRunDays), a.store.DeletePipelineRunsOlderThan)
			runRetention(ctx, "published outbox", now.AddDate(0, 0, -a.cfg.Retention.OutboxDays), a.store.DeletePublishedOutboxOlderThan)
			runRetention(ctx, "audit events", now.AddDate(0, 0, -a.cfg.Retention.AuditDays), a.store.DeleteAuditEventsOlderThan)
			if kn, kerr := a.store.DeleteExpiredIdempotency(ctx, now); kerr != nil {
				flog.Module("server").Error().Err(kerr).Msg("idempotency retention")
			} else if kn > 0 {
				flog.Module("server").Info().Int64("n", kn).Msg("retention: deleted expired ingest idempotency keys")
			}
		}
	}
}

func runRetention(ctx context.Context, name string, cutoff time.Time, fn func(context.Context, time.Time) (int64, error)) {
	n, err := fn(ctx, cutoff)
	if err != nil {
		flog.Module("server").Error().Err(err).Str("table", name).Msg("retention")
		return
	}
	if n > 0 {
		flog.Module("server").Info().Msgf("retention: deleted %d %s older than %s", n, name, cutoff.Format(time.RFC3339))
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
