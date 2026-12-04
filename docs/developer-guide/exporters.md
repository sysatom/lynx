# Exporters

Exporters are standalone CLIs under `cmd/exporter/<name>`. They turn
external records into Lynx [RawEvents](../architecture/naming.md) by
calling `POST /api/v1/ingest/events`. They never write the database.

Operator steps for issuing ingest tokens and calling the ingest API are
in the [user guide](../user-guide/ingest.md). Binary naming is
`lynx-exporter-<name>`, as in [architecture naming](../architecture/naming.md).

## Contract

Use `pkg/exporter.Client` with a Lynx base URL and an ingest API token.
Exporters have no config file; they read environment variables:

| Variable | Role |
|----------|------|
| `LYNX_URL` | Server base URL; default `http://127.0.0.1:6123` |
| `LYNX_TOKEN` | Ingest API token; required |
| `LYNX_LOG_LEVEL` | Log level for `pkg/flog` (default `info`) |

`Client.Ingest` POSTs `{"events":[...]}` to `/api/v1/ingest/events` with
`Authorization: Bearer <token>`. Map each external record to
`event.IngestItem` with a stable `(source, external_id)` so retries do
not create duplicate facts. Prefer catalog-friendly types in
`<source>.<entity>.<event>` form, and set `title` when the source has
one.

`Client.Heartbeat` POSTs `{"source":"<name>"}` to
`/api/v1/ingest/heartbeat` on a fixed cadence (Docker: immediately,
then every 30s). The Apps page treats an exporter as Connected only
while `last_alive_at` is within 90s; event ingest alone updates
`last_seen_at` and does not keep the process Connected.

## Add a new exporter

```text
cmd/exporter/<name>/main.go
```

Build the binary as `lynx-exporter-<name>`. The Docker events exporter
under `cmd/exporter/docker` is the reference implementation.

## Docker events exporter

`lynx-exporter-docker` is currently the only exporter in the tree. It
heartbeats `source=docker` for process liveness and ingests Docker
*container* events (the Engine API request is filtered to
`type=container`).

It prefers the Docker Engine events API, using `DOCKER_HOST` when set,
otherwise the platform default (`unix:///var/run/docker.sock` on Unix,
`npipe:////./pipe/docker_engine` on Windows). If `LYNX_DOCKER_STDIN=1`
is set, or the API is unreachable, it reads `docker events --format "{{json .}}"`
JSON lines from stdin.

Only a finite set of actions is ingested; anything else is skipped:

| Docker action | Lynx type |
|---------------|-----------|
| `create` | `docker.container.created` |
| `start` | `docker.container.started` |
| `die` | `docker.container.died` |
| `oom` | `docker.container.oom_killed` |

Each item uses `source=docker` and
`external_id=<container-id>:<action>:<timestamp-ns>`. The payload keeps
catalog-friendly top-level fields (`Action`, `Name`, `ID`, `Type`) and
adds `Image`, optional `From`/`Scope`, promoted exit fields when Docker
sends them (`ExitCode`, `ExecDuration`, `Signal`), plus the full
`Attributes` map (labels, Compose keys, and other Actor attributes).
`OccurredAt` is taken from the Docker event timestamp.

```bash
# API (default when Docker is reachable)
LYNX_URL=http://127.0.0.1:6123 LYNX_TOKEN=... lynx-exporter-docker

# Stdin fallback
docker events --format "{{json .}}" | LYNX_DOCKER_STDIN=1 LYNX_URL=http://127.0.0.1:6123 LYNX_TOKEN=... lynx-exporter-docker
```
