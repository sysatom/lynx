# Pipelines

A pipeline is an event-triggered sequence of steps. It runs when a
matching RawEvent is ingested. The closed action set is `notify`,
`http_request`, `set`, `condition`, and `stop`. There is no separate
webhook action, and pipelines are not a general workflow engine (no
draft/publish cycle, cron, or nested step graphs).

## Create and edit

On Pipelines, use **New pipeline** to create a uniquely named definition,
then open the editor to set the trigger and steps.

- An empty trigger type matches every event type. A specific type (for
  example `demo.ping`) matches only that type.
- A `notify` step renders title and body templates and delivers to a
  [notification channel](./notifications.md). Leave the channel blank to
  use the in-app inbox; otherwise use the channel name or id.
- An `http_request` step calls a URL. By default the action denies
  private and metadata IP addresses; list exceptions in
  `action.http_allow_cidrs` and `action.http_allow_hosts` in `lynx.yaml`.
- A `set` step renders a value template and stores it under
  `{{ .vars.<name> }}` for later steps in the same run. The name must
  match `[A-Za-z_][A-Za-z0-9_]*` and cannot be a reserved template key
  (`raw_event`, `payload`, `type`, `source`, `title`, `vars`). Variable
  values do not leak into sibling pipelines.
- A `condition` step evaluates a `when` template as a boolean. Use Go
  `text/template` comparisons so the output is `true` or `false`, for
  example `{{ eq .payload.status "down" }}`. Recognized values are
  `true`/`t`/`yes`/`y`/`1` and `false`/`f`/`no`/`n`/`0`/empty. Any other
  output (including `<no value>` for a missing field) fails the run; the
  event is not dropped silently. When the condition is true, the next
  step runs. When it is false, `on_false` chooses the path:
  - `stop` (default): later steps are skipped and the run is recorded as
    `stopped` (not a failure, not a dead letter), with an optional
    `reason` template on the run record.
  - `fail`: the run fails with that reason and can be published to the
    DLQ.
  - `skip_next`: the immediately following step is skipped, then the
    pipeline continues.
  - `goto`: execution jumps forward to a later uniquely named step.
    Backward jumps are rejected so a pipeline cannot loop.
- A `stop` step ends the run immediately as `stopped`. An optional
  `reason` template is stored on the run record. Later steps do not run.
  Combined with `condition` + `goto`, this is enough for a simple
  then/else branch without nested graphs.

Save from the editor. The list can pause, resume, or delete a pipeline.
**Runs** shows recent executions, including `stopped` runs and their
reasons.

Failed runs are also published to the Redis stream `lynx.pipeline_dlq`.
There is no consumer; the stream is an inspection queue. **Dead letters**
on the Pipelines page lists those messages (time, pipeline, RawEvent id,
and error). The same error text is still stored on the run history in
Postgres. A `stopped` run is not published to the DLQ.

**Retry** runs that named pipeline against the stored RawEvent, even if
the pipeline is currently disabled or its trigger would not match. A
successful retry (including a deliberate stop) removes the message from
the stream. A failed retry writes a new DLQ entry with the new error,
then deletes the old one, so the failure is not silently dropped.
**Delete** removes one message; **Clear all** empties the stream. Missing
pipelines or RawEvents leave the DLQ row in place.

The stream is trimmed automatically. Defaults are
`retention.pipeline_dlq_maxlen: 1000` and
`retention.pipeline_dlq_ttl: 168h` in `lynx.yaml`. Set either value to
`0` to disable that limit.

Disabling a pipeline stops further deliveries; already-stored Events are
unchanged.
