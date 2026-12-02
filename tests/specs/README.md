# BDD specs

Cross-boundary acceptance tests live here. They run black-box HTTP against
a real Lynx server backed by real PostgreSQL and Redis, so they cover what
unit tests cannot: ingest -> RawEvent persistence -> transactional outbox
-> Redis drain -> Event projection -> Pipeline actions -> Notification /
http_request delivery, plus the setup/login/TOTP flow and the MCP surface.

| Spec | Behavior |
|------|----------|
| `TestIngest_ProjectsEvent_Behavior` | Token auth and batch validation, RawEvent persistence, idempotent re-ingest of `(source, external_id)`, 1:1 Event projection (explicit title vs Catalog template), `/healthz` counts |
| `TestAuth_SetupLoginTOTP_Behavior` | One-shot setup, single-use setup TOTP verification, one-shot pending login, wrong password/TOTP rejection, recovery-code login (single use), session + CSRF logout |
| `TestPipeline_NotifyAction_Behavior` | Closed action set, notify step renders templates into an in-app Notification, disabling a Pipeline stops delivery |
| `TestPipeline_HTTPRequestAction_Behavior` | http_request step performs a real call with rendered body and headers |
| `TestMCP_IngestTokenTools_Behavior` | Ingest-token MCP access, `list_events`, `trigger_pipeline` re-running pipelines, 404 for unknown RawEvent ids |

## Running

Without `LYNX_BDD=1` every spec skips, so the default suite stays green
without Docker. Do not claim BDD passed if it was skipped.

```bash
# Unit + skipped specs (no Docker needed):
go test ./tests/specs/...

# Full BDD, ephemeral stack (requires Docker):
LYNX_BDD=1 go test ./tests/specs/... -count=1 -v
```

In PowerShell:

```powershell
$env:LYNX_BDD = '1'
go test ./tests/specs/... -count=1 -v
```

With `LYNX_BDD=1` and no other configuration, the harness starts ephemeral
`postgres:16-alpine` and `redis:7-alpine` containers on random loopback
ports (removed afterwards), boots the real server in-process with
`127.0.0.0/8` allowlisted for `http_request`, runs setup once, and shares
that stack across specs. Specs isolate themselves with unique sources,
event types, and pipeline names, so they must run with `-count=1` against
the shared single-owner server (setup verification and recovery codes are
single-use by design).

CI runs exactly this ephemeral mode in the `bdd` job of
`.github/workflows/build.yml` on every push and pull request; because
`LYNX_BDD=1` makes a missing Docker a hard failure rather than a skip, a
green `bdd` job means the specs really ran.

To run against a stack you manage instead, point the harness at it:

```bash
LYNX_BDD=1 LYNX_BDD_BASE_URL=http://127.0.0.1:6123 go test ./tests/specs/... -count=1 -v
```

External mode requires a fresh, empty database (setup must not have run
yet) and, for the http_request spec, `action.http_allow_cidrs` covering
`127.0.0.0/8` on that server.
