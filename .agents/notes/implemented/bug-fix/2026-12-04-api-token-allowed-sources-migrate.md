# Backfill api_tokens.allowed_sources before Ent migrate

## Why

`go tool task run` failed on an existing Postgres database:

`column "allowed_sources" of relation "api_tokens" contains null values
(SQLSTATE 23502)`.

Ent schema create adds `note` / `allowed_sources` as NOT NULL. JSON
columns have no usable SQL default in the generated migrate schema, so
rows that already exist keep NULL and the SET NOT NULL step fails.

## Decision

Run a small pre-`Schema.Create` helper (same pattern as
`migrate_icons.go`):

- If `allowed_sources` is missing, add it as `jsonb NOT NULL DEFAULT
  '[]'` then drop the default so the live schema matches Ent.
- If it already exists, `UPDATE` nulls to `[]`.
- Backfill null `note` to `''` when that column is present.

Empty allowlist remains “permit every source”, so backfill does not
change runtime behavior for old tokens.

## How we know

`go tool task lint`, `go test ./internal/store`, and `go tool task run`
against the previously failing database.
