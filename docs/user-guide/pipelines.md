# Pipelines

A pipeline is an event-triggered sequence of steps. It runs when a
matching RawEvent is ingested. The only actions are `notify` and
`http_request`; there is no separate webhook action.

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

Save from the editor. The list can pause, resume, or delete a pipeline.
**Runs** shows recent executions.

Failed runs are also published to the Redis stream `lynx.pipeline_dlq`.
There is no consumer; the stream is an inspection queue. **Dead letters**
on the Pipelines page lists those messages (time, pipeline, RawEvent id,
and error). The same error text is still stored on the run history in
Postgres. Opening Dead letters does not acknowledge or retry messages.

Disabling a pipeline stops further deliveries; already-stored Events are
unchanged.
