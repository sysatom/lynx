# Server logs cover lifecycle, security events, and writes

## Why

Only `app.go` (listen/retention) and `outbox.go` (drain/handle errors)
logged anything. Everything else in `internal/server` was silent: an
operator could not tell from the log that a login had been locked out,
an ingest token rejected, a pipeline saved, or the process shut down,
and `Shutdown` discarded every close error with `_ =`.

## Decision

- One log point per concern, at the seam that already owns it:
  - `jsonError` is the single handler-error log (5xx at error, 4xx at
    debug, with method/path/status). Handlers keep returning errors
    instead of logging them, so a failure is logged once, not per layer.
  - `accessLog` middleware logs method/path/ip/duration at debug. It
    deliberately does not log status: in Fiber the error handler writes
    the final status after the middleware chain returns.
  - Security rejections log at warn where they happen, because the
    reason is lost by the time the generic error reaches `jsonError`:
    login/TOTP failure and lockout, recovery-code consumption, ingest
    auth failure and rate limiting, CSRF/Host rejection, GitHub webhook
    signature mismatch (`module=auth|ingest|github`).
  - Successful writes log at info with IDs and counts only: setup,
    login, token create/delete, ingest batch (received/created/
    duplicates), GitHub webhook stored, OAuth linked, pipeline
    save/create/enabled/delete, notify channel save, MCP
    `trigger_pipeline`.
  - Background: outbox drain publishes at debug, DLQ delivery at warn
    (pipeline + raw_event_id only), `Shutdown` logs its start and every
    close error, enabled polling connectors are listed at startup.
    `readyz` dependency failures reuse the existing sampled logger so
    a down dependency stays visible without probe-rate flooding.
- Fields carry identifiers (token_id, pipeline, raw_event_id, ip),
  never secrets or bodies: no passwords, TOTP/recovery codes, token
  plaintext, cookies, signatures, payloads, or pipeline error text
  (the DLQ payload already stores that; the log only points at it).

## Gave up

- Per-handler error logging in read endpoints (list events, stats,
  pages). `jsonError` already covers their failures with path and
  status; duplicating it per handler adds noise, not signal.
- Info-level access log. Every health probe and static asset would
  print a line forever; request detail is a debug tool, while real
  failures already surface at error/warn through `jsonError`.
- Logging session-expired and unmapped GitHub webhook events above
  debug. Both are routine client noise, not operator signal.

## How we know

- `TestJSONError_LogsServerErrors_Behavior`,
  `TestJSONError_ClientErrorsStayDebug_Behavior`, and
  `TestAccessLog_LogsRequest_Behavior` in `internal/server` capture
  real flog JSON output and assert module/level/fields.
- `go tool task lint` and `go test ./internal/server/` pass.
