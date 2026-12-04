# Ingest and tokens

Ingest is the authenticated write path into RawEvent. The panel sign-in
session is separate. Exporters and agents use ingest API tokens.
Dashboards and status-page scripts should use a read-only token, not
the panel session.

## Issue and revoke tokens

After setup, open **Tokens** to list tokens, create a named token, and
revoke one. Choose a kind when you create the token: **Ingest** or
**Read-only**. Kind is fixed at issue time; a token has one scope, not
both. The plaintext secret is shown only at creation; copy it then. A
revoked token immediately stops working for ingest, read APIs, and MCP.
The secret is never shown again, and last-used logs and the audit log
only record the token id (and the scope on create).

Give each token a short name and, if helpful, a note (for example a
hostname) so you can tell machines apart. You can edit the name and
note later; the secret and kind do not change. For ingest tokens you
can also edit the source allowlist. **Last used** updates when an
ingest token successfully ingests events, or when a read-only token
successfully calls a read HTTP API, at most once a minute. MCP calls
that only use the token for tools do not update it.

An optional source allowlist on an *ingest* token restricts which
RawEvent `source` values that token may ingest. An empty list allows
every source. If any item in a batch is not allowed, the whole request
is rejected with HTTP 403 and nothing is written. Use this when a
retired edge node should lose access without revoking tokens for other
sources, or revoke the token outright. Source allowlists do not apply
to read-only tokens.

The bootstrap token from `/app/setup` is an ingest token.

## Read-only tokens

A read-only token is for Homelab dashboards (Homepage, a Raycast
plugin, or a status-page script) that need recent events or the
pipeline DLQ depth. Send it as a Bearer token:

```bash
# Latest 5 events (optional severity=info|warning|error|critical)
curl -H "Authorization: Bearer $TOKEN"   "http://127.0.0.1:6123/api/v1/events?limit=5"

curl -H "Authorization: Bearer $TOKEN"   "http://127.0.0.1:6123/api/v1/stats"

# Pipeline dead-letter depth
curl -H "Authorization: Bearer $TOKEN"   "http://127.0.0.1:6123/api/v1/pipeline-dlq"
```

Replace `http://127.0.0.1:6123` with your LAN URL. The Events list
window is still `panel.default_days`. `GET /api/v1/stats` also uses
that window unless you pass `range=24h`, `range=7d`, or `range=30d`.
`limit` defaults to 50 and is capped at 50.
Read HTTP APIs use the same per-token rate limit as ingest
(`ingest.rate_per_minute`).

Allowed HTTP methods for a read-only token:

- `GET /api/v1/events`
- `GET /api/v1/stats` (optional `range=24h|7d|30d`)
- `GET /api/v1/pipeline-dlq` (`{"depth": N}`)

Denied (HTTP 401 or 403): ingest POST, webhook ingest, pipeline
create/update/delete/pause, HTTP pipeline trigger if any, DLQ
retry/delete, token issue/revoke/patch, notify channel mutations,
settings, audit mutations, session/TOTP, mark-as-read, and every
`/app/*` HTML page. A read-only token is not a session cookie and does
not bypass TOTP.

Ingest tokens keep working for ingest and MCP, including
`trigger_pipeline`. They do **not** gain access to the read HTTP APIs
above. A read-only token cannot ingest. Hook alternate credentials
(`X-Lynx-Token` and `?token=`) stay on the ingest webhook path only;
read HTTP APIs use `Authorization: Bearer`.

`/healthz` and `/readyz` stay unauthenticated and do not include DLQ
depth. `/metrics` stays on `metrics.token` when that is set, and is
not accepted as a personal read-only or ingest token.

## Ingest API

```bash
curl -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"events":[{"source":"demo","external_id":"1","type":"demo.ping","title":"hi","payload":{}}]}' \
  http://127.0.0.1:6123/api/v1/ingest/events
```

