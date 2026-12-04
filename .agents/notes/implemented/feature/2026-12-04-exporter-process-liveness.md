# Exporter process liveness via push heartbeat

## Why

Apps treated any `ingest_heartbeats` row as Connected using
`last_seen_at` (last event). Exporters have no event cadence, so a
stopped Docker exporter stayed Connected for minutes. Operators need
process liveness, not “ever ingested”.

## Decision

- Add nullable `last_alive_at` on `ingest_heartbeats`. Event ingest
  still updates only `last_seen_at` / `last_external_id`.
- New `POST /api/v1/ingest/heartbeat` with `{source}` under the ingest
  token (and `allowed_sources`); `TouchAlive` upserts `last_alive_at`
  only.
- `pkg/exporter.Client.Heartbeat`; Docker exporter posts immediately
  then every 30s.
- Apps: Connected iff `last_alive_at` within 90s; otherwise Offline in
  Available, with Last alive or Last seen detail. Heartbeat alone is
  enough to create the card.

## Gave up

- Ageing Connected off `last_seen_at` alone (false positives for quiet
  but live exporters; false Connected for dead ones).
- Configurable intervals in `lynx.yaml` for the first cut; 30s/90s are
  fixed constants.
- Pull probes from Lynx to the CLI (no listen address on exporters).

## How we know

- `TestBuildAppCards_ExporterOfflineWithoutFreshAlive_Behavior` and
  the updated Connected exporter assertions in `apps_test.go`.
- `TestHeartbeat_PostsSourceWithAuth_Behavior` in `pkg/exporter`.
- `go test ./internal/server ./pkg/exporter ./cmd/exporter/docker/` and
  `go tool task lint` pass.
