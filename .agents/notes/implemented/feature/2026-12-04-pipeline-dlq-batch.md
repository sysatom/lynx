# Pipeline DLQ batch operations

## Why

Only single-item DLQ retry and delete existed. An overnight webhook
outage can pile up dozens of messages that are painful to drain one
by one. The list also showed raw error dumps and a depth KPI without
a clear "how many are waiting / how many am I looking at" hint.

## Decision

- Reuse the existing Redis stream, single-item retry/delete, and
  `ClearDLQ`. Add `ListDLQMatching` plus batch endpoints
  `POST /api/v1/pipeline-dlq/retry` and `POST /api/v1/pipeline-dlq/delete`
  (`ids` for the current page, or `all` for the current pipeline
  filter / the whole stream). Cap is 1000 per request.
- Retry still uses `RunDefinition` on the **current** saved
  definition only, same as Runs retry and single-item DLQ retry.
- The Dead letters page shows a waiting count hint, an optional
  pipeline filter, a one-line error summary (full text in the
  tooltip when truncated), and confirmed Retry page / Retry all /
  Discard page / Discard all actions. Events and Notifications
  pages are unchanged.

## How we know

`go test ./internal/server ./internal/views` and `go tool task lint`.
