# Security audit log

## Why

Login, TOTP, token, pipeline, and notification-channel mutations need
a durable record before the panel is ever exposed more widely (for
example through a reverse proxy). Bind and auth defaults are
unchanged; no overlay-network plugin was added.

## Decision

Postgres `audit_events` via Ent `Schema.Create`. Fields: time, actor
id, action, target type/id/name, result, IP, user-agent (truncated to
200), and a short JSON context. Secrets are never stored. Insert
failure is logged and does not block the action.

A dedicated Audit page (`/app/audit`) is in the primary nav after
Apps and in the footer. Filters for action and result, newest first,
HTMX load-more. Retention is `retention.audit_days` (default 90) in
the hourly loop. Failed logins use the same `invalid credentials`
wording as the login API.

## Gave up

No audit of read-only page views, ingest, or MCP tool calls. No
export or webhook of the audit stream in this change.
