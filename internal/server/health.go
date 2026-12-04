package server

import (
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/sysatom/lynx/pkg/flog"
)

// handleHealthz is a liveness-oriented JSON probe. It already queries
// the store and the outbox stream, so a down Postgres or Redis stream
// fails the request. The success payload keeps the keys that existing
// monitors and BDD tests depend on, and adds a checks map.
func (a *App) handleHealthz(c fiber.Ctx) error {
	checks, err := a.dependencyChecks(c)
	if err != nil {
		return err
	}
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
		"checks":            checks,
	})
}

// handleReadyz is the readiness probe used by the container health
// check. It fails with HTTP 503 when Postgres or the Redis stream
// lynx.raw_events is unreachable. The ready and error fields stay
// compatible with existing callers; checks names the dependencies.
func (a *App) handleReadyz(c fiber.Ctx) error {
	checks, err := a.dependencyChecks(c)
	if err != nil {
		flog.Sampled().Warn().Err(err).Msg("readyz failed")
		return c.Status(http.StatusServiceUnavailable).JSON(fiber.Map{
			"ready":  false,
			"error":  err.Error(),
			"checks": checks,
		})
	}
	return c.JSON(fiber.Map{"ready": true, "checks": checks})
}

func (a *App) dependencyChecks(c fiber.Ctx) (fiber.Map, error) {
	checks := fiber.Map{"postgres": "ok", "redis_stream": "ok"}
	var first error
	if a.store == nil {
		checks["postgres"] = "down"
		first = errDependency("postgres unavailable")
	} else if err := a.store.Ping(c.Context()); err != nil {
		checks["postgres"] = "down"
		first = err
	}
	if err := a.pingRedisStream(c); err != nil {
		checks["redis_stream"] = "down"
		if first == nil {
			first = err
		}
	}
	return checks, first
}

func (a *App) pingRedisStream(c fiber.Ctx) error {
	if a.outbox != nil {
		return a.outbox.PingStream(c.Context())
	}
	if a.rdb == nil {
		return errDependency("redis unavailable")
	}
	return a.rdb.Ping(c.Context()).Err()
}

func (a *App) dependencyFlags(c fiber.Ctx) (postgresUp, redisUp bool) {
	if a.store != nil && a.store.Ping(c.Context()) == nil {
		postgresUp = true
	}
	redisUp = a.pingRedisStream(c) == nil
	return postgresUp, redisUp
}

type depError string

func (e depError) Error() string { return string(e) }

func errDependency(msg string) error { return depError(msg) }

//go:fix inline
func boolPtr(v bool) *bool { return new(v) }
