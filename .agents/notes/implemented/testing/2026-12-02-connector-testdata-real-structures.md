# Connector fixtures mirror documented vendor responses

The contract lives in `docs/architecture/connectors.md`; this note
records only why those choices were made and what they cost. It
follows up on `../architecture/2026-12-02-second-wave-connectors.md`.

## Why

The second-wave connectors shipped with hand-made minimal
`testdata/*.json` shapes. The owner asked for fixtures built from
the real data structures, checked against each vendor's published
API documentation, so the tests exercise the responses the clients
will actually meet.

## Trade-offs chosen

- **Documented examples as fixture skeletons, values kept local.**
  Each fixture keeps the vendor's full object and envelope (Gitea
  Issue, Shiori `{bookmarks, maxPage, page}`, Kanboard JSON-RPC
  result, Firefly III JSON:API with `meta.pagination`, Karakeep
  Bookmark, Drone Build, Trilium Note, NocoDB `list`/`pageInfo`,
  Uptime Kuma status page + heartbeat feed, NetAlertX Devices
  collection, Wakapi summaries) with example titles, ids, and
  timestamps substituted. Fixtures that wrapped two real responses
  in one invented object (Gitea, Kanboard, Uptime Kuma) were split
  into one file per real response.
- **Fixture truth over frozen clients.** Checking the docs exposed
  four client bugs the minimal fixtures had hidden, and the clients
  were fixed rather than the fixtures bent to match them: Shiori's
  login returns a `session` field (not `session-id`) and its
  bookmarks endpoint is a paginated envelope; Kanboard's documented
  `getAllTasks` request uses named `{project_id, status_id}` params;
  NetAlertX has no `/api/v1/devices` (its documented Devices
  collection is `GET /devices` with a `{success, devices}` envelope
  and `devStatus` presence); Trilium ETAPI rejects an empty `search`
  parameter, so the connector now sends the match-all `*` query.
- **Defensive parsing kept where versions genuinely differ.**
  Kanboard still accepts string or numeric ids/timestamps (old and
  current versions differ), and NetAlertX still reads the legacy
  `devPresentLastScan` row field behind `devStatus`. The fixtures
  themselves show only the current documented shape.

## How we know

- Every vendor unit test loads the rewritten fixtures through its
  fake server and passes, including the Shiori session login,
  Kanboard named-params RPC, and NetAlertX `devStatus` transitions.
- `go tool task lint` and `go tool task test` pass.
