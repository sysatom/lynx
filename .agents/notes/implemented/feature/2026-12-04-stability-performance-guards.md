# Stability and performance guards

## Why

Lynx can run for months on a small homelab host. The risk is not a
missing feature but slow leaks: an unbounded Redis Stream, a single
huge retention DELETE, unlimited DB connections, connector stampede at
startup, a hung HTTP body, or a SIGTERM that NACKs in-flight work into
the DLQ. This change audits the outbox, store, connectors, HTTP
clients, and process lifecycle and tightens the weak points.

## Decision

- Transactional outbox was already correct (RawEvent + outbox row in
  one Postgres transaction). The drainer now claims with
  `FOR UPDATE SKIP LOCKED`, stale claims after 1 minute, a wake
  channel after ingest (500ms poll as fallback), and approximate
  `XTRIM MAXLEN ~` on `lynx.raw_events` (`retention.stream_maxlen`,
  default 100000; negative disables). DLQ length/TTL caps were already
  present.
- Outbox workers use a dedicated Redis client (Watermill
  `Subscriber.Close` would otherwise close the process client), a
  fixed pool (`pipelines.workers`, default 2, cap 16),
  `pipelines.run_timeout` (30s) on a `WithoutCancel` context so
  shutdown does not Nack mid-run, Watermill idle reclaim
  (`pipelines.claim_idle`, 60s), and a PEL sweeper that moves
  messages at `pipelines.max_deliveries` (5) to `lynx.pipeline_dlq`.
- Retention now also deletes raw events and pipeline runs (default 60
  days, same as events — a documented behavior change) and published
  outbox rows (7 days), always in batches of 1000 with a 50ms yield.
  Autovacuum is documented only; Compose Postgres is not rewritten.
- Event/run list queries already avoided raw payloads after
  `events.upstream_url` was persisted at projection. Composite
  indexes match list filters and cursor order. Search stays windowed;
  `pg_trgm` is not installed on unmanaged Postgres.
- `database/sql` pool caps: 25 / 10 / 30m, configurable.
- Shared `pkg/httpx` transport (dial 5s, TLS 5s, header 10s) and 2 MiB
  body cap for connectors, notify, and `http_request`. SMTP send uses
  a dial/IO deadline. Connectors jitter the first poll
  (`0..min(interval, 30s)`) and apply ±10% interval jitter, with
  exponential backoff to 30 minutes and sampled error logs.
- Graceful shutdown: Fiber + pprof + connector cancel, wait in-flight
  (`pipelines.shutdown_timeout`, 20s), then store and Redis.
- Ingest/hooks return 503 + `Retry-After: 5` when Postgres is
  unavailable or times out; validation stays 400. Redis is async, so a
  Redis blip does not fail ingest. BodyLimit and ingest rate limits
  were already in place.
- Optional `pprof.listen` (default off; bind loopback). Compose Redis
  AOF is enabled. `GOMEMLIMIT` is documented as an opt-in when the
  container is memory-capped. `/metrics` adds `go_goroutines` and Go
  memstats gauges. Health mentions the ops knobs.

## How we know

Package tests cover trim/normalize defaults, batch delete sizing,
pool caps, jitter bounds, HTTP body caps (`pkg/httpx`), and 503 +
Retry-After classification. Lint and touched-package `go test -count=1`
are recorded on the work branch. Burst, chaos, and soak procedures are
documented in `docs/testing/README.md` and were not run against a live
homelab stack.

## Leftover risk

PEL max-delivery uses a periodic `XPENDING` sweep rather than a
Watermill hook, so a poison message may wait up to ~15s before DLQ.
SMTP is deadline-bounded but still runs in the pipeline worker
goroutine (the worker pool is the isolation). First historical
retention of a large `raw_events` table will take time, though it is
batched. `PoolStats` idle cap is not exposed by `database/sql.Stats`.