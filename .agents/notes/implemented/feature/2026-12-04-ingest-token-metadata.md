# Ingest token metadata and observability

## Why

The Tokens page could issue and revoke tokens, but with several edge
nodes it was hard to tell which token belonged to which machine, when
it was last used, or to limit a token to that node's source.

## Decision

- Persist `note` and `allowed_sources` on `api_tokens` (Ent/Postgres,
  survives restart). `name` and `last_used_at` already existed.
- Name and note are set at issue and can be edited later, along with
  the source allowlist. The plaintext secret is still shown only once
  and is never returned by list, edit, or last-used logs.
- `last_used_at` is updated only after a successful ingest, debounced
  to at most once a minute. Lookup (including MCP auth) no longer
  writes on every request.
- An empty allowlist permits every source. If any event in an ingest
  batch is not allowed, the request is rejected with 403 and nothing
  is written.
- Tokens UI: note and sources columns, FieldTips, Limit sources
  fields collapse when off, `···` menu for Edit and Revoke.

## How we know

`go test ./internal/store ./internal/server ./internal/views`
and `go tool task lint`.
