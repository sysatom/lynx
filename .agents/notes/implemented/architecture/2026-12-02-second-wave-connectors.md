# Second-wave connectors: the remaining eleven vendors

The contract lives in `docs/architecture/connectors.md`; this note
records only why those choices were made and what they cost. It
extends `2026-12-02-builtin-connectors.md`, which deferred eleven
vendors behind a research gate.

## Why

With Miniflux, Transmission, and Memos as prototypes (plus GitHub on
its webhook path), eleven of the fifteen planned connectors were
still package slots in planning. The owner asked for the set to be
completed, with every connector's event types in the Catalog, so the
server can be configured for any of the fifteen from `lynx.yaml`.

## Trade-offs chosen

- **Shared watermark polls over eleven copies of the baseline logic.**
  Eight record-stream connectors differ only in transport and
  normalization; the baseline/backfill/cursor-advance rules are now
  implemented once in `pkg/connector/stream.go` (`PollIDRecords`,
  `PollTimeRecords`) and unit-tested there. The prototypes keep their
  own Poll implementations, which the helpers mirror, rather than
  being rewritten in the same change. The cost: two ways to express a
  record stream exist until a future change migrates the prototypes.
- **Explicit scope config over discovery.** Gitea and Drone take a
  `repos` list, Kanboard a `project_id`, NocoDB a `table_id` (plus
  optional `view_id`), Uptime Kuma a status page `slug`. Polling
  "everything" would need per-vendor discovery walks and would ingest
  scopes the operator never asked for.
- **Status page feed for Uptime Kuma.** Uptime Kuma has no complete
  official API; the published status page's heartbeat endpoint is the
  stable, documented-by-the-UI mechanism. The cost is real: an
  unpublished status page means no data, which the config template
  and the connectors doc state rather than hiding behind a socket.io
  client.
- **Daily-summary edge for Wakapi, as planned.** Heartbeats are not
  events; one `wakapi.day.summarized` per finished day with coding
  time is. Empty days advance the cursor silently, and a poll after
  downtime catches up day by day.
- **Edge time in ExternalIDs for cyclic transitions.** Monitor
  up/down and device presence repeat, so their ExternalIDs carry the
  edge time; one-shot transitions (torrent, build) keep the plain
  transition suffix, matching the prototypes.

## How we know

- Per-vendor `httptest` + `testdata` tests cover baseline silence,
  cursor advance and convergence, and each vendor's auth or session
  handshake (Shiori login, Kanboard JSON-RPC basic auth, Wakapi
  Basic API key); `pkg/connector` tests cover the shared watermark
  helpers and vendor timestamp layouts.
- `internal/server` has an assembly test enabling all fourteen
  polling connectors and asserting the aggregated Catalog contains
  every event type of all fifteen connectors (including the GitHub
  and Docker types from the built-in entries).
- The vendor mapping each implementation was built against (endpoint,
  auth, native ID, timestamp, incremental mechanism) is recorded in
  `docs/architecture/connectors.md`, including the Uptime Kuma and
  NetAlertX caveats an operator must confirm against their deployed
  versions.
