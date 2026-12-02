# MCP trigger_pipeline runs one named pipeline (2026-12-03)

`trigger_pipeline` loaded a stored RawEvent and called
`Runner.HandleRawEvent`, which runs every enabled pipeline whose
trigger type matches. The caller could not limit the run to one
pipeline.

## Decision

The tool now requires a pipeline name (`name`, also accepted as
`pipeline` or `id` — pipelines have no separate public id; the
HTTP API already identifies them by name) plus `raw_event_id`.

It looks up that pipeline and runs only that definition:

- missing name → tool error `pipeline name required`
- unknown name → tool error `pipeline not found`
- exists but disabled → tool error `pipeline not enabled`
- trigger type is set and does not match the RawEvent → tool error
  `pipeline trigger does not match raw event`
- otherwise `Runner.TriggerDefinition` runs that one pipeline

It does not fall back to other matching pipelines. Failures still go
to the pipeline DLQ. Natural ingest and the outbox worker still use
`HandleRawEvent`, so an event still triggers every matching enabled
pipeline.

`RunDefinition` (DLQ retry) is unchanged: it can still run a disabled
or trigger-mismatched definition on purpose.

## How we know

`TestRunner_HandleRawEvent_RunsAllMatchingEnabled` covers the natural
path with two matching pipelines. `TestRunner_TriggerDefinition_*`
covers running only the named one, and rejecting disabled or
mismatched triggers. MCP argument parsing tests cover required `name`,
aliases, and the tool error when `name` is omitted. The integration
spec calls were updated to pass `name`. `go test ./internal/server
./pkg/pipeline` and `go tool task lint` pass.