Each item should have a stable `(source, external_id)` so retries do not
create duplicate facts. That pair is a durable uniqueness key: a later
ingest with the same source and external_id does not write a second
RawEvent. `type` should follow
[`<source>.<entity>.<event>`](../architecture/naming.md). Batch size and
body limits come from the `ingest:` section in `lynx.yaml`.
Validation errors return HTTP 400. If PostgreSQL is unavailable or times
out, ingest and inbound hooks return HTTP 503 with `Retry-After: 5` so
exporter CLIs can buffer and back off. A Redis blip does not fail the
ingest write: the outbox is drained after the transaction commits.

### Idempotency-Key

Senders that retry after a LAN blip can also send an `Idempotency-Key`
header (max 256 characters) on `POST /api/v1/ingest/events` and the
generic ingest hooks. GitHub webhooks accept the same header, and
otherwise use `X-GitHub-Delivery` as the key.

Lynx stores a hash of the key (not the raw value) together with the
write results, scoped to the ingest principal (token id, `hook-hmac`,
or `github`). A replay inside `ingest.idempotency_ttl` (default `15m`)
returns HTTP 200 with the original `results` and `"replayed": true` (the
GitHub path still returns 204). No second RawEvent is written. Source
allowlists are not re-checked on a recognized replay of a successful
ingest. Token `last_used_at` is still bumped. Rate limits still apply.
Invalid tokens or HMAC signatures write nothing and store no key.

Set `ingest.idempotency_ttl: "0"` to disable header-based replay.
After the window expires, a new write is allowed unless
`(source, external_id)` already forbids it. This is ingest-layer
dedup only; the Events timeline still does not merge distinct
occurrences.

### Payload redaction

Before a RawEvent is persisted, matching JSON object keys in the
payload are masked as `***`. Nested objects and arrays are walked
(bounded depth and visit counts). The event itself is never dropped.
Default exact names include `Authorization`, `Cookie`, `Set-Cookie`,
and common `api-key` / `token` / `secret` / `password` header names,
plus suffixes such as `_token` and `_password`. Extra names and
key-name regular expressions can be set under `ingest.redaction` in
`lynx.yaml`. Redaction is on by default. Pipelines, the Events UI,
MCP `get_event`, and the audit log only ever see the redacted
payload. Already-stored events are not rewritten. Pre-redaction
values are not logged.

## Inbound webhooks

Many self-hosted tools can POST a webhook instead of needing a Lynx
polling connector or a separate exporter. Incoming webhooks become
ordinary RawEvents (`source`, `type`, `external_id`, `payload`, optional
`title` / `occurred_at`) and then follow the same ingest → Events /
pipelines path. Severity is not a RawEvent field; mappers choose a
`type` whose catalog severity matches, or `{source}.event.{severity}`.

`POST /api/v1/oauth/github/webhook` is unchanged. Use these hook
endpoints for everything else:

```
POST /api/v1/ingest/hooks/{preset}
POST /api/v1/ingest/hooks          # same as preset generic
```

Shipped presets (aliases in parentheses):

- `generic` — a Lynx `{events:[...]}` batch, a single native ingest
  object, or a raw JSON object plus field overrides
- `alertmanager` (`prometheus`, `am`) — Prometheus Alertmanager
- `gitea` (`forgejo`) — Gitea or Forgejo
- `grafana` — Grafana unified alerting
- `uptimekuma` (`uptime-kuma`, `kuma`) — Uptime Kuma

Set `ingest.hooks.enabled: false` in `lynx.yaml` to disable these
endpoints (they return 404). Body and batch limits are the same as
`POST /api/v1/ingest/events`.

### Auth

Hooks do not use the panel session cookie. You must supply at least
one of:

1. An ingest token, via `Authorization: Bearer`, `X-Lynx-Token`, or
   (last resort) `?token=`. Lynx does not log the token or query
   string; prefer a header so a reverse proxy does not record it.
2. An HMAC of the raw body with `ingest.hooks.hmac_secret` (prefer
   `${VAR}` in `lynx.yaml`). Accepted headers: `X-Hub-Signature-256`
   (`sha256=<hex>`), `X-Gitea-Signature` / `X-Forgejo-Signature`
   (raw hex), `X-Lynx-Signature` (`sha256=<hex>` or raw hex).

