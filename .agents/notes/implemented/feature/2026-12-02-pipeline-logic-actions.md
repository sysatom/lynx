# Pipeline logic actions

Date: 2026-12-02

Lynx pipelines were a closed set of two delivery actions (`notify`,
`http_request`). This change adds a small set of logic actions so a
pipeline can set variables, evaluate a condition, and stop, without
becoming a general workflow engine.

## Actions added

- `set` — render a value template and store it at `{{ .vars.<name> }}`
  for later steps in the same run. Invalid or reserved names fail the
  run. Each pipeline run gets its own template data so values do not
  leak to siblings.
- `condition` — render a `when` template to a recognized boolean. True
  continues to the next step. False follows `on_false`: `stop` (default,
  run status `stopped`, no DLQ), `fail` (run fails and can be dead-
  lettered), `skip_next`, or `goto` a later uniquely named step.
  Unrecognized output such as a raw payload string or `<no value>` fails
  the run instead of treating the event as quietly filtered.
- `stop` — end the run immediately as `stopped`, record an optional
  reason, and skip later steps. This is not a failure.

`stopped` is a new run status, shown in run history and list summaries,
and is not counted as a failure.

## Validation

`pipeline.ValidateSteps` is the shared closed-set check used by the
engine-facing tests and the save/create API. Unknown actions (including
`webhook`) are still rejected at save time.

## Editor

The visual editor lists the new actions with the same card + Advanced
JSON pattern as `notify` / `http_request`. Variable picker gains
`{{ .vars.name }}`.

## Deliberately not added

- Nested then/else step graphs, loops, or backward goto
- A second expression language (conditions use existing Go templates)
- Extra delivery or HTTP variants
- flowbot draft/publish, cron, or dashboards
- Schema/migration work (run status is already a string)

## Verification

- `go test ./pkg/pipeline ./internal/views ./internal/server ./internal/store`
- `go tool task lint`
