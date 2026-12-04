# Lightweight generic ingest webhook

## Why

GitHub already has a dedicated webhook. Other homelab tools (Forgejo /
Gitea, Alertmanager, Grafana, Uptime Kuma, TrueNAS / Synology) can
POST webhooks, but Lynx only offered a polling connector or a
separate exporter.

## Decision

Keep the RawEvent model unchanged. Add
`POST /api/v1/ingest/hooks/{preset}` (and `/hooks` as generic) with a
small preset set: `generic`, `alertmanager`, `gitea` (alias forgejo),
`grafana`, `uptimekuma`. Mapping lives in `pkg/webhook`. Mapped items
go through `WriteRawEventBatch` like `/ingest/events`.

Auth is an ingest token (Bearer, `X-Lynx-Token`, last-resort
`?token=`) and/or HMAC of the body with `ingest.hooks.hmac_secret`.
Accepted signature headers: `X-Hub-Signature-256`,
`X-Gitea-Signature`, `X-Forgejo-Signature`, `X-Lynx-Signature`. A
presented bad signature is a hard 401 even with a valid token, and
nothing is written. Tokens are hashed, so they cannot be the HMAC
secret. Token requests apply allowlists, rate limits, and
`last_used_at` after a successful write. HMAC-only has no allowlist
(documented). Secrets are never logged or shown in the UI.

Batch rule: each Alertmanager or Grafana `alerts[]` element becomes
one RawEvent; an empty array is 200 with no writes. Generic may send
a Lynx `{events:[...]}` batch. Missing `external_id` is fingerprinted.
Severity is expressed by type (`alertmanager.alert.critical`,
`{source}.event.{severity}`). Webhook catalog types are always
registered so pollers can stay disabled. The existing GitHub webhook
path is untouched.

The Tokens page gets a short note; no new nav surface.

## Gave up

A per-vendor connector catalog, using the hashed ingest token as an
HMAC key, and replacing the GitHub OAuth webhook.

## How we know

`pkg/webhook` tests cover HMAC, JSON paths, Alertmanager 1:1 alerts,
Grafana types, Gitea issue mapping, Uptime Kuma down, generic path
overrides, and native event batches. Server tests cover missing auth,
bad HMAC, empty Alertmanager alerts (200), unknown preset 404, and
disabled hooks 404.
