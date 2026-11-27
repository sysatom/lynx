# Event hub foundation

## Decision

Lynx is a greenfield event hub. Durable facts are `RawEvent`; UI rows are `Event` (1:1 projection). Pipelines subscribe to `RawEvent.type`. Ingest converges on HTTP `WriteRawEvent` (API, exporters, later GitHub).

## Trade-offs

- Dual tables amplify storage; Event TTL is 60 days, RawEvent does not expire yet (partition later as M1.5).
- No capability/provider layer; actions are a closed enum.
- UI lives in `internal/views` (not importable).

## Success

Ingest → RawEvent → outbox → Event list and pipeline actions work under `go tool task lint` / `test`.
