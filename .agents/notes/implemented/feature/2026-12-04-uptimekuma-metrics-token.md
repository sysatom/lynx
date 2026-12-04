# Uptime Kuma connector: /metrics + API key

## Why

Most homelab Uptime Kuma installs do not publish a status page. The
previous poller required a published slug and ignored any token, so
operators who already created a metrics API key (`uk*_…`) could not
use the connector.

## Decision

Replace status-page polling with `GET /metrics`. Auth is the
documented metrics API-key scheme: HTTP Basic with empty username and
the key as password. Config field is `token`; `slug` is removed.

Parse only `monitor_status` gauges (hand-rolled; no Prometheus
client dependency). Prefer the `monitor_id` label when present; else
a stable composite of name/type/url/hostname/port. Event types and
transition rules are unchanged. OccurredAt and ExternalID use poll
time because metrics have no heartbeat timestamp.

Webhook ingest at `/api/v1/ingest/hooks/uptimekuma` stays as the
push path.

## Gave up

- Keeping the published status-page path (pre-1.0: one mechanism).
- Socket.IO + login/API-and-MCP (heavier client, UK 3 alpha surface).
- Vendor heartbeat timestamps and numeric IDs from the public feed.

## How we know

Unit tests cover down/recovery, maintenance edges, backfill, Basic
Auth, and composite keys without `monitor_id`. BDD fake serves
`/metrics` with the shared token. Config templates and Apps setup
show `token` instead of `slug`.
