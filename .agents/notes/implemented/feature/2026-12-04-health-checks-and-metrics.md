# Standard health checks and lightweight Prometheus /metrics

## Why

`/healthz` already queried the store and outbox, so a down Postgres or
Redis often failed the probe, but `/readyz` only PINGed Redis and did
not check the outbox stream. External monitors (Prometheus, Uptime
Kuma, Beszel) also had no cookie-free Prometheus text with ingest
throughput, outbox lag, DLQ depth, or connector consecutive failures.

## Decision

Keep `/healthz` unauthenticated and keep its success JSON keys
(`status`, `warning`, `outbox_depth`, `raw_events`, `events`,
`event_retention_d`). Add a `checks` map (`postgres`, `redis_stream`).
Treat `/readyz` as readiness: Ping Postgres and Ping + XLEN
`lynx.raw_events`. Compatible `ready` / `error` fields stay; failures
are HTTP 503 with `checks`.

Add `GET /metrics` in Prometheus text format 0.0.4, written by hand
(no new Prometheus client dependency). Series: `lynx_up`,
`lynx_dependency_up{name="postgres|redis_stream"}`,
`lynx_ingest_events_total{result="received|created|duplicate"}`
(process-local atomics; restart resets), `lynx_outbox_depth`,
`lynx_pipeline_dlq_depth`,
`lynx_connector_consecutive_failures{connector}`. Depths reuse the
existing Redis streams; failures reuse `connector_state`.

Auth: `metrics.enabled` defaults true (`*bool` so a token-only yaml
does not disable it). Optional `metrics.token` requires
`Authorization: Bearer`. An empty token leaves `/metrics` open on the
listen address, like `/healthz`. Document LAN trust and setting a
token. `enabled: false` returns 404. Do not log the token. The Health
page shows Postgres / Redis Stream OK or Down (no raw errors), links
`/readyz` next to `/healthz`, and mentions `/metrics` without a
clickable href that might 401.

## Gave up

A separate metrics bind address, a Prometheus client library, and a
durable ingest counter in Postgres. Scrape failures of optional
connector state are omitted rather than failing the whole scrape.

## How we know

`TestHandleMetrics_DefaultOpenAndTokenAndDisabled` covers open, bearer,
and disabled. `TestHandleReadyz_FailsWhenDependenciesDown` covers 503
and `checks` when store/outbox are absent. Config defaults are covered
in `pkg/config`. Health page tests cover `/readyz`, dependency Down,
and no `/metrics` link.
