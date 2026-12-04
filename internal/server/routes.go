package server

import (
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/sysatom/lynx/pkg/flog"
)

func (a *App) routes() {
	a.fiber.Get("/", a.handleRoot)
	a.fiber.Get("/healthz", a.handleHealthz)
	a.fiber.Get("/readyz", a.handleReadyz)
	a.fiber.Get("/static/*", a.handleStatic)

	api := a.fiber.Group("/api/v1")
	api.Post("/ingest/events", a.requireIngestToken, a.handleIngest)

	api.Post("/setup", a.handleSetup)
	api.Post("/setup/verify-totp", a.handleSetupVerifyTOTP)
	api.Post("/login", a.handleLogin)
	api.Post("/login/totp", a.handleLoginTOTP)
	api.Post("/logout", a.requireSession, a.requireCSRF, a.handleLogout)
	api.Get("/tokens", a.requireSession, a.handleListTokens)
	api.Post("/tokens", a.requireSession, a.requireCSRF, a.handleCreateToken)
	api.Patch("/tokens/:id", a.requireSession, a.requireCSRF, a.handleUpdateToken)
	api.Delete("/tokens/:id", a.requireSession, a.requireCSRF, a.handleDeleteToken)

	api.Get("/events", a.requireSession, a.handleListEventsAPI)
	api.Post("/events/:id/read", a.requireSession, a.requireCSRF, a.handleMarkRead)
	api.Get("/stats", a.requireSession, a.handleStatsAPI)
	api.Get("/pipelines", a.requireSession, a.handleListPipelinesAPI)
	api.Post("/pipelines", a.requireSession, a.requireCSRF, a.handleSavePipelineAPI)
	api.Post("/pipelines/create", a.requireSession, a.requireCSRF, a.handleCreatePipelineAPI)
	api.Post("/pipelines/:name/try", a.requireSession, a.requireCSRF, a.handleTryPipelineAPI)
	api.Post("/pipelines/:name/runs/retry", a.requireSession, a.requireCSRF, a.handleRetryPipelineRun)
	api.Post("/pipelines/:name/enabled", a.requireSession, a.requireCSRF, a.handleSetPipelineEnabledAPI)
	api.Delete("/pipelines/:name", a.requireSession, a.requireCSRF, a.handleDeletePipelineAPI)
	api.Post("/pipeline-dlq/clear", a.requireSession, a.requireCSRF, a.handleClearPipelineDLQ)
	api.Post("/pipeline-dlq/retry", a.requireSession, a.requireCSRF, a.handleRetryPipelineDLQBatch)
	api.Post("/pipeline-dlq/delete", a.requireSession, a.requireCSRF, a.handleDeletePipelineDLQBatch)
	api.Post("/pipeline-dlq/:id/retry", a.requireSession, a.requireCSRF, a.handleRetryPipelineDLQ)
	api.Delete("/pipeline-dlq/:id", a.requireSession, a.requireCSRF, a.handleDeletePipelineDLQ)
	api.Get("/notifications", a.requireSession, a.handleNotificationsAPI)
	api.Post("/notifications/read-all", a.requireSession, a.requireCSRF, a.handleMarkAllNotificationsRead)
	api.Post("/notifications/:id/read", a.requireSession, a.requireCSRF, a.handleMarkNotificationRead)
	api.Get("/notify/settings", a.requireSession, a.handleGetNotifySettings)
	api.Post("/notify/settings", a.requireSession, a.requireCSRF, a.handleSaveNotifySettings)
	api.Get("/notify/channels", a.requireSession, a.handleListNotifyChannels)
	api.Post("/notify/channels", a.requireSession, a.requireCSRF, a.handleSaveNotifyChannel)
	api.Post("/notify/channels/test", a.requireSession, a.requireCSRF, a.handleTestNotifyChannel)
	api.Post("/notify/channels/:id/test", a.requireSession, a.requireCSRF, a.handleTestSavedNotifyChannel)
	api.Delete("/notify/channels/:id", a.requireSession, a.requireCSRF, a.handleDeleteNotifyChannel)

	api.Get("/oauth/github", a.requireSession, a.handleGitHubOAuthStatus)
	api.Delete("/oauth/github", a.requireSession, a.requireCSRF, a.handleGitHubUnlink)
	api.Get("/oauth/github/start", a.requireSession, a.requireCSRF, a.handleGitHubStart)
	api.Get("/oauth/github/callback", a.handleGitHubCallback)
	api.Post("/oauth/github/webhook", a.handleGitHubWebhook)

	if a.cfg.MCP.Enabled {
		a.fiber.All("/mcp", a.requireIngestTokenOrSession, a.handleMCP)
		a.fiber.All("/mcp/*", a.requireIngestTokenOrSession, a.handleMCP)
	}

	app := a.fiber.Group("/app")
	app.Get("/login", a.handleLoginPage)
	app.Get("/setup", a.handleSetupPage)
	app.Get("/", a.requireSessionHTML, a.handleHome)
	app.Get("/events", a.requireSessionHTML, a.handleEventsPage)
	app.Get("/events/:id", a.requireSessionHTML, a.handleEventDetailPage)
	app.Get("/stats", a.requireSessionHTML, a.handleStatsPage)
	app.Get("/pipelines", a.requireSessionHTML, a.handlePipelinesPage)
	app.Get("/pipeline-dlq", a.requireSessionHTML, a.handlePipelineDLQPage)
	app.Get("/pipeline-dlq/rows", a.requireSessionHTML, a.handlePipelineDLQRows)
	app.Get("/pipelines/:name", a.requireSessionHTML, a.handlePipelineEditorPage)
	app.Get("/pipelines/:name/runs", a.requireSessionHTML, a.handlePipelineRunsPage)
	app.Get("/pipelines/:name/runs/rows", a.requireSessionHTML, a.handlePipelineRunsRows)
	app.Get("/notifications", a.requireSessionHTML, a.handleNotificationsPage)
	app.Get("/health", a.requireSessionHTML, a.handleHealthPage)
	app.Get("/auth", a.requireSessionHTML, a.handleAuthPage)
	app.Get("/apps", a.requireSessionHTML, a.handleAppsPage)
	app.Get("/about", a.requireSessionHTML, a.handleAboutPage)
}

func (a *App) handleHealthz(c fiber.Ctx) error {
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
	return c.JSON(fiber.Map{
		"status":            "ok",
		"warning":           "Do not expose Lynx to the public Internet without a TLS reverse proxy",
		"outbox_depth":      depth,
		"raw_events":        rawN,
		"events":            evN,
		"event_retention_d": a.cfg.Retention.EventDays,
	})
}

func (a *App) handleReadyz(c fiber.Ctx) error {
	if err := a.store.Ping(c.Context()); err != nil {
		// Probes repeat while a dependency is down; sample so an outage
		// stays visible without flooding the log.
		flog.Sampled().Warn().Err(err).Str("check", "store").Msg("readyz failed")
		return c.Status(http.StatusServiceUnavailable).JSON(fiber.Map{"ready": false, "error": err.Error()})
	}
	if err := a.rdb.Ping(c.Context()).Err(); err != nil {
		flog.Sampled().Warn().Err(err).Str("check", "redis").Msg("readyz failed")
		return c.Status(http.StatusServiceUnavailable).JSON(fiber.Map{"ready": false, "error": err.Error()})
	}
	return c.JSON(fiber.Map{"ready": true})
}
