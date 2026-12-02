# Spec gaps: Docker API exporter, MCP auth + trigger, BDD skip gate

## Why

Three pre-1.0 Spec gaps blocked correct foundations: the Docker exporter only read stdin (fragile for daemons), MCP required a browser session (blocking external agents), and `tests/specs` had no runnable package so CI/docs could not express SkipUnlessIntegration.

## Decision

1. **Docker exporter** prefers Engine `/events` via `net/http` + unix/npipe dialer (honors `DOCKER_HOST`; defaults `unix:///var/run/docker.sock` / `npipe:////./pipe/docker_engine`). Falls back to stdin when `LYNX_DOCKER_STDIN=1` or API ping fails. Avoided full moby client to keep Go 1.27 deps light; `go-winio` only for Windows npipe. sonic for JSON; marshal errors propagate.
2. **MCP** auth is session OR Bearer ingest token. Added `trigger_pipeline` (`raw_event_id` → `GetRawEvent` → named pipeline). The named-only run is in `2026-12-03-mcp-trigger-pipeline-named.md`. Kept `list_events` / `list_pipelines`. Softened GitHub OAuth to `read:user` (webhooks do not need `repo`).
3. **Specs** use stdlib `testing` + `t.Skip` unless `LYNX_BDD=1` — no ginkgo/gomega until Docker BDD lands.

## Gave up

- Streaming stdin-only as the primary Docker path.
- Session-only MCP (agents must use ingest tokens or login).
- Early Ginkgo dependency weight.

## How we know

- `go test ./tests/specs/...` passes without Docker (skip).
- `go tool task lint` / package tests for `internal/server` and `cmd/exporter/docker` build.
