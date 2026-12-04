# Operations: stability and performance

These knobs stay in `lynx.yaml`, Compose, and `/metrics`. There is no large
settings page for infrequent operator controls.

## Retention and Redis streams

Projected events, raw events, and pipeline run history default to 60 days
(`retention.event_days`, `retention.raw_event_days`,
`retention.pipeline_run_days`). Published outbox rows default to 7 days.
Cleanup runs hourly in batches of `retention.cleanup_batch` (1000) with
`retention.cleanup_sleep` (50ms) between batches so a large first cleanup
does not lock ingest.

`lynx.raw_events` is trimmed approximately to `retention.stream_maxlen`
(default 100000; set a negative value to disable). `lynx.pipeline_dlq`
keeps `retention.pipeline_dlq_maxlen` (1000) and
`retention.pipeline_dlq_ttl` (168h). Redis Streams do not drop ACK'd
entries on their own; these caps keep memory bounded on a small host.

The Compose Redis service enables AOF (`appendonly yes`,
`appendfsync everysec`) and stores data in a `lynx_redis` volume so a
host power loss is less likely to drop queued, not-yet-projected events.

## Workers, PEL, and shutdown

`pipelines.workers` (default 2, cap 16) is a fixed consumer pool.
`pipelines.run_timeout` (30s) is the total budget for projecting one
event and running matching pipelines, including action retries.
`pipelines.max_deliveries` (5) moves a Redis pending entry to the
pipeline DLQ after too many deliveries. `pipelines.claim_idle` (60s)
is the idle reclaim window (Watermill XCLAIM).

On SIGINT/SIGTERM Lynx stops accepting HTTP and connector polls first,
waits up to `pipelines.shutdown_timeout` (20s) for in-flight outbox
work to finish and ACK, then closes PostgreSQL and Redis.

Ingest still writes the raw event and the outbox row in one Postgres
transaction. Redis is filled by the outbox drainer (wake channel, 500ms
poll as fallback). A Redis blip does not fail ingest; a Postgres outage
or timeout on `POST /api/v1/ingest/events` (and inbound hooks) returns
**503** with `Retry-After: 5` so exporter CLIs can back off. Validation
errors stay **400**. `ingest.max_body_bytes` and the ingest rate limit
are unchanged.

## Database pool and search

`postgres.max_open_conns` (25), `max_idle_conns` (10), and
`conn_max_lifetime` (30m) cap the Ent/`database/sql` pool. Size this
below your Postgres `max_connections`.

Event list search is already limited to the panel time window
(`panel.default_days` and the list filters). Lynx does not install
`pg_trgm`. Event and run list APIs and pages load summary columns only;
full raw payloads are fetched on the event detail view.

On a Postgres instance that Lynx's Compose file manages, you may lower
`autovacuum_vacuum_scale_factor` (for example 0.05) on high-delete
tables so disk is reclaimed after retention. Do not change this on an
unmanaged shared cluster without review.

## HTTP clients and connectors

Connectors, webhook delivery, and `http_request` share one HTTP
transport (dial 5s, TLS handshake 5s, response header 10s) and cap
response bodies at `action.http_max_body` (2 MiB). Connector first polls
are jittered by up to 30s (or the poll interval, whichever is smaller).
Failed polls use exponential backoff up to 30 minutes and reset on the
next success. Repeated failures are logged every fifth attempt at error
level to avoid log storms.

## GOMEMLIMIT, pprof, and /metrics

If you cap the Lynx container (for example 512MiB), set `GOMEMLIMIT` to
about 75–80% of that limit (for example `384MiB`). The Compose file
documents this as an opt-in comment; Lynx does not force a memory limit.

Optional pprof is off by default. Set `pprof.listen` to a loopback
address such as `127.0.0.1:6060`, then:

```bash
curl -sO http://127.0.0.1:6060/debug/pprof/heap
curl -sO http://127.0.0.1:6060/debug/pprof/goroutine
go tool pprof heap
```

Do not bind pprof to a LAN panel port. `/metrics` includes
`go_goroutines`, `go_memstats_alloc_bytes`, `go_memstats_sys_bytes`,
and `go_memstats_heap_inuse_bytes` for burst and soak observation.

Burst, chaos, and soak procedures are documented in
[Testing: stability checks](../testing/README.md#stability-checks).
Run them only against a disposable stack, never a live homelab you care
about.
