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
| Pipeline: set action | set writes `{{ .vars.<name> }}` for later steps; reserved names (`raw_event`/`payload`/`type`/`source`/`title`/`vars`) and invalid names are rejected at save |
| Pipeline: condition action | `when` must yield a recognizable boolean; `on_false` `stop` (default, status `stopped`, not sent to DLQ), `fail`, `skip_next`, and forward-only `goto`; a non-boolean `when` fails the run |
| Pipeline: stop action | A `stop` step ends the run as `stopped` without later steps or a DLQ entry |
| MCP: SDK surface with ingest-token auth | Ingest-token MCP access, `initialize` / `tools/list`, `list_events`, `trigger_pipeline` re-running one named pipeline, tool error for unknown RawEvent ids or missing pipeline names |
| Connector: Miniflux polling | Silent baseline, then a new entry projects to `miniflux.entry.created` exactly once (duplicate poll is a no-op) |
| Connector: Transmission polling | Silent baseline, then `torrent.completed` / `torrent.added` / `torrent.removed` |
| Connector: Memos polling | Silent baseline, then `memos.memo.created` exactly once |
| Connector: Gitea polling | Silent baseline, then `gitea.issue.created` and `gitea.issue.closed` |
| Connector: Shiori polling | Silent baseline, then `shiori.bookmark.created` exactly once |
| Connector: Karakeep polling | Silent baseline, then `karakeep.bookmark.created` exactly once |
| Connector: Kanboard polling | Silent baseline, then `kanboard.task.created` / `task.closed` / `task.reopened` |
| Connector: Firefly III polling | Silent baseline, then `fireflyiii.transaction.created` exactly once |
| Connector: Drone polling | Silent baseline, then `drone.build.created` and `drone.build.failed` |
| Connector: Trilium polling | Silent baseline, then `trilium.note.created` exactly once |
| Connector: NocoDB polling | Silent baseline, then `nocodb.record.created` exactly once |
| Connector: Uptime Kuma polling | Silent baseline, then `uptimekuma.monitor.went_down` and `monitor.recovered` |
| Connector: NetAlertX polling | Silent baseline, then `netalertx.device.disconnected` and `device.connected` |
| Connector: Wakapi polling | Silent baseline and same-day re-poll emit no `wakapi.day.summarized` (a new finished UTC day is covered in the package unit test) |
| Connector: Komga polling | Silent baseline, then `komga.book.created` and `komga.series.created` |
| Connector: MeTube polling | Silent baseline, then `metube.download.finished`; queue/pending rows are ignored |
| Connector: Navidrome polling | Silent baseline, then `navidrome.album.added` exactly once |
| Connector: Duplicati polling | Silent baseline, then `duplicati.backup.completed` and `duplicati.backup.failed` |
| Connector: n8n polling | Silent baseline, then `n8n.execution.succeeded` / `execution.failed`; running executions are ignored |
| Connector: Grafana polling | Silent baseline of an already-active alert, then `grafana.alert.resolved` and a new `grafana.alert.firing` |
| Connector: Prometheus polling | Silent baseline of an already-firing alert, then `prometheus.alert.resolved` and a new `prometheus.alert.firing` |
| Connector: Flowbot polling | Silent baseline, then `flowbot.pipeline.succeeded` / `pipeline.failed` and `flowbot.workflow.failed`; in-progress runs are ignored |
| Connector: GitHub webhook mapping | Official issue/PR/push/release samples project to Events; redelivery is idempotent; unmapped `ping` / `issues.labeled` are acknowledged only; a bad signature is rejected |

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
