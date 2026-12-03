# Pipeline editor try-run, save jump, event links, and run retry

## Why

A pipeline could only be exercised by saving it and ingesting a real
RawEvent, which also delivered notify and HTTP steps. Save validation
returned a 400 at the top of the editor with no pointer to the step.
RawEvent ids on Runs and the DLQ were plain text. Runs could not be
filtered by status, and Retry existed only on the DLQ.

## Decision

- The editor can try the current unsaved definition against a recent
  RawEvent or a pasted payload, through a step or only that step.
  Results are a request-time trace (rendered templates, condition
  boolean, the HTTP request that would be sent). They are not stored
  on `pipeline_runs` and do not go to the DLQ. Notify and HTTP are
  not delivered unless Live delivery is explicitly enabled; the
  `http_request` private-network policy still applies to the rendered
  URL. This does not add actions, drafts, cron, or a visual graph.
- `ValidateSteps` now returns a `StepError` with a 0-based index. The
  save (and try) API includes `step_index` and `step_name` in the 400
  body. The editor highlights that step and scrolls to it.
- Runs and DLQ RawEvent ids link to `/app/events/:id` when
  `GetEventByRawID` still finds the Event; otherwise the id stays
  plain text.
- Runs accept `?status=ok|failed|stopped`. Summary counters stay
  unfiltered. Failed rows offer **Retry with current definition**,
  which is `GetPipelineByName` + `RunDefinition` on the stored
  RawEvent (same as DLQ retry, including disabled or trigger-mismatched
  pipelines). No definition snapshot is stored. Runs retry does not
  add or remove DLQ messages.

## How we know

`go test ./pkg/pipeline ./internal/views ./internal/server` and
`go tool task lint`.
