# Ingest sensitive field redaction

## Why

Generic webhooks and exporters sometimes put Authorization, Cookie, or
API keys in the payload, which then persisted in plaintext in
RawEvent.

## Decision

`event.Service.WriteRawEventBatch` (all ingest paths, including
pollers) runs `pkg/redact` after empty-payload defaulting and before
persist. Matching JSON object keys are replaced with `***`; the event
is not dropped. Nested objects and arrays are walked with a depth cap
of 16 and a visit cap of 10_000. Defaults are on and include common
header and secret key names plus suffixes such as `_token` and
`_password`. Extra exact keys and key-name regexes come from
`ingest.redaction`. Already-stored events are not rewritten.
Pre-redaction values are not logged. The RawEvent field set is
unchanged.

## Gave up

No retroactive rewrite of historical payloads. No value-based
detection of secrets (key names and regexes only).
