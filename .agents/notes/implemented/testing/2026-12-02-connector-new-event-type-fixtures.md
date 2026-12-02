# New connector event-type tests use documented vendor payloads (2026-12-02)

Follows up on `../feature/2026-12-02-connector-event-types.md` and
`2026-12-02-connector-testdata-real-structures.md`. The new event types
are now exercised from full vendor JSON, not hand-made stubs.

## Fixture sources

- **Transmission `torrent.removed`**: existing `testdata/torrents.json`, a
  `torrent-get` envelope with the fields the client requests
  (`hashString`, `name`, `status`, `dateCreated`, `doneDate`,
  `percentDone`, `totalSize`). A live LAN Transmission instance exists
  but was not captured, so personal torrent names and network details
  stay out of the repo. After the fixture torrent disappears, the event
  payload keeps the last known `hashString` and `name`.
- **Gitea close/reopen/merge**: existing `testdata/issues.json` and
  `testdata/pulls.json`, which already follow the Gitea Issue object
  (https://docs.gitea.com/api/operations/issue-list-issues/), including
  a closed issue (id 12: `state`, `closed_at`) and a PR's
  `pull_request.{merged,merged_at,draft,html_url}`. Tests deep-copy
  those objects and only change documented state fields.
- **Kanboard close/reopen**: existing `testdata/tasks_open.json` and
  `testdata/tasks_closed.json` JSON-RPC `getAllTasks` results. Closing
  task 41 copies the closed-task field pattern already recorded for
  task 40 (`is_active`, `date_completed`, `date_modification`).
- **Drone started / failed / errored / killed / skipped / declined**:
  existing `testdata/builds.json` Build objects, checked against
  https://docs.drone.io/api/builds/build_info/ and Drone's status
  constants (`success`, `failure`, `error`, `killed`, `skipped`,
  `declined`, `running`, `pending`). Tests clone build 71 and update
  documented Build/Stage status, `started`, `finished`, `updated`, and
  (for `error`) `error`. `failed` is asserted only for status
  `failure`.
- **Uptime Kuma maintenance**: new heartbeat envelopes derived from
  existing `testdata/heartbeats.json` (public
  `/api/status-page/heartbeat/{slug}` shape). Status `3`, message
  `Monitor under maintenance`, and `ping: null` come from the Uptime
  Kuma heartbeat object (wiki API documentation). Files:
  `heartbeats_maintenance.json`, `heartbeats_up_after_maintenance.json`,
  `heartbeats_maintenance_again.json`,
  `heartbeats_down_after_maintenance.json`.

No tokens, cookies, or home-network details were added.
