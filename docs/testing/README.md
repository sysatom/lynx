# Testing

Tests describe **behavior**, not correctness. Name tests after the observable outcome.

| Change | Required |
|--------|----------|
| Pure logic in a Go package | Table-driven unit tests |
| HTTP / ingest / auth / pipeline surfaces | Unit tests and BDD under `tests/specs/` when Docker is available |
| Docs / AGENTS / comment-only | No tests |

Without Docker: run `go tool task test` (or package-scoped `go test`). Do not claim BDD passed if skipped.

The full quality gate, locally and in CI, is `go tool task check`
(generate-sync, exporter cross-vet, lint, `go test -race ./...`, and
Docker-backed specs). See the [developer guide](../developer-guide/README.md#quality-gate).

Test naming: `Test<TypeOrFunc>_<Behavior>`.

## Stability checks

Use these only against a disposable Lynx stack (for example the project's
test Compose or a throwaway `deployments/docker-compose.yaml` overlay).
Do not pause Redis or burst thousands of events at a production homelab.

### Burst test

Drive `POST /api/v1/ingest/events` at roughly 20× normal rate for about
10 seconds (1,000–3,000 events with mixed `type` values). `hey` example
against a local disposable instance (adjust the token and listen address):

```bash
hey -n 2000 -c 20 -m POST \
  -H "Authorization: Bearer $LYNX_INGEST_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"events":[{"source":"burst","external_id":"CHANGE-ME","type":"burst.item.created","title":"burst"}]}' \
  http://127.0.0.1:6123/api/v1/ingest/events
```

Watch `docker stats` and `GET /metrics` for `go_goroutines`,
`go_memstats_heap_inuse_bytes`, and `lynx_outbox_depth`. Memory and
goroutine counts should recede after the burst; the outbox should drain
without a one-way climb.

### Chaos test

While ingest and a simple pipeline are running:

1. `docker compose -f deployments/docker-compose.yaml pause redis` for
   about 15 seconds, then `unpause`. Ingest should still accept writes
   (Postgres + outbox). After Redis returns, `lynx_outbox_depth` should
   catch up.
2. Point one notify webhook at an endpoint that returns HTTP 500 or
   blackholes. That channel should back off or land in the pipeline DLQ
   without stalling other channels or event projection.

### Soak test

Leave a disposable or dedicated instance running for seven days.
Compare day 1 and day 7: `go_goroutines`, `go_memstats_heap_inuse_bytes`,
Redis memory, and Postgres table size (events, raw_events, pipeline_runs).
A healthy trend is a stable sawtooth, not a one-way climb.