If a signature header is present and `hmac_secret` is set, a bad
signature is rejected with HTTP 401 even when a valid bearer token is
also sent, and nothing is written. Invalid or missing auth is 401.
Ingest tokens are stored as hashes, so they cannot be the HMAC secret.

When a token is used, source allowlists and rate limits apply, and
**Last used** updates after a successful write (including all-duplicate
batches and recognized `Idempotency-Key` replays). HMAC-only requests have no allowlist: any mapped `source`
is accepted. Disable HMAC or also send a scoped token if you need
that restriction. HMAC-only requests are rate limited per client IP
at `ingest.rate_per_minute` (the same cap as a single ingest token).

### Batch rule

Alertmanager and Grafana payloads may contain `alerts[]`. Lynx maps
**each alert to one RawEvent**. An empty `alerts` array is HTTP 200
with no writes. Other presets produce one event per request unless
the generic body itself is a Lynx `{events:[...]}` batch.

### Generic field mapping

Query parameters or `X-Lynx-*` headers can set `source`, `type`,
`title`, `severity`, `external_id`, and dotted JSON paths
(`source_path`, `type_path`, `title_path`, `severity_path`,
`external_id_path`, `occurred_at_path`). If `type` is empty and
`severity` is set, the type becomes `{source}.event.{severity}`.
Defaults are source `webhook` and type `webhook.event`. A missing
`external_id` is filled with a short fingerprint of the payload.

Example (TrueNAS / Synology, or any JSON POST):

```bash
curl -X POST   -H "Authorization: Bearer $TOKEN"   -H "Content-Type: application/json"   -d '{"host":"nas-01","level":"crit","text":"SMART failed","id":"s-9"}'   "http://127.0.0.1:6123/api/v1/ingest/hooks/generic?source=truenas&severity_path=level&title_path=text&external_id_path=id"
```

### Pointing common tools at Lynx

Replace `http://lynx:6123` with your LAN URL. Create an ingest token
on the Tokens page (optionally allowlist the `source` below). Set
`ingest.hooks.hmac_secret` when the sender can sign the body.

- **Forgejo / Gitea** — webhook URL
  `/api/v1/ingest/hooks/gitea` (or `/forgejo`). Use the same HMAC
  secret as `hmac_secret`; Gitea/Forgejo send `X-Gitea-Signature` /
  `X-Forgejo-Signature`. Issue and pull-request events reuse the
  Gitea poller types (`gitea.issue.*`, `gitea.pull_request.*`). Push
  and release become `gitea.repo.pushed` and `gitea.release.published`.
  Other event names ingest as `gitea.webhook.<event>` rather than
  being dropped. Source is `gitea`.
- **Prometheus Alertmanager** — receiver URL
  `/api/v1/ingest/hooks/alertmanager`. Send a bearer token if Alertmanager
  cannot HMAC. Each firing alert is `alertmanager.alert.{severity}`
  (info, warning, error, critical); resolved alerts are
  `alertmanager.alert.resolved`. Source is `alertmanager`.
- **Grafana** — contact point URL `/api/v1/ingest/hooks/grafana`.
  Types are `grafana.alert.firing` and `grafana.alert.resolved`.
  Source is `grafana`.
- **Uptime Kuma** — notification webhook
  `/api/v1/ingest/hooks/uptimekuma`. Heartbeat status 0/1/3 maps to
  `uptimekuma.monitor.went_down`, `.recovered`, and
  `.entered_maintenance`. Source is `uptimekuma`.
- **TrueNAS / Synology / other JSON webhooks** — use `generic` with
  path overrides as in the example above.

The Tokens page mentions this path. HMAC secrets and token plaintext
are never shown again after you set them.

## Exporters

