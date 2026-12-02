# Exporters

Exporters are standalone CLIs under `cmd/exporter/<name>` that map external data into Lynx via `POST /api/v1/ingest/events`.

## Contract

1. Use `pkg/exporter.Client` with base URL + ingest API token (env `LYNX_URL`, `LYNX_TOKEN`). Log level comes from env `LYNX_LOG_LEVEL` (default `info`); exporters have no config file.
2. Map each external record to `event.IngestItem` with stable `(source, external_id)`.
3. Prefer catalog-friendly `type` values; set `title` when known.
4. Do not write the database directly.

## Add a new exporter

```text
cmd/exporter/<name>/main.go
```

Build binary name: `lynx-exporter-<name>`.

See `cmd/exporter/docker` for the reference implementation.

Prefers the Docker Engine events API (`DOCKER_HOST` or the platform default socket/npipe). For pipes/tests:

```bash
# API (default when Docker is reachable)
LYNX_URL=http://127.0.0.1:6123 LYNX_TOKEN=... lynx-exporter-docker

# Stdin fallback
docker events --format "{{json .}}" | LYNX_DOCKER_STDIN=1 LYNX_URL=http://127.0.0.1:6123 LYNX_TOKEN=... lynx-exporter-docker
```
