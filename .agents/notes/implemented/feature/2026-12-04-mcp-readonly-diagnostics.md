# MCP read-only diagnostic tools

## Why

MCP already exposed `list_events`, `list_pipelines`, and
`trigger_pipeline`. An assistant could re-run a named pipeline but
could not fetch one Event with its complete RawEvent payload, list
pipeline runs (including `suppressed`), or inspect the pipeline DLQ.
Those answers lived only in the panel.

## Decision

Add three read-only tools, authenticated the same way as the existing
MCP surface (ingest token or panel session). Tool calls still do not
update token `last_used_at`.

- `get_event` takes Event `id` (alias `event_id`) or `raw_event_id`.
  It returns the Event projection and the full RawEvent, including
  the complete `payload` JSON (not a preview). It does not mark the
  Event as read. If only `raw_event_id` is known and no Event has
  been projected yet, `event` is null and `raw_event` is still
  returned.
- `list_pipeline_runs` uses the existing store list (pipeline name,
  status `ok` / `failed` / `stopped` / `suppressed`, cursor of
  `cursor_id` plus `cursor_created_at`). There is no since/until
  filter in the store, so none was added. Default limit 20, max 50,
  matching `list_events`' default and the panel page size cap.
  Rows include identifiers, status, error summary, and timestamps,
  plus `event_id` when a projection exists.
- `list_dlq_entries` uses the existing `ListDLQMatching` pipeline
  filter and Redis stream cursor (`cursor` / `before_id`). Same
  limits. Rows include the stream id, pipeline, raw_event_id, error,
  and time. No retry or delete tool.

`trigger_pipeline` remains the only write-ish tool and still only
runs a named existing pipeline. No MCP tools were added to create,
update, pause, or delete pipelines, retry or discard DLQ entries,
mutate events, issue tokens, or change settings.

## Gave up

A since/until filter on runs (the store has only a name/status/cursor
page). Fetching a DLQ entry's raw payload inside `list_dlq_entries`
(call `get_event` with `raw_event_id` instead). A separate bind or
auth path for diagnostics.

## How we know

Unit tests cover argument parsing, aliases, status validation, cursor
pairing, and limit clamping. The MCP acceptance spec lists the new
tools, asserts `get_event` returns the complete payload object,
`list_pipeline_runs` returns a run for an ingested event, and
`list_dlq_entries` returns the read-only list shape.