Exporters are separate CLIs under `cmd/exporter/<name>`. They POST to
ingest and do not write the database. Configure them with `LYNX_URL` and
`LYNX_TOKEN` (optional `LYNX_LOG_LEVEL`). They also POST process
heartbeats to `/api/v1/ingest/heartbeat` so the Apps page can show
Connected vs Offline. Writing and running exporters, including the Docker events exporter,
the systemd unit exporter, and the UPS/SMART pair
(`lynx-exporter-nut` and `lynx-exporter-smart`), is documented in
[the developer guide](../developer-guide/exporters.md).
A local multi-platform snapshot (`go tool task dist:exporters`)
writes version-stamped binaries and checksums to `dist/`; see
[Release packaging](../developer-guide/exporters.md#release-packaging)
for the artifact layout and how a future tagged release would work.

## MCP

If `mcp.enabled` is true in `lynx.yaml`, Streamable HTTP MCP is served
at `POST /mcp`. Auth is a panel session, an ingest token, or a
read-only token. MCP tool calls do not update token last-used time;
that still happens only after a successful ingest or a successful read
HTTP API call.

The server exposes these tools:

- `list_events` — recent projected Events (last `panel.default_days`,
  limit 20).
- `list_pipelines` — stored pipeline definitions.
- `get_event` — one Event plus its complete RawEvent, including the
  full payload (not a truncated preview). Pass the Event `id` (or
  `event_id`), or `raw_event_id` from a run or DLQ entry. This does
  not mark the Event as read.
- `list_pipeline_runs` — recorded runs, newest first. Optional
  `name` (also `pipeline` or `id`), `status` (`ok`, `failed`,
  `stopped`, `suppressed`), `limit` (default 20, max 50), and a
  cursor (`cursor_id` plus `cursor_created_at` from the previous
  page). The store does not filter runs by a time window; use the
  cursor to page backward. Each row includes `id`, `pipeline`,
  `raw_event_id`, `event_id` when a projection exists, `status`,
  `error` when present, `created_at`, and `finished_at`. `has_more`
  and `next_cursor_*` indicate the next page.
- `list_dlq_entries` — pipeline dead letters, newest first. Optional
  `name` and `limit` (same defaults), and `cursor` (or `before_id`,
  the Redis stream id from the previous page). Rows include `id`,
  `pipeline`, `raw_event_id`, `error`, and `time`. This lists only;
  it does not retry or delete entries.
- `summarize_events` — counts Events in a time window by `type`,
  `source`, and `severity`, plus a short latest-error sample (title,
  ids, type, source, severity, time — not payloads). The default
  window is the last 24 hours. Optional `since` / `until` (RFC3339);
  the window must be at most 7 days. Group lists are capped (40
  rows) and the sample is capped (8 rows); `truncated` is true when
  a group list was cut.
- `dry_run_pipeline` — read-only try-run of a *stored* pipeline
  against a historical RawEvent. Pass `name` (also `pipeline` or
  `id`) and `raw_event_id`, optional `mode` (`through` or `only`)
  and `step_index`. This uses the same `TrySteps` path as the panel
  editor with live delivery off: templates and HTTP policy are
  evaluated, notify and `http_request` are not sent, action retry is
  not applied, and no `pipeline_runs` or DLQ row is written. Disabled
  pipelines can still be dry-run. The result includes
  `trigger_matched` and `delivered: false`.
- `trigger_pipeline` — the only MCP tool that writes. Re-run one
  named enabled pipeline for a stored RawEvent id; pass
  `raw_event_id` and the pipeline `name`. An unknown or disabled
  pipeline, or a trigger type that does not match the RawEvent, is a
  tool error. Natural ingest still runs every matching enabled
  pipeline. This does not create or edit pipeline definitions.
  Ingest tokens and panel sessions may call it. Read-only tokens
  cannot: the tool is omitted from `tools/list` and a call is
  denied.

MCP allow list for a read-only token: `list_events`, `get_event`,
`list_pipelines`, `list_pipeline_runs`, `list_dlq_entries`,
`summarize_events`, and `dry_run_pipeline` (try-run with live
delivery off; no `pipeline_runs`, DLQ, notify, or HTTP side effects,
and no config writes). Denied: `trigger_pipeline` and every mutation
(pipeline create/update/delete/pause, DLQ retry or delete, tokens,
settings, event mutation).

Pipeline create/update/delete, pause, DLQ retry or delete, event
mutation, tokens, and settings are not available over MCP.
