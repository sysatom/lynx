# Pipelines

A pipeline is an event-triggered sequence of steps. It runs when a
matching RawEvent is ingested. The closed action set is `notify`,
`http_request`, `set`, `condition`, and `stop`. There is no separate
webhook action, and pipelines are not a general workflow engine (no
draft/publish cycle, cron, or nested step graphs).

## Create and edit

On Pipelines, use **New pipeline** to create a uniquely named definition,
then open the editor to set the trigger and steps.

- Trigger type and trigger severity are optional and combine with AND.
  An empty trigger type matches every event type. A specific type (for
  example `demo.ping`) matches only that type. An empty trigger
  severity matches every severity, which is also how existing
  pipelines without a severity field behave. A specific severity
  (`info`, `warning`, `error`, or `critical`) matches the Event
  severity from the type catalog for that RawEvent type. Unknown
  severity values are rejected on save.
- Trigger cooldown is optional. When it is enabled, a pipeline runs at
  most once in the configured window (1 second to 7 days) for the same
  RawEvent type and source. A later matching event in that window does
  not run the steps; the match is recorded on **Runs** as `suppressed`
  with the last-trigger time and window, not as `stopped` or `failed`,
  and it is not published to the DLQ. The claim is stored in Postgres
  (`pipeline_cooldowns`), so a restart does not reset the window.
  Cooldown applies to normal ingest and to a named MCP
  `trigger_pipeline` call. It does not apply to a try-run, a Runs
  retry, a DLQ retry, or channel Test (the ~2s channel throttle and
  delivery quiet hours / storm / digest are unchanged). MCP can also
  list runs and dead letters (`list_pipeline_runs`, `list_dlq_entries`)
  without changing a pipeline; see [Ingest and tokens](./ingest.md).
- A `notify` step renders title and body templates and delivers to a
  [notification channel](./notifications.md). Leave the channel blank to
  use the in-app inbox; otherwise use the channel name or id.
- An `http_request` step calls a URL. By default the action denies
  private and metadata IP addresses; list exceptions in
  `action.http_allow_cidrs` and `action.http_allow_hosts` in `lynx.yaml`.
- Action retry is on by default (`pipelines.retry` in `lynx.yaml`:
  3 attempts, 1s apart). Transient failures of `http_request` and of
  *external* notify (timeouts, connection refused or reset, HTTP 5xx,
  and 429) are retried in-process before the run is published to the
  DLQ. Permanent client errors are not retried (4xx other than 429,
  including 401, 403, and 404). Config, template, and HTTP policy
  errors, and "channel not found" or disabled channels, are not
  retried. In-app notify (empty channel) is not retried. Editor
  try-run and channel Test stay single-shot. The same retry applies
  to normal ingest, MCP `trigger_pipeline`, Runs retry, and DLQ
  retry (`RunDefinition`). Cooldown is claimed once before the run
  starts and is not reset by these retries. Retry is in-memory: a
  process restart can drop an in-flight backoff; the original outbox
  message is not ACKed until the run (including retries) finishes, so
  it may be redelivered and then recorded as `suppressed` if cooldown
  already claimed. If a peer processed a request but failed to
  respond, a retry may deliver twice. A pipeline can override enable
  and attempts in the editor (the interval stays global). MCP
  `dry_run_pipeline` does not retry and does not deliver.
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

Save from the editor. If a step is missing a required field or fails
validation, the editor highlights that step and scrolls to it, in
addition to the error at the top of the page. The list can edit a pipeline or open its runs. Pause, resume, and
delete are in the row's more menu (···). Last run shows a relative
time, with the full local timestamp on hover. A pipeline that has not
run yet shows Never.

### Try a run in the editor

The editor can try the **current unsaved** definition against a sample
event, without waiting for a real ingest.

- Choose a recent RawEvent from the panel time window, or paste a JSON
  payload (with optional type, source, and title).
- Run from the start **through** a chosen step, or run **only** that
  step (earlier steps still run first so `set` variables are available,
  but they are not delivered).
- The result shows rendered templates, condition true/false, the HTTP
  request that would be sent, and any error. Nothing is written to run
  history or the DLQ.
- By default, `notify` is not delivered and `http_request` is not sent.
  The private-network policy is still applied to a rendered URL, so a
  blocked address fails the try the same way a real run would. A **Live
  delivery** checkbox actually sends notify and HTTP; it is off by
  default and warns that the side effects are real. Allowed private
  destinations still require `action.http_allow_cidrs` or
  `action.http_allow_hosts`.

## Runs and dead letters

**Runs** shows recent executions, including `stopped` and `suppressed`
runs and their reasons. The page can be narrowed with `?status=ok`,
`?status=failed`, `?status=stopped`, or `?status=suppressed`; the
summary counters still cover every recorded run. RawEvent ids on the
list (and on **Dead letters**) link to the Event detail page when that
Event is still retained. If the Event has been deleted, the id stays
plain text rather than becoming a dead link.

Failed runs are also published to the Redis stream `lynx.pipeline_dlq`.
There is no consumer; the stream is an inspection queue. **Dead letters**
on the Pipelines page lists those messages (time, pipeline, RawEvent id,
and a short error summary; the full error is on the tooltip when it was
truncated). The page shows how many messages are waiting, and can be
filtered by pipeline name. The same error text is still stored on the
run history in Postgres. A `stopped` or `suppressed` run is not
published to the DLQ.

**Retry** (on a failed run, or on a dead letter) loads the **current**
definition with `GetPipelineByName` and runs it against the stored
RawEvent with `RunDefinition`, even if the pipeline is currently
disabled or its trigger would not match. It does not replay a snapshot
of the definition from when the run failed, and it is not subject to
trigger cooldown. A successful retry from the DLQ (including a
deliberate stop) removes the message from the stream. A failed DLQ
retry writes a new DLQ entry with the new error, then deletes the old
one, so the failure is not silently dropped. Retrying from the Runs
page records the new outcome on the same run id and does not change
the DLQ stream. **Delete** / **Discard** removes one DLQ message, or
the current page, or all messages in the current filter (or the whole
stream when no filter is set). Those discard actions ask for
confirmation. Missing pipelines or RawEvents leave the DLQ row in
place. Batch retry and discard process at most 1000 messages per
request, which matches the default stream cap.

The stream is trimmed automatically. Defaults are
`retention.pipeline_dlq_maxlen: 1000` and
`retention.pipeline_dlq_ttl: 168h` in `lynx.yaml`. Set either value to
`0` to disable that limit.

Disabling a pipeline stops further deliveries; already-stored Events are
unchanged.
