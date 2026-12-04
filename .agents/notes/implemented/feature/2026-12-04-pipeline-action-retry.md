# Pipeline action lightweight backoff retry

## Why

A brief peer outage (a few seconds) sent `http_request` and external
notify failures straight to the pipeline DLQ, which was too sensitive.

## Decision

Add an in-process fixed backoff around those two step kinds in
`runSteps`. Defaults (`pipelines.retry`): enabled, 3 attempts, 1s
interval. A pipeline may override enable and attempts in the editor;
the interval stays global.

Transient: timeouts, connection refused/reset, HTTP 5xx, and 429.
Not retried: other 4xx (including 401/403/404), context cancel,
config/template/policy errors, channel not found or disabled.
In-app notify (empty channel) is not retried. `notify.Service.post`
is unchanged so channel Test stays single-shot. Editor try-run
(`TrySteps`) and MCP `dry_run_pipeline` do not retry.

HandleRawEvent, TriggerDefinition, and RunDefinition share the same
retry. Cooldown is claimed before the run and is not reset by retries.
The outbox message is not ACKed until the run including retries
finishes. A restart mid-backoff can drop the in-flight delay; the
message may be redelivered and then `suppressed` if cooldown already
claimed. A retry may deliver twice if the peer already processed the
first request.

## Gave up

No durable delayed queue or general-purpose job scheduler. Surviving
a process restart mid-retry is not required.
