# Pipeline DLQ inspection in the panel

## Why

Failed pipeline runs are published to the Redis stream `lynx.pipeline_dlq`
(from the outbox worker and from MCP `trigger_pipeline`). There is no
consumer; the stream is a write-only inspection queue. The panel only
showed the error text on each pipeline's run history, which is stored
in Postgres and is a different record. Operators could not see what was
actually in the DLQ. The log line for a failure also omits the error
body on purpose.

## Decision

Add a read-only Dead letters page at `/app/pipeline-dlq` (a sibling of
`/app/pipelines`, so it does not reserve a pipeline name). It lists
stream messages newest first: time (from the Redis stream id), pipeline
(linked to that pipeline's run history), RawEvent id, and the error
from the DLQ payload. Pagination follows the run-history HTMX cursor
pattern, using the stream id as the cursor.

The Pipelines page header links to the page and shows a count badge
when the stream is non-empty. The Health page adds a Pipeline DLQ
counter that links to the same page. Listing uses `XREVRANGE` and does
not ACK or delete messages. There is no retry-from-DLQ action.

Malformed payloads still appear as a row, with the parse error in the
error column, so junk in the stream is visible.

## Gave up

A JSON list API, consuming or trimming the stream, and linking RawEvent
ids to an Event detail page (detail is keyed by Event id, not RawEvent
id). Also adding `dlq_depth` to the unauthenticated `/healthz` payload.

## How we know

`TestParseDLQStreamMessage_ReadsWatermillPayload` and the Redis-string
and invalid-payload cases cover decoding. View tests render the empty
state, a row with the pipeline runs link, and the load-more cursor.
