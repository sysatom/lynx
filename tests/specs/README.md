# BDD specs

Cross-boundary acceptance tests live here, written with Ginkgo/Gomega like
flowbot's `tests/specs`. They run black-box HTTP against a real Lynx server
backed by real PostgreSQL and Redis, so they cover what unit tests cannot:
ingest -> RawEvent persistence -> transactional outbox -> Redis drain ->
Event projection -> Pipeline actions -> Notification / http_request
delivery, plus the setup/login/TOTP flow and the MCP surface.

| Spec | Behavior |
|------|----------|
| Ingest: RawEvent persistence and Event projection | Token auth and batch validation, RawEvent persistence, idempotent re-ingest of `(source, external_id)`, 1:1 Event projection (explicit title vs Catalog template), `/healthz` counts |
| Auth: setup, login, and TOTP | One-shot setup, single-use setup TOTP verification, one-shot pending login, wrong password/TOTP rejection, recovery-code login (single use), session + CSRF logout |
| Pipeline: notify action | Closed action set, notify step renders templates into an in-app Notification, disabling a Pipeline stops delivery |
| Pipeline: http_request action | http_request step performs a real call with rendered body and headers |
| MCP: SDK surface with ingest-token auth | Ingest-token MCP access, `initialize` / `tools/list`, `list_events`, `trigger_pipeline` re-running one named pipeline, tool error for unknown RawEvent ids or missing pipeline names |

## Running

The specs sit behind the `integration` build tag, so the default
`go test ./...` does not compile them and stays green without Docker.
Do not claim BDD passed if the suite did not run.

```bash
# Full BDD, ephemeral stack (requires Docker):
go tool task test:specs

# Same, with CI JUnit output:
go tool task test:specs:ci
```

In PowerShell the same `go tool task` commands apply.

Without other configuration, the harness starts ephemeral
`postgres:16-alpine` and `redis:7-alpine` containers via testcontainers
(terminated afterwards), boots the real server in-process with
`127.0.0.0/8` allowlisted for `http_request`, runs setup once, and shares
that stack across specs. Specs isolate themselves with unique sources,
event types, and pipeline names, and run serially against the shared
single-owner server (setup verification and recovery codes are
single-use by design).

CI runs the ephemeral mode in the `bdd` job of
`.github/workflows/build.yml` on every push and pull request via
`go tool task test:specs:ci`; a missing Docker is a hard failure, so a
green `bdd` job means the specs really ran.

To run against a stack you manage instead, point the harness at it:

```bash
LYNX_BDD_BASE_URL=http://127.0.0.1:6123 go tool task test:specs
```

External mode requires a fresh, empty database (setup must not have run
yet) and, for the http_request spec, `action.http_allow_cidrs` covering
`127.0.0.0/8` on that server.
