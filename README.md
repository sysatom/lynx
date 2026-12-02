# Lynx

Event hub for homelab and LAN networks. Durable `RawEvent` facts project 1:1 into `Event` rows for the UI. Pipelines run lean actions (`notify`, `http_request`). Exporters are separate CLIs that POST to ingest.

## Stack

Go · Fiber · PostgreSQL · Redis · templ + HTMX SSR (local CSS, no CDN)

Module: `github.com/sysatom/lynx`

## Quick start

```bash
docker compose -f deployments/docker-compose.yaml up -d
cp docs/reference/config.yaml lynx.yaml
# set a long secret:
set LYNX_MASTER_KEY=dev-master-key-change-me-32bytes!!
go run ./cmd/lynx -config lynx.yaml
```

Open `http://127.0.0.1:6123/app/setup`, then `/app/login`.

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
