# BDD coverage for polling connectors and the GitHub webhook

## Why

Acceptance specs in `tests/specs` already drove one polling path
(Miniflux, through the shared `minifluxtest` fake) and the ingest,
auth, pipeline, and MCP surfaces. The other twenty-one polling
connectors and the GitHub webhook mapper were covered only by package
unit tests and testdata. The specs README also omitted the existing
Miniflux row.

## Decision

- Keep the Miniflux spec as-is. Add one Ginkgo Describe per remaining
  polling connector, plus a GitHub webhook Describe, all against the
  real in-process server, PostgreSQL, and Redis.
- HTTP vendors are stubbed with `tests/specs/fakes` (httptest), shaped
  like the package unit-test fakes and their `testdata` records:
  baseline row on first contact, then a mutation that should emit the
  main event types (and, where the vendor has them, ignored
  pending/running/queue rows, close/reopen or resolve/fire transitions,
  and an idempotent re-poll). Fixtures are invented public-API records,
  not operator data or real credentials.
- GitHub stays a webhook. The spec posts official samples from
  `internal/server/oauth/github/testdata/`, signed with
  `X-Hub-Signature-256`, and checks mapped issue/PR/push/release
  deliveries project to Events, redelivery is idempotent, unmapped
  payloads (`ping`, `issues.labeled`) are acknowledged only, and a bad
  signature is rejected.
- Wakapi's `wakapi.day.summarized` event is emitted when the stored
  cursor lags a newly finished UTC day. A same-day BDD run cannot
  advance that calendar, so the spec asserts silent baseline and
  idempotent re-poll; the unit test injects a lagging cursor to cover
  emission.
- Connector specs `Skip` when `LYNX_BDD_BASE_URL` points at an
  already-running server, because that process does not have these
  fakes wired in. The default `go tool task test:specs` path (ephemeral
  containers + in-process server) runs them.

## Gave up

Pipeline `set` / `condition` / `stop` acceptance coverage. That was
out of this request's scope.

## How we know

`go test` (without the `integration` tag) and `go tool task lint`
stay green. `go test -tags integration -c` compiles the specs
package. Full `go tool task test:specs` needs Docker for the
ephemeral Postgres/Redis stack.
