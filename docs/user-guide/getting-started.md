# Getting started

Lynx is a LAN event hub. By default it listens on `0.0.0.0:6123`. Do not
port-forward it to the public Internet without a TLS reverse proxy.

You need PostgreSQL and Redis, a `lynx.yaml`, and `LYNX_MASTER_KEY` (32+
bytes). The master key seals TOTP and OAuth secrets; keep it stable after
setup. Rotating it invalidates those secrets. See
[`docs/reference/config.yaml`](../reference/config.yaml) for the full
template.

## Run with Docker Compose

`deployments/docker-compose.yaml` starts PostgreSQL, Redis, and the Lynx
server image built from `deployments/Dockerfile`. The compose file mounts
[`docs/reference/config.compose.yaml`](../reference/config.compose.yaml),
which points Postgres and Redis at the compose service names.

From the repository root (bash):

```bash
export LYNX_MASTER_KEY=dev-master-key-change-me-32bytes!!
docker compose -f deployments/docker-compose.yaml up -d --build
```

PowerShell:

```powershell
$env:LYNX_MASTER_KEY = "dev-master-key-change-me-32bytes!!"
docker compose -f deployments/docker-compose.yaml up -d --build
```

Compose fails to start Lynx if `LYNX_MASTER_KEY` is unset. To customize
config, copy `docs/reference/config.compose.yaml` and point the Lynx
service volume at your file.

Build the server image on its own:

```bash
docker build -f deployments/Dockerfile -t lynx:local .
```

## Run the binary locally

You can still start only the dependencies with Compose and run the
server on the host (the default template uses `localhost` for Postgres
and Redis):

```bash
docker compose -f deployments/docker-compose.yaml up -d postgres redis
cp docs/reference/config.yaml lynx.yaml
# set LYNX_MASTER_KEY, then:
go run ./cmd/lynx --config lynx.yaml
```

The binary looks for `lynx.yaml` in the working directory unless you pass
`--config`.

## First-time setup

Open `http://127.0.0.1:6123/app/setup` (or the host you published). Setup
creates the single owner account, enrolls TOTP, prints recovery codes,
and issues a bootstrap ingest token. Save all of those before you leave
the page; the plaintext token is shown only once.

Then sign in at `/app/login` with the password and a TOTP (or recovery)
code. You can issue more ingest or read-only tokens later on the Tokens page,
add a note (and a source allowlist on ingest tokens), and revoke a token
when a node is retired; see [Ingest and tokens](./ingest.md).

If TOTP and recovery codes are lost, follow
[break-glass auth reset](../developer-guide/break-glass.md).

## The panel

After sign-in the top navigation is Events, Stats, Pipelines,
Notifications, Health, Apps, Audit, and About. The footer also links
to About and Audit. Health shows outbox and store counters, Postgres and Redis
Stream reachability, a Refresh control, and compact links to the
`/healthz` and `/readyz` JSON probes. `/healthz` is a liveness-oriented
JSON probe (existing keys are unchanged; a `checks` map is added).
`/readyz` is the readiness probe: it returns HTTP 503 when Postgres or
the Redis stream `lynx.raw_events` is unreachable, and is what the
container health check uses. Both probes are unauthenticated.
`GET /version` is also public and returns `version` (`Buildtags`) and
`buildstamp` for the running binary.

`GET /metrics` exposes Prometheus text (ingest counters, outbox depth,
pipeline DLQ depth, per-connector consecutive failures, and Go runtime
gauges such as `go_goroutines` and `go_memstats_heap_inuse_bytes`). It
does not use the panel session cookie. The endpoint is enabled by
default and is unauthenticated on the process listen address unless you
set `metrics.token` in `lynx.yaml` (then send `Authorization: Bearer`).
Set `metrics.enabled: false` to unbind it. Keep Lynx on a trusted LAN
or behind a reverse-proxy allowlist; do not expose `/metrics` to the
public Internet without a token and TLS. See
[Operations](./operations.md) for retention, stream trim, pool caps,
GOMEMLIMIT, and optional pprof (`pprof.listen`).

The Light / Dark control in the top bar (and in the corner of the
sign-in and setup pages) switches the panel theme immediately. Lynx
follows the operating-system color scheme until you press the button;
after that, the choice is stored in this browser (`localStorage` key
`lynx-theme`) and is reused on the next visit.
