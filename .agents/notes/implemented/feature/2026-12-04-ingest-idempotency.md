# Ingest idempotency

## Why

Exporters and webhooks may resend the same event once after a LAN
blip, writing a second RawEvent when they did not supply a stable
`external_id`.

## Decision

Accept optional `Idempotency-Key` (max 256) on
`POST /api/v1/ingest/events` and generic hooks. GitHub webhooks also
accept that header, or `X-GitHub-Delivery`.

Keys are stored in Postgres as sha256 (principal + hash), not the raw
value, with a TTL (`ingest.idempotency_ttl`, default 15m; `"0"`
disables header replay). A replay in the window returns HTTP 200 with
the stored `results` and `"replayed": true` (GitHub stays 204). No
second RawEvent is written. Allowlists are skipped on a recognized
replay of a successful ingest; `last_used_at` is still bumped; rate
limits still apply. Invalid auth writes nothing and stores no key.

`(source, external_id)` remains the durable uniqueness key. After the
TTL, a new write is allowed unless that pair already exists. The
Events UI timeline still does not merge distinct occurrences.

## Gave up

No historical merge window measured in days. Concurrent same-key
writes rely on unique (principal, key_hash) plus the durable
source+external_id constraint.
