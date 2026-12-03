# Lynx

<img src="public/img/favicon.svg" width="32" height="32" alt="Lynx logomark">

Event hub for homelab and LAN networks. Durable `RawEvent` facts project 1:1 into `Event` rows for the UI. Pipelines run lean actions (`notify`, `http_request`, `set`, `condition`, `stop`). Exporters are separate CLIs that POST to ingest.

## Stack

Go · Fiber · PostgreSQL · Redis · templ + HTMX SSR (local CSS, no CDN)

Module: `github.com/sysatom/lynx`

## Quick start

Docker Compose can run PostgreSQL, Redis, and the Lynx server (image from
`deployments/Dockerfile`). Set a 32+ byte `LYNX_MASTER_KEY` first:

```bash
export LYNX_MASTER_KEY=dev-master-key-change-me-32bytes!!
docker compose -f deployments/docker-compose.yaml up -d --build
```

Or start only the dependencies and run the binary on the host:

```bash
docker compose -f deployments/docker-compose.yaml up -d postgres redis
cp docs/reference/config.yaml lynx.yaml
export LYNX_MASTER_KEY=dev-master-key-change-me-32bytes!!
go run ./cmd/lynx --config lynx.yaml
```

Open `http://127.0.0.1:6123/app/setup`, then `/app/login`. Operator
guides: [docs/user-guide](docs/user-guide/README.md).

Ingest:

```bash
curl -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d "{\"events\":[{\"source\":\"demo\",\"external_id\":\"1\",\"type\":\"demo.ping\",\"title\":\"hi\",\"payload\":{}}]}" \
  http://127.0.0.1:6123/api/v1/ingest/events
```

## Commands

See root `AGENTS.md` for lint/test expectations (`go tool task lint`, `go tool task test`).

## Security

LAN by default (`0.0.0.0`). Do not port-forward without a TLS reverse proxy. Forced TOTP. `http_request` denies private IPs unless allowlisted.
