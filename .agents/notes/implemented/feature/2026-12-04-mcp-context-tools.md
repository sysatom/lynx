# MCP summarize_events and dry_run_pipeline

## Why

`get_event`, `list_pipeline_runs`, and `list_dlq_entries` still made
"what broke last night" expensive in context, and an agent could not
validate expressions against a historical RawEvent without suggesting
config changes blindly.

## Decision

- `summarize_events`: default last 24 hours; optional RFC3339
  `since`/`until`; max window 7 days. Returns total counts grouped by
  type, source, and severity (cap 40 groups, `truncated` when cut)
  and a sample of up to 8 latest critical/error/warning Events
  without payloads.
- `dry_run_pipeline`: stored definition + `raw_event_id`, optional
  `mode`/`step_index`. Reuses `TrySteps` with `Deliver: false` (same
  semantics as the panel try-run with live delivery off). No notify
  or HTTP side effects, no `pipeline_runs` or DLQ row, no action
  retry. Returns the try-run trace plus `trigger_matched` and
  `delivered: false`. Disabled pipelines may be dry-run.

Auth is unchanged (ingest token or panel session). Tool calls do not
bump `last_used_at`. Still no MCP tools that create, update, pause,
or delete pipelines, retry or delete DLQ entries, or mutate settings.
`trigger_pipeline` remains the only write-ish tool.

## Gave up

No dry-run against an unsaved editor draft over MCP (use the stored
definition). No time-window filter on `list_pipeline_runs`.
