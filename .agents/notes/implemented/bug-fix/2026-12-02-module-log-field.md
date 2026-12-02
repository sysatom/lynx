# Module loggers now name their module in log output

## Why

A connector poll failure was logged as `error poll failed
error="vendor http status 401"` with no indication of which connector
failed. `docs/architecture/connectors.md` already promises failures are
visible in the `connector.<name>` log module, and `Runner` already logs
through `flog.Module("connector." + c.Name())`, but the output carried
no module name anywhere: operators had to probe every vendor endpoint
by hand to find the failing one.

## Decision

- Root cause was in `flog.Module`, not the call site: it selected a
  per-module log level but never attached the name to the logger. It
  now builds the logger with a `module` field (`module=connector.memos`
  in console output, `"module":"connector.memos"` in JSON). This fixes
  every caller at once: `connector.*`, `outbox`, and `server` logs are
  now attributable.
- `setModuleLevelLocked` applies the same field, so modules with a
  configured `log.module_level` are tagged too, not only the fallback
  path.
- `Init` clears the cached module loggers and levels before applying
  the new config, so a re-`Init` cannot keep serving loggers bound to
  the previous writer or level.

## Gave up

- Adding a one-off `connector` field at the Runner call site. It would
  have fixed the single reported line but left `outbox` and `server`
  logs equally anonymous, and duplicated information the module name
  already carries.
- Including vendor response bodies in `HTTPError` to distinguish 401s.
  A vendor error body could echo credentials, and this error is logged
  and stored; the module field solves attribution without that risk.

## How we know

- `TestModule_LogOutputNamesModule_Behavior` in `pkg/flog` captures
  real JSON log output and asserts the `module` field appears for both
  the fallback path and a module with a configured level (whose
  below-level message stays suppressed).
- `go tool task lint` and `go test ./pkg/flog/ ./pkg/connector/...`
  pass.
