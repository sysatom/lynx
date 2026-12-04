# Pipeline trigger cooldown

## Why

Homelab flaps (container restarts, brief network blips) can match the
same pipeline dozens of times in a minute. Channel delivery already
has a ~2s global throttle plus quiet hours / storm / digest, but that
does not stop the pipeline from running, writing runs, or calling
`http_request`.

## Decision

- Cooldown is on the **trigger**, not per action. It is optional and
  configured per pipeline (`cooldown_enabled` + `cooldown_seconds`,
  1 second to 7 days).
- The key is pipeline name + RawEvent type + source. The first match
  in a window runs; later matches are recorded as run status
  `suppressed` (not `stopped`, not `failed`) with a cooldown reason.
  They are not published to the DLQ and cannot be retried from Runs.
- State is a Postgres/Ent table `pipeline_cooldowns` with an atomic
  `INSERT ... ON CONFLICT ... WHERE last_triggered_at` claim so a
  restart does not reset the window.
- Applied in `HandleRawEvent` and `TriggerDefinition` (including MCP
  `trigger_pipeline`). Not applied to try-run, `RunDefinition` (Runs
  retry and DLQ retry), or channel Test.
- If the cooldown store is unset (unit tests without `WithCooldown`),
  enabled cooldowns do not fire; production wires the store.

## How we know

`go test ./pkg/pipeline ./internal/views ./internal/server ./internal/store`
and `go tool task lint`.
