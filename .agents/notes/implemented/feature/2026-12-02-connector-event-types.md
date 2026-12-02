# Connector event types completed (2026-12-02)

Completed discrete event types for polling connectors under `pkg/connector`,
using each connector's existing poll and data source. GitHub stays on its
webhook path and was not turned into a polling connector.

## What changed

| Connector | Before | After | Notes |
|-----------|--------|-------|-------|
| miniflux | `entry.created` | unchanged | ID watermark; later read/star not visible |
| transmission | `torrent.added`, `torrent.completed` | + `torrent.removed` | same `torrent-get` list; disappearance after baseline |
| memos | `memo.created` | unchanged | body edits are out of scope by design |
| gitea | `issue.created`, `pull_request.created` | + `issue.closed`, `issue.reopened`, `pull_request.closed`, `pull_request.merged`, `pull_request.reopened` | same `state=all` issue/PR list; `last_id` cursor kept, `states` map added |
| shiori | `bookmark.created` | unchanged | id watermark; edits are mutations |
| karakeep | `bookmark.created` | unchanged | createdAt watermark |
| kanboard | `task.created` | + `task.closed`, `task.reopened` | already fetched open+closed; `last_id` kept, `states` added |
| fireflyiii | `transaction.created` | unchanged | pages stop at the id watermark, so later edits are not visible |
| drone | `build.created`, `build.succeeded`, `build.failed` | + `started`, `errored`, `killed`, `skipped`, `declined`; `failed` is now only status `failure` | `killed`/`error` were previously lumped into `failed` |
| trilium | `note.created` | unchanged | note body edits emit nothing |
| nocodb | `record.created` | unchanged | field-level record edits emit nothing |
| uptimekuma | `monitor.went_down`, `monitor.recovered` | + `entered_maintenance`, `left_maintenance` | status 3 already recorded; pending still emits nothing |
| netalertx | `device.connected`, `device.disconnected` | unchanged | presence edges already complete |
| wakapi | `day.summarized` | unchanged | one discrete fact per finished day |

Cursor compatibility: Gitea and Kanboard still decode `{initialized, last_id}`.
The first poll after upgrade records current states silently and does not
replay `*.created`. New close/reopen/merge edges use ExternalID suffixes
(`issue:<repo>:<id>:closed`); `*.created` ExternalIDs are unchanged.

Drone `killed` and `error` no longer emit `drone.build.failed`. Pipelines
that treated those outcomes as `failed` need to match the new types.

## Out of scope

- GitHub remains webhook-only. The mapped type set was later completed
  in `2026-12-03-github-webhook-event-mapping.md`; unmapped deliveries
  are still acknowledged and not ingested.
- No new pollers, no GitHub polling, no field-level diffs, no fabricated
  edges on first sight.
