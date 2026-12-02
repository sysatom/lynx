# Outbound HTTP clients use resty

## Why

The flowbot alignment audit (2026-12-02-flowbot-alignment-log-config-cli-specs-mcp)
left HTTP clients as a noted divergence: flowbot's clients are built on
`resty.dev/v3`, while Lynx hand-rolled `net/http` calls in the exporter
SDK, notify delivery, the pipeline `http_request` action, and the Docker
exporter. The owner asked for resty.

## Decision

- Add `resty.dev/v3` v3.0.0-rc.4 (flowbot's exact version, from the local
  module cache) and rebuild every own-code outbound client on it:
  - `pkg/exporter`: `Client` keeps its `BaseURL`/`Token` fields and
    per-request URL construction; internally a resty client (30s timeout)
    sets the bearer and JSON headers. The exported `HTTPClient` field is
    removed (pre-1.0; the only caller is `cmd/exporter/docker`).
  - `pkg/notify`: webhook and ntfy delivery go through one resty client
    (10s timeout) and a shared `post` helper; error strings
    (`webhook status 502`, ...) are unchanged.
  - `pkg/pipeline`: the runner's client is resty with the configured
    action timeout. `HTTPPolicy.CheckURL` still runs before any request,
    so the SSRF gate is untouched; headers/body/status handling keeps
    the previous error shapes.
  - `cmd/exporter/docker`: resty wraps the existing socket/npipe
    transport via `NewWithClient`, with client-level
    `SetResponseDoNotParse(true)` so the events stream stays readable
    line by line from `resp.Body`.
- No retries anywhere. Resty's default is no retry, and enabling it
  would change delivery semantics (duplicate webhooks/notifications,
  duplicate ingest posts are idempotent server-side but exporter
  batching does not need the extra calls).

## Gave up

- flowbot's `pkg/client` resource-client structure and its debug
  `OnError` hooks: Lynx has one ingest endpoint for exporters, not a
  CLI resource catalog.
- Test-harness HTTP (`tests/specs`) stays on `net/http`: it needs raw
  cookie jars, CSRF headers, and non-JSON protocol probes, and flowbot's
  specs do the same.
- GitHub OAuth stays on `golang.org/x/oauth2`'s transport, which is the
  library-managed client in both projects.

## How we know

- New behavior tests: `pkg/exporter/client_test.go` (auth header, JSON
  content type, result parsing, error status carries the body) and
  `pkg/notify/notify_test.go` (webhook JSON payload, ntfy topic path and
  Title header, 502 surfaces as `webhook status 502`).
- Existing `pkg/pipeline` engine tests (real loopback `http_request`)
  pass unchanged, and the BDD pipeline specs re-verify both actions
  end to end.
- `go tool task lint`, `go tool task test`, and
  `go tool task test:specs` pass with the local module cache.
