package server

import (
	"net"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/sysatom/lynx/pkg/flog"
)

// accessLog records every request at debug level; the outcome status is
// only final after the error handler runs, so failures are logged by
// jsonError instead of here.
func accessLog(c fiber.Ctx) error {
	start := time.Now()
	err := c.Next()
	flog.Module("server").Debug().
		Str("method", c.Method()).Str("path", c.Path()).Str("ip", c.IP()).
		Int64("duration_ms", time.Since(start).Milliseconds()).
		Msg("http request")
	return err
}

// securityHeaders applies Host allowlisting and trusted proxy awareness.
func (a *App) securityHeaders(c fiber.Ctx) error {
	if len(a.cfg.AllowedHosts) > 0 {
		host := c.Hostname()
		ok := false
		for _, h := range a.cfg.AllowedHosts {
			if strings.EqualFold(h, host) {
				ok = true
				break
			}
		}
		if !ok {
			flog.Module("auth").Warn().Str("host", host).Str("ip", c.IP()).Msg("host not allowed")
			return fiber.NewError(fiber.StatusBadRequest, "host not allowed")
		}
	}
	if len(a.cfg.TrustedProxies) > 0 {
		ip := c.IP()
		trusted := false
		for _, cidr := range a.cfg.TrustedProxies {
			if matchHostOrCIDR(ip, cidr) {
				trusted = true
				break
			}
		}
		if trusted {
			if xff := c.Get("X-Forwarded-For"); xff != "" {
				parts := strings.Split(xff, ",")
				c.RequestCtx().SetUserValue("real_ip", strings.TrimSpace(parts[0]))
			}
			if proto := c.Get("X-Forwarded-Proto"); proto != "" {
				c.RequestCtx().SetUserValue("real_proto", proto)
			}
		}
	}
	return c.Next()
}

func matchHostOrCIDR(ip, rule string) bool {
	if ip == rule {
		return true
	}
	_, network, err := net.ParseCIDR(rule)
	if err != nil {
		return false
	}
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return false
	}
	return network.Contains(parsed)
}

var csrfMu sync.Mutex
var csrfBySession = map[string]string{}

func (*App) ensureCSRF(sessionID string) string {
	csrfMu.Lock()
	defer csrfMu.Unlock()
	if t, ok := csrfBySession[sessionID]; ok {
		return t
	}
	t := uuid.NewString()
	csrfBySession[sessionID] = t
	return t
}

func (a *App) requireCSRF(c fiber.Ctx) error {
	switch c.Method() {
	case fiber.MethodGet, fiber.MethodHead, fiber.MethodOptions:
		return c.Next()
	}
	sid, _ := c.Locals("session_id").(string)
	if sid == "" {
		return c.Next()
	}
	want := a.ensureCSRF(sid)
	got := c.Get("X-CSRF-Token")
	if got == "" {
		got = c.FormValue("csrf_token")
	}
	if got == "" || got != want {
		flog.Module("auth").Warn().Str("method", c.Method()).Str("path", c.Path()).Str("ip", loginKey(c)).Msg("csrf token invalid")
		return fiber.NewError(fiber.StatusForbidden, "csrf token invalid")
	}
	return c.Next()
}

type loginAttempt struct {
	Fails       int
	LockedUntil time.Time
}

var loginMu sync.Mutex
var loginAttempts = map[string]*loginAttempt{}

func loginKey(c fiber.Ctx) string {
	if v, ok := c.RequestCtx().UserValue("real_ip").(string); ok && v != "" {
		return v
	}
	return c.IP()
}

func checkLoginLock(c fiber.Ctx) error {
	loginMu.Lock()
	defer loginMu.Unlock()
	key := loginKey(c)
	ent := loginAttempts[key]
	if ent == nil {
		return nil
	}
	if time.Now().Before(ent.LockedUntil) {
		return fiber.NewError(fiber.StatusTooManyRequests, "login locked; try later")
	}
	return nil
}

func recordLoginFailure(c fiber.Ctx) {
	loginMu.Lock()
	defer loginMu.Unlock()
	key := loginKey(c)
	ent := loginAttempts[key]
	if ent == nil {
		ent = &loginAttempt{}
		loginAttempts[key] = ent
	}
	ent.Fails++
	if ent.Fails >= 5 {
		ent.LockedUntil = time.Now().Add(5 * time.Minute)
		ent.Fails = 0
		flog.Module("auth").Warn().Str("ip", key).Msg("login locked after repeated failures")
	}
}

func clearLoginFailures(c fiber.Ctx) {
	loginMu.Lock()
	defer loginMu.Unlock()
	delete(loginAttempts, loginKey(c))
}
