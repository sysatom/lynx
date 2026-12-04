# Naming

Canonical domain terms (English in code; Chinese allowed in UI copy):

| Term | Meaning |
|------|---------|
| `RawEvent` | Immutable ingested fact (`raw_events`) |
| `Event` | 1:1 UI projection of a RawEvent (`events`) |
| `Pipeline` | Event-triggered step sequence |
| `Action` | Closed set: `notify`, `http_request`, `set`, `condition`, `stop` (no separate `webhook` action) |
| `Exporter` | External CLI that POSTs ingest |
| `Connector` | Built-in server-side poller turning a vendor API into RawEvents ([connectors](connectors.md)) |
| `Ingest` | Authenticated write path into RawEvent |
| `Catalog` | Event type → default title template and severity. Icons are resolved from `Event.Source` via code constants in `pkg/event`, not stored on `raw_events` or `events`. |
| `Notification` | Delivered notice; not an Event |
| `Severity` | Catalog/Event field used by stats (`info`, `warning`, `error`, `critical`) |

Forbidden synonyms: `DataEvent`, `InboxItem` (as event), `Message` (as event).

## Event types

Three segments: `<source>.<entity>.<event>` with a past-tense event
(`miniflux.entry.created`, `transmission.torrent.completed`,
`github.issue.opened`). Outcomes that need their own Catalog severity
or Pipeline trigger are distinct types, not payload fields.

## Packages

Banned package names: `types`, `utils`, `util`, `common`, `misc`, `helpers`, `shared`, `interfaces`, `utilities`.

## HTTP

- SSR: `/app/...`
- JSON API: `/api/v1/...` (ingest: `POST /api/v1/ingest/events`)
- Health: `/healthz`, `/readyz`
- Version: `/version` (public build identity: `version`, `buildstamp`)
- Static: `/static/...`
- MCP: `/mcp`

## Binaries

- Server: `lynx`
- Exporters: `lynx-exporter-<name>` from `cmd/exporter/<name>`

## Module

`github.com/sysatom/lynx`
