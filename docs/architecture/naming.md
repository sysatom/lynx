# Naming

Canonical domain terms (English in code; Chinese allowed in UI copy):

| Term | Meaning |
|------|---------|
| `RawEvent` | Immutable ingested fact (`raw_events`) |
| `Event` | 1:1 UI projection of a RawEvent (`events`) |
| `Pipeline` | Event-triggered step sequence |
| `Action` | Closed set: `notify`, `http_request` (no separate `webhook` action) |
| `Exporter` | External CLI that POSTs ingest |
| `Ingest` | Authenticated write path into RawEvent |
| `Catalog` | Event type → default icon, title template, severity |
| `Notification` | Delivered notice; not an Event |
| `Severity` | Catalog/Event field used by stats (`info`, `warning`, `error`, `critical`) |

Forbidden synonyms: `DataEvent`, `InboxItem` (as event), `Message` (as event).

## Packages

Banned package names: `types`, `utils`, `util`, `common`, `misc`, `helpers`, `shared`, `interfaces`, `utilities`.

## HTTP

- SSR: `/app/...`
- JSON API: `/api/v1/...` (ingest: `POST /api/v1/ingest/events`)
- Health: `/healthz`, `/readyz`
- Static: `/static/...`
- MCP: `/mcp`

## Binaries

- Server: `lynx`
- Exporters: `lynx-exporter-<name>` from `cmd/exporter/<name>`

## Module

`github.com/sysatom/lynx`
