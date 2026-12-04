# Scoped read-only API tokens

## Why

Ingest tokens are for reporting events. The web panel uses a session
plus TOTP. There was no convenient way for a Homelab dashboard
(Homepage, a Raycast plugin, or a status-page script) to show recent
alerts or pipeline DLQ depth without a session.

## Decision

- One scope per token, persisted as `api_tokens.scope`: `ingest`
  (default) or `read`. Kind is chosen at issue time and cannot be
  changed later. Existing rows migrate to `ingest` (column added with
  DEFAULT `'ingest'` before `Schema.Create`, then empty/null backfilled).
- Tokens page only: Kind select (Ingest vs Read-only), Scope column,
  source allowlists hidden for read-only tokens. Name, note, edit, and
  revoke stay. The plaintext secret is shown only once at create.
- Read HTTP APIs accept a panel session or a Bearer read-only token:
  `GET /api/v1/events` (optional `limit`, default/max 50, optional
  `severity`), `GET /api/v1/stats`, and a small `GET /api/v1/pipeline-dlq`
  returning `{depth}`. Window remains `panel.default_days`.
- Ingest tokens are rejected with 403 on those read APIs. Read-only
  tokens are rejected with 403 on ingest and webhook ingest. Missing or
  invalid tokens remain 401. `/app/*` stays session-only.
- MCP accepts a session or any valid API token. Read-only tokens may
  use `list_events`, `get_event`, `list_pipelines`, `list_pipeline_runs`,
  `list_dlq_entries`, `summarize_events`, and `dry_run_pipeline`.
  `trigger_pipeline` is omitted and denied. Ingest tokens keep their
  previous MCP access, including `trigger_pipeline`.
- `last_used_at` updates after a successful ingest or a successful
  read HTTP API, debounced to at most once a minute. MCP does not bump
  it. Audit `token.create` records `scope` and never the secret.
- Read HTTP APIs share the ingest per-token rate limiter
  (`ingest.rate_per_minute`). `/healthz` and `/readyz` stay
  unauthenticated. `/metrics` stays on `metrics.token` when set.

## How we know

`go test -count=1` on `./internal/store`, `./internal/server`, and
`./internal/views`, plus `go tool task lint`. Integration specs in
`tests/specs/read_token_test.go` when Docker Desktop is running.