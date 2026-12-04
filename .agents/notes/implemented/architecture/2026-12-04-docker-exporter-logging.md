# Docker exporter logs lifecycle, ingest, and skip reasons

## Why

`lynx-exporter-docker` only logged mode selection (API vs stdin), parse
failures, and ingest errors. An operator could not see that the process
had started against a Lynx URL, that a container event had been accepted
(or treated as a duplicate), that unmapped Docker actions were being
skipped, or that shutdown / stream end had happened. Failures already
had a log line; success and lifecycle did not.

## Decision

- Startup logs `lynx_url` only (never the token).
- Mode seams stay explicit: forced stdin, API stream host, API→stdin
  fallback warn, Docker ping reachability at debug.
- Successful ingest logs at info with action, name, id, type, created,
  and raw_event_id — matching the server write-log density for rare
  container lifecycle events.
- Unmapped actions stay debug (routine Docker noise such as restart /
  pause), not info.
- Ingest errors include action/status/id fields; payloads and tokens
  stay out of the log.
- Shutdown, stdin close/stop, and unexpected events-stream end each get
  one line so a quiet exit is distinguishable from a hung process.

## Gave up

- Info-level logging for every Docker event line before the mapped-set
  filter. That would flood under busy engines; the finite create/start/
  die/oom set is the operator signal.
- Capturing flog output in exporter unit tests. The mapping table is
  already covered; log wording is not a contract worth locking here.

## How we know

- `go test ./cmd/exporter/docker/` and `go tool task lint` pass.
