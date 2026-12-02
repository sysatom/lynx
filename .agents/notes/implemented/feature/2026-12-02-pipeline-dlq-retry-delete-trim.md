# Pipeline DLQ trim, retry, and delete

## Why

The Dead letters page could list `lynx.pipeline_dlq`, but the Redis
stream had no MAXLEN or age cap, so it grew without bound. Operators
also could not delete a message or retry the failed pipeline from the
panel. Stream entries are immutable, so a failed retry cannot be
patched in place.

## Decision

`retention.pipeline_dlq_maxlen` (default 1000) and
`retention.pipeline_dlq_ttl` (default `168h`) trim the stream. `0`
disables that limit. Publish uses approximate `XADD MAXLEN`; list,
depth, and publish also run approximate `XTRIM` for maxlen and `MINID`
(stream ids are millisecond timestamps). Existing unbounded streams are
capped on the next write or page load after upgrade.

Delete one message with `DELETE /api/v1/pipeline-dlq/:id`. Clear the
stream with `POST /api/v1/pipeline-dlq/clear`. Both require a session
and CSRF, like other management APIs.

Retry (`POST /api/v1/pipeline-dlq/:id/retry`) loads the stored RawEvent
and runs that named pipeline via `Runner.RunDefinition`, including when
the pipeline is disabled or the trigger would not match, because the
operator asked for this run. The retry is recorded in run history
(same run id as a normal execution: `rawEventID:pipelineName`).

On success the original stream entry is removed. On failure a new DLQ
entry is published with the new error *before* the old one is deleted,
so a publish error leaves the original message in place. The handler
returns `ok: false` with the error so the page can show it and reload.

Missing messages, pipelines, or RawEvents return 404 and leave the DLQ
row alone.

## Gave up

Per-entry Redis TTL (streams do not have it), in-place stream edits,
checkboxes for a partial selection (Clear all covers a full purge),
and running one pipeline definition even if it is disabled, unlike MCP `trigger_pipeline`
does.

## How we know

Config tests assert the defaults and TTL parsing, including `0` to
disable. `TestRunner_RunDefinition_RunsDisabledWithoutTriggerMatch`
covers targeted retry. View tests cover Retry, Delete, and Clear all
controls. DLQ payload decode tests still use the Watermill field layout.
