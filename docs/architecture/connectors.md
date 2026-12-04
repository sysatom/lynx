# Connectors

Built-in connectors poll vendor APIs on the LAN and turn what they find
into RawEvents. They run inside the Lynx server process; they are not
Exporters (external CLIs that POST ingest) and, except for GitHub,
Slack, and Trello, they do not receive webhooks.

## Layout

```
pkg/connector/                  framework only; must not import vendor packages
  connector.go                  Connector, Result, State, StateStore, EventWriter
  runner.go                     scheduling, backoff, cursor advancement
  stream.go                     PollIDRecords / PollTimeRecords / PollTransitions polls
  http.go                       thin shared resty client + HTTPError
  cursor.go, time.go            shared cursor codec and vendor timestamp parsing
  sanitize.go                   credential redaction for logged/stored errors
  miniflux/                     prototype: record stream
    minifluxtest/               fake Miniflux server shared by unit tests and BDD
  transmission/                 prototype: state transitions
  memos/                        prototype: token REST
  gitea/ shiori/ karakeep/ kanboard/ fireflyiii/
  drone/ trilium/ nocodb/ uptimekuma/ netalertx/ wakapi/
  komga/ metube/ navidrome/ duplicati/ n8n/
  grafana/ prometheus/ flowbot/
    client.go                   HTTP + auth/session only
    connector.go                Poll, CatalogEntries, Type constants
    normalize.go                vendor record -> event.IngestItem
    *_test.go, testdata/        recorded API responses + httptest servers

pkg/config                      one strong-typed section per connector
pkg/event                       Catalog; server aggregates connector entries
internal/store                  sole database layer; connector_state rows
internal/server/connectors.go   explicit assembly of enabled connectors
```

Vendor packages import `pkg/connector`; the framework never imports a
vendor package (that would be an import cycle). There is no `init()`
self-registration: `buildConnectors` in `internal/server` is the single
list of what exists, mirroring how the app assembles its other parts.

Adding a connector means: a package under `pkg/connector/<name>` with
the three files above, a config section in `pkg/config`, one assembly
block in `buildConnectors`, and tests. No framework change should be
needed; if one is, the framework seam is wrong and gets fixed first.

## Contract

```go
type Connector interface {
    Name() string                 // == RawEvent.Source
    Interval() time.Duration
    CatalogEntries() []event.TypeCatalogEntry
    Poll(ctx context.Context, cursor json.RawMessage) (Result, error)
}
```

- `cursor` is opaque JSON owned by the connector: a watermark for
  record streams (`last_id`; `last_create_time` plus the names seen at
  that timestamp), a previous-state map for transition connectors.
  The framework stores and returns it verbatim; it never looks inside.
- `Poll` returns the items found since the cursor plus the next
  cursor. A nil `NextCursor` keeps the previous one.
- The Runner writes items through `event.Service.WriteRawEventBatch`
  and persists the next cursor **only after the write succeeds**. A
  failed fetch or write records the failure and leaves the cursor
  untouched, so the next poll retries the same window; the
  `(source, external_id)` uniqueness of RawEvent absorbs duplicates.

## Poll lifecycle

One goroutine per enabled connector, started with the server:

1. Load state from `connector_states` (zero state on first run).
2. First poll with an uninitialized cursor establishes a **silent
   baseline**: it advances the cursor to the vendor's current position
   and emits nothing. History is replayed only when the operator sets
   `backfill` (a duration such as `"168h"`), in which case records at
   or after `now - backfill` are emitted on that first poll.
3. Later polls emit new discrete records and state transitions.
4. On failure the Runner backs off exponentially (connector interval
   doubled per consecutive failure, capped at 30m) and records
   `last_error` / `consecutive_failures`. Failures never become
   Events; they are visible in `connector_states` and in the
   `connector.<name>` log module.

`App.PollConnectors` runs one cycle of every connector on demand
(operations and tests).

## What counts as an Event

Connectors emit **discrete facts and state transitions**, never
field-level diffs and never per-poll snapshots:

- New record: `miniflux.entry.created`, `memos.memo.created`.
- Transition: `transmission.torrent.completed`. The connector's cursor
  carries the previous state needed to detect the edge.
- Download progress, note body edits, and similar mutations emit
  nothing.

`ExternalID` is built from the vendor's stable native ID, plus the
transition name where one record can produce several facts
(`torrent:<hash>:added`, `torrent:<hash>:completed`). `OccurredAt`
comes from the vendor record (publish/create/done time), falling back
to poll time. `Payload` is the vendor's raw record JSON; normalization
aligns only the IngestItem envelope (`Source`, `ExternalID`, `Type`,
`Title`, `OccurredAt`). Titles are rendered by the connector, not by
Catalog templates guessing vendor field names.

## Event types

Event type naming is owned by [naming](naming.md); this section only
records which types each integration emits. Catalog severity and
Pipeline triggers match the full type exactly, so outcomes that
matter (`down`, `failed`, `died`) are distinct types, not payload
fields.

Prototypes:

| Type | Source fact | ExternalID | OccurredAt |
|------|-------------|------------|------------|
| `miniflux.entry.created` | entry id > cursor | `entry:<id>` | `published_at` |
| `memos.memo.created` | memo newer than cursor | `memo:<name>` | `createTime` |
| `transmission.torrent.added` | hash unseen in cursor state | `torrent:<hash>:added` | `dateCreated` |
| `transmission.torrent.completed` | known hash becomes complete | `torrent:<hash>:completed` | `doneDate` |
| `transmission.torrent.removed` | known hash disappears from `torrent-get` | `torrent:<hash>:removed` | poll time |

A torrent first seen already complete (at baseline or later) emits
only `torrent.added`: no completion edge was observed, so none is
fabricated. The same rule holds for every transition connector: an
entity first seen in its "bad" state (a down monitor, a present
device) is recorded silently, and only a later observed change of
state emits the edge. With `backfill`, the baseline instead reports
the current state once when it falls inside the window:
recent creations for Transmission/Drone, currently down monitors
for Uptime Kuma, currently present devices for NetAlertX.

Second wave (the original fifteen connectors, including GitHub on
its webhook path). Later homepage-wave pollers are in the table after
this one:

| Type | Source fact | ExternalID | OccurredAt |
|------|-------------|------------|------------|
| `gitea.issue.created` | issue id > cursor in a configured repo | `issue:<owner/repo>:<id>` | `created_at` |
| `gitea.issue.closed` | known issue becomes `closed` | `issue:<owner/repo>:<id>:closed` | `closed_at` |
| `gitea.issue.reopened` | known issue returns to `open` | `issue:<owner/repo>:<id>:reopened` | `updated_at` |
| `gitea.pull_request.created` | pull request id > cursor in a configured repo | `pull:<owner/repo>:<id>` | `created_at` |
| `gitea.pull_request.closed` | known pull request becomes `closed` without merge | `pull:<owner/repo>:<id>:closed` | `closed_at` |
| `gitea.pull_request.merged` | known pull request becomes merged | `pull:<owner/repo>:<id>:merged` | `pull_request.merged_at` |
| `gitea.pull_request.reopened` | known pull request returns to `open` | `pull:<owner/repo>:<id>:reopened` | `updated_at` |
| `shiori.bookmark.created` | bookmark id > cursor | `bookmark:<id>` | `modified` |
| `karakeep.bookmark.created` | bookmark newer than cursor | `bookmark:<id>` | `createdAt` |
| `kanboard.task.created` | task id > cursor in the configured project | `task:<id>` | `date_creation` |
| `kanboard.task.closed` | known task becomes inactive (`is_active` false / status 0) | `task:<id>:closed` | `date_completed` |
| `kanboard.task.reopened` | known task becomes active again | `task:<id>:reopened` | poll time |
| `fireflyiii.transaction.created` | transaction id > cursor | `transaction:<id>` | `created_at` |
| `drone.build.created` | build unseen in cursor state | `build:<owner/repo>:<id>:created` | `created` |
| `drone.build.started` | known build becomes `running` | `build:<owner/repo>:<id>:started` | `started` (else `created`) |
| `drone.build.succeeded` | known build becomes `success` | `build:<owner/repo>:<id>:succeeded` | `finished` |
| `drone.build.failed` | known build becomes `failure` | `build:<owner/repo>:<id>:failed` | `finished` |
| `drone.build.errored` | known build becomes `error` | `build:<owner/repo>:<id>:errored` | `finished` |
| `drone.build.killed` | known build becomes `killed` | `build:<owner/repo>:<id>:killed` | `finished` |
| `drone.build.skipped` | known build becomes `skipped` | `build:<owner/repo>:<id>:skipped` | `finished` |
| `drone.build.declined` | known build becomes `declined` | `build:<owner/repo>:<id>:declined` | `finished` |
| `trilium.note.created` | note newer than cursor | `note:<noteId>` | `utcDateCreated` |
| `nocodb.record.created` | record newer than cursor in the configured table | `record:<table_id>:<Id>` | `CreatedAt` |
| `uptimekuma.monitor.went_down` | known monitor enters status 0 | `monitor:<id>:went_down:<poll unix>` | poll time |
| `uptimekuma.monitor.recovered` | down monitor returns to status 1 | `monitor:<id>:recovered:<poll unix>` | poll time |
| `uptimekuma.monitor.entered_maintenance` | known monitor enters status 3 | `monitor:<id>:entered_maintenance:<poll unix>` | poll time |
| `uptimekuma.monitor.left_maintenance` | monitor leaves status 3 for a non-down state | `monitor:<id>:left_maintenance:<poll unix>` | poll time |
| `netalertx.device.connected` | known device becomes present | `device:<mac>:connected:<edge unix>` | `devLastConnection` |
| `netalertx.device.disconnected` | present device stops being present | `device:<mac>:disconnected:<edge unix>` | poll time |
| `wakapi.day.summarized` | a finished day with coding time passes the cursor | `summary:<YYYY-MM-DD>` | day end (next midnight UTC) |

Homepage wave:

| Type | Source fact | ExternalID | OccurredAt |
|------|-------------|------------|------------|
| `komga.book.created` | book `created` newer than the cursor | `book:<id>` | `created` |
| `komga.series.created` | series `created` newer than the cursor | `series:<id>` | `created` |
| `metube.download.finished` | `GET /history` `done` row with `status=finished` newer than the cursor | `download:<id>:<timestamp>` | history `timestamp` (Unix nanoseconds in public samples) |
| `metube.download.failed` | `done` row with `status=error` or a non-empty `error` | `download:<id>:<timestamp>` | same |
| `navidrome.album.added` | album in `getAlbumList2?type=newest` newer than the cursor | `album:<id>` | `created` |
| `duplicati.backup.completed` | a job's `LastBackupFinished` advances and `LastErrorDate` is not at or after that finish | `backup:<id>:<occurred>` | `LastBackupFinished` |
| `duplicati.backup.failed` | a job's latest finish is associated with `LastErrorDate` at or after `LastBackupFinished` | `backup:<id>:<occurred>` | `LastErrorDate` if set, else `LastBackupFinished` |
| `n8n.execution.succeeded` | execution `status=success` newer than the cursor | `execution:<id>` | `stoppedAt` (else `startedAt`) |
| `n8n.execution.failed` | execution `status` is `error` or `crashed` | `execution:<id>` | same |
| `n8n.execution.canceled` | execution `status=canceled` | `execution:<id>` | same |
| `grafana.alert.firing` | a previously non-firing (or unseen after baseline) fingerprint becomes `active` or `suppressed` | `alert:<fingerprint>:firing:<unix>` | `startsAt` |
| `grafana.alert.resolved` | a previously firing fingerprint leaves that set or disappears | `alert:<fingerprint>:resolved:<unix>` | poll time |
| `prometheus.alert.firing` | a previously non-firing alert becomes `state=firing` | `alert:<sorted labels>:firing:<unix>` | `activeAt` |
| `prometheus.alert.resolved` | a previously firing alert leaves the firing set or disappears | `alert:<sorted labels>:resolved:<unix>` | poll time |
| `flowbot.pipeline.succeeded` | pipeline run `status=2` (PipelineDone) and id above the pipeline watermark | `pipeline-run:<id>` | `completed_at` (else `started_at`) |
| `flowbot.pipeline.failed` | pipeline run `status=4` (PipelineFailed) | `pipeline-run:<id>` | same |
| `flowbot.pipeline.canceled` | pipeline run `status=3` (PipelineCancel) | `pipeline-run:<id>` | same |
| `flowbot.workflow.succeeded` | workflow run `status=2` (WorkflowRunDone) and id above the workflow watermark | `workflow-run:<id>` | same |
| `flowbot.workflow.failed` | workflow run `status=3` (WorkflowRunFailed) | `workflow-run:<id>` | same |

Record-stream connectors of the second wave run on the shared
watermark polls in `pkg/connector/stream.go` (`PollIDRecords` for
monotonic native ids, `PollTimeRecords` for creation-time watermarks
with same-timestamp convergence); the prototypes keep their own
Poll implementations, which the helpers mirror. Gitea and Kanboard keep the `last_id` watermark for creations and add a `states` map in the same cursor so later close/reopen/merge edges can be observed on the full list those connectors already fetch. An existing `{initialized, last_id}` cursor still decodes: the first poll after upgrade records current states silently and does not replay created events. Transition
connectors of the second wave run on `PollTransitions` in the same
file, which keeps a previous-state map in the cursor, like
Transmission. Repeated edges (monitor down/recovery, device
presence) include the edge time in the ExternalID so cycles are
not absorbed by `(source, external_id)` uniqueness.

Legacy two-segment types migrated with this scheme (pre-1.0, no
compatibility shims; stored Pipeline definitions referencing old types
must be renamed):

- `docker.container` -> `docker.container.created|started|died|oom_killed`;
  Docker actions outside this finite set are not ingested. Severity:
  `died` warning, `oom_killed` error. Payload: top-level `Action`,
  `Name`, `ID`, `Type`, `Image`; optional `From`, `Scope`, `ExitCode`,
  `ExecDuration`, `Signal`; full Actor `Attributes` map for labels.
- `github.issue` -> `github.issue.opened|closed|reopened` from the
  webhook `action`, plus `github.issue.deleted`. Other issue actions
  are acknowledged, not ingested. ExternalID `issue:<issue.id>:<action>`.
- `github.push` -> `github.repo.pushed`, ExternalID
  `push:<repository.id>:<after>`.

The GitHub webhook (`POST /api/v1/oauth/github/webhook`) is not a
poller. It maps `X-GitHub-Event` and payload fields into the types
below and writes a RawEvent; anything outside this set is acknowledged
with 204 and not ingested. OccurredAt is the ingest time (the handler
does not set it from the payload).

| Type | GitHub event / action | ExternalID | Key payload fields |
|------|-----------------------|------------|--------------------|
| `github.issue.opened` | `issues` / `opened` | `issue:<issue.id>:opened` | `issue.id`, `issue.title` |
| `github.issue.closed` | `issues` / `closed` | `issue:<issue.id>:closed` | `issue.id`, `issue.title` |
| `github.issue.reopened` | `issues` / `reopened` | `issue:<issue.id>:reopened` | `issue.id`, `issue.title` |
| `github.issue.deleted` | `issues` / `deleted` | `issue:<issue.id>:deleted` | `issue.id`, `issue.title` |
| `github.repo.pushed` | `push` | `push:<repository.id>:<after>` | `repository.id`, `after`, `ref` |
| `github.pull_request.opened` | `pull_request` / `opened` | `pull:<pull_request.id>:opened` | `pull_request.id`, `title` |
| `github.pull_request.closed` | `pull_request` / `closed` when `merged` is false | `pull:<pull_request.id>:closed` | `pull_request.id`, `title`, `merged` |
| `github.pull_request.merged` | `pull_request` / `closed` when `merged` is true | `pull:<pull_request.id>:merged` | `pull_request.merged`, `merged_at` |
| `github.pull_request.reopened` | `pull_request` / `reopened` | `pull:<pull_request.id>:reopened` | `pull_request.id`, `title` |
| `github.pull_request.approved` | `pull_request_review` / `submitted` and `review.state` is `approved` | `review:<review.id>:approved` | `review.id`, `review.state`, `pull_request.title` |
| `github.pull_request.changes_requested` | `pull_request_review` / `submitted` and `review.state` is `changes_requested` | `review:<review.id>:changes_requested` | same |
| `github.release.published` | `release` / `published` | `release:<release.id>:published` | `release.id`, `name` or `tag_name` |
| `github.release.unpublished` | `release` / `unpublished` | `release:<release.id>:unpublished` | same |
| `github.release.deleted` | `release` / `deleted` | `release:<release.id>:deleted` | same |
| `github.branch.created` | `create` / `ref_type=branch` | `create:<repository.id>:branch:<ref>` | `ref`, `ref_type`, `repository.id` |
| `github.tag.created` | `create` / `ref_type=tag` | `create:<repository.id>:tag:<ref>` | same |
| `github.branch.deleted` | `delete` / `ref_type=branch` | `delete:<repository.id>:branch:<ref>` | same |
| `github.tag.deleted` | `delete` / `ref_type=tag` | `delete:<repository.id>:tag:<ref>` | same |
| `github.repo.forked` | `fork` | `fork:<forkee.id>` | `forkee.id`, `forkee.full_name` |
| `github.repo.created` | `repository` / `created` | `repo:<repository.id>:created` | `repository.id`, `full_name` |
| `github.repo.deleted` | `repository` / `deleted` | `repo:<repository.id>:deleted` | same |
| `github.repo.archived` | `repository` / `archived` | `repo:<repository.id>:archived` | same |
| `github.repo.unarchived` | `repository` / `unarchived` | `repo:<repository.id>:unarchived` | same |
| `github.repo.publicized` | `repository` / `publicized`, or the `public` event | `repo:<repository.id>:publicized` | same |
| `github.repo.privatized` | `repository` / `privatized` | `repo:<repository.id>:privatized` | same |
| `github.repo.renamed` | `repository` / `renamed` | `repo:<repository.id>:renamed` | same |
| `github.repo.transferred` | `repository` / `transferred` | `repo:<repository.id>:transferred` | same |
| `github.discussion.created` | `discussion` / `created` | `discussion:<discussion.id>:created` | `discussion.id`, `title` |
| `github.discussion.closed` | `discussion` / `closed` | `discussion:<discussion.id>:closed` | same |
| `github.discussion.reopened` | `discussion` / `reopened` | `discussion:<discussion.id>:reopened` | same |
| `github.discussion.deleted` | `discussion` / `deleted` | `discussion:<discussion.id>:deleted` | same |
| `github.discussion.answered` | `discussion` / `answered` | `discussion:<discussion.id>:answered` | same |

The Slack Events API endpoint (`POST /api/v1/oauth/slack/webhook`) is
also not a poller. It verifies the Slack signing secret, acknowledges
`url_verification`, maps the inner `event.type`, and writes a RawEvent
with source `slack`. Anything outside the set below is acknowledged
with 204 and not ingested. Bot echoes (`bot_id` or `bot_message`) and
noisy message subtypes are dropped. OccurredAt is taken from `event.ts`,
`event.event_ts`, or `event_time` when present. ExternalID prefers the
envelope `event_id`. Permalinks are derived as
`https://slack.com/archives/{channel}/p{ts without a dot}`.


| Type | Slack event | ExternalID | Key payload fields |
|------|-------------|------------|--------------------|
| `slack.app.mentioned` | `app_mention` | envelope `event_id` | `event.channel`, `event.user`, `event.text`, `event.ts` |
| `slack.message.posted` | `message` (user messages, including `file_share`) | envelope `event_id` | `event.channel`, `event.user`, `event.text`, `event.ts` |
| `slack.reaction.added` | `reaction_added` | envelope `event_id` | `event.reaction`, `event.user`, `event.item.channel`, `event.item.ts` |
| `slack.reaction.removed` | `reaction_removed` | envelope `event_id` | same |
| `slack.channel.created` | `channel_created` | envelope `event_id` | `event.channel.id`, `event.channel.name` |
| `slack.channel.archived` | `channel_archive` | envelope `event_id` | `event.channel` |
| `slack.channel.unarchived` | `channel_unarchive` | envelope `event_id` | `event.channel` |
| `slack.channel.renamed` | `channel_rename` | envelope `event_id` | `event.channel.id`, `event.channel.name` |
| `slack.channel.deleted` | `channel_deleted` | envelope `event_id` | `event.channel` |
| `slack.member.joined` | `member_joined_channel` | envelope `event_id` | `event.channel`, `event.user` |
| `slack.member.left` | `member_left_channel` | envelope `event_id` | `event.channel`, `event.user` |

The Trello webhook (`POST /api/v1/oauth/trello/webhook`, plus `HEAD` for
Trello's creation probe) is also not a poller. After OAuth 1.0a connect,
Lynx registers webhooks on the authorized member and on each open board
(or `connectors.trello.board_ids`). It verifies `X-Trello-Webhook` as
base64(HMAC-SHA1(app_secret, raw body + webhook_url)), maps
`action.type`, and writes a RawEvent with source `trello`. Anything
outside the set below is acknowledged with 200 and not ingested.
OccurredAt is `action.date`. ExternalID is `action.id`. Permalinks are
`https://trello.com/c/{card.shortLink}` or `/b/{board.shortLink}`.

| Type | Trello action | ExternalID | Key payload fields |
|------|---------------|------------|--------------------|
| `trello.card.created` | `createCard` | `action.id` | `data.card`, `data.board`, `data.list` |
| `trello.card.copied` | `copyCard` | `action.id` | `data.card`, `data.board` |
| `trello.card.updated` | `updateCard` when `old.name` or `old.desc` | `action.id` | `data.card`, `data.old` |
| `trello.card.moved` | `updateCard` when `old.idList` or `old.idBoard`; also `moveCardToBoard` / `moveCardFromBoard` | `action.id` | `data.listAfter`, `data.board`, `data.card` |
| `trello.card.archived` | `updateCard` when `old.closed` and the card is closed | `action.id` | `data.card.closed` |
| `trello.card.unarchived` | `updateCard` when `old.closed` and the card is open | `action.id` | `data.card.closed` |
| `trello.card.deleted` | `deleteCard` | `action.id` | `data.card`, `data.board` |
| `trello.card.due_changed` | `updateCard` when `old.due` or `old.dueComplete` | `action.id` | `data.card` |
| `trello.comment.added` | `commentCard` | `action.id` | `data.text`, `data.card`, `data.board` |
| `trello.checklist.item_updated` | `updateCheckItemStateOnCard`, `updateCheckItem` | `action.id` | `data.checkItem`, `data.card` |
| `trello.list.created` | `createList` | `action.id` | `data.list`, `data.board` |
| `trello.list.renamed` | `updateList` when `old.name` | `action.id` | `data.list`, `data.old` |
| `trello.list.archived` / `trello.list.unarchived` | `updateList` when `old.closed` | `action.id` | `data.list.closed` |
| `trello.board.created` | `createBoard` | `action.id` | `data.board` |
| `trello.board.renamed` | `updateBoard` when `old.name` | `action.id` | `data.board` |
| `trello.board.member_added` | `addMemberToBoard` | `action.id` | `data.member`, `data.board` |
| `trello.board.member_removed` | `removeMemberFromBoard` | `action.id` | `data.member`, `data.board` |

Position-only `updateCard` (same-list reorder) and other unlisted
actions are acknowledged and not ingested.


When `event_id` is missing, a fallback ExternalID is composed from the
type, channel, timestamp, and (when relevant) user or reaction.


The `public` event and `repository`/`publicized` share a type and
ExternalID so a double delivery of the same visibility change
dedupes. GitHub has no `pull_request` action named `merged`; a merge
is `action=closed` with `pull_request.merged=true`. Release
`published` covers both stable and pre-release publication.

Webhook deliveries that are not in the table are acknowledged with
204 and not ingested. That includes handshake and hook metadata
(`ping`, `meta`, `installation*`, `github_app_authorization`);
field-level or high-volume issue/PR actions (`labeled`, `assigned`,
`edited`, `synchronize`, `review_requested`, `ready_for_review`,
…); comment-only or dismissed reviews, and comment events
(`issue_comment`, `commit_comment`, `discussion_comment`,
`pull_request_review_comment`); release `created` (overlaps
`published` and fires for drafts), `edited`, `prereleased`, and
`released`; `star` and `watch`; CI (`workflow_*`, `check_*`,
`status`); security and package alerts (`dependabot_alert`,
`code_scanning_alert`, `secret_scanning_alert`, `package`, …); and
org/admin, project, milestone, label, wiki, and deployment events.

## Persistence

Ent entity `connector_states` (`internal/store/ent/schema/connector_state.go`,
generated code via `go tool task ent`): connector name as ID, opaque
cursor bytes, `last_poll_at`, `last_success_at`, `last_error`,
`consecutive_failures`, `updated_at`. All queries live in
`internal/store/connector_state.go`, implementing
`connector.StateStore`. Redis is not used for cursors.

## Configuration

One `connectors:` root in `lynx.yaml` (see
`docs/reference/config.yaml`). Each polling connector shares
`enabled`, `endpoint`, `interval`, and `backfill` (duration strings;
empty interval takes the connector default, floored at 30s) plus its
own credential fields. Credentials may be written literally or via the
config file's existing `${VAR}` expansion; examples use `${VAR}`.
Connector endpoints are operator-configured trusted LAN addresses:
they are not subject to the `http_request` SSRF policy, and credentials
must never appear in logs or stored errors.

GitHub lives under `connectors.github`, Slack under
`connectors.slack`, and Trello under `connectors.trello`, but they are
exceptions that prove the rule: OAuth plus inbound event deliveries, no
polling, assembled nowhere in `buildConnectors`. Their webhooks keep
writing RawEvents directly, with the native ExternalIDs above so a
future poll would dedupe against those deliveries. The sealed GitHub
token is read back only to call GitHub's user API for the linked-account
status on the Apps page; the sealed Slack bot token is read back only
to call Slack's `auth.test` API for the linked workspace; the sealed
Trello token is read back to refresh the member identity and to
register or remove Trello webhooks. None of these tokens is used to
poll vendor APIs.

The Apps page (`/app/apps`) is a read-only catalog over this same
configuration: one card per catalog entry, status from
`connector_states`, and exporter cards for sources present in
`ingest_heartbeats`. Exporter Connected status uses `last_alive_at`
(process heartbeat, fresh within 90s); `last_seen_at` is the last
event only. Its static display catalog lives in
`internal/server/apps.go`; a test reflects over `ConnectorsConfig`
and fails when a connector has no catalog entry, so adding a
connector above also means adding its Apps entry. The page never
writes configuration.

## Second-wave vendor mappings

Each vendor below was implemented against the checked mapping in
this table (endpoint, auth, stable native ID, timestamp field,
pagination/incremental mechanism). Scope questions left open in
planning are settled here, in favor of explicit operator config.

| Vendor | Endpoint | Auth | Native ID / timestamp | Incremental mechanism |
|--------|----------|------|-----------------------|-----------------------|
| gitea | `GET /api/v1/repos/{owner}/{repo}/issues?state=all&type=issues\|pulls` for each `repos` entry | `Authorization: token <token>` | instance-wide issue/PR `id` / `created_at`, plus `state` and `pull_request.merged` | page at 50; creations use `id > last_id`, later close/reopen/merge edges use a `states` map in the same cursor; per-kind HTTP 404 (unit disabled, external tracker, or mirror without local pulls) skips that kind for the repo |
| shiori | `POST /api/login`, then `GET /api/bookmarks?page=` (legacy API in upstream `docs/API.md`) | `session` field from login, sent as `X-Session-Id` header | bookmark `id` / `modified` (`2006-01-02 15:04:05`) | `{bookmarks, maxPage, page}` envelope paged through, keep `id > last_id` |
| karakeep | `GET /api/v1/bookmarks?limit=100&cursor=` | Bearer API key | bookmark `id` / `createdAt` | `nextCursor` paging until the watermark |
| kanboard | `POST /jsonrpc.php` `getAllTasks` with named params `{project_id, status_id}` for status 1 and 0 | Basic `jsonrpc:<api token>` | task `id` / `date_creation` (unix; string on old versions, number on current); close uses `is_active` / `date_completed` | full project list; creations use `id > last_id`, later close/reopen edges use a `states` map in the same cursor |
| fireflyiii | `GET /api/v1/transactions?limit=50&page=` | Bearer personal access token | transaction `id` (string) / `created_at` | pages newest-first, stop at the watermark |
| drone | `GET /api/repos/{owner}/{repo}/builds?page=&per_page=50` for each `repos` entry | Bearer token | build `id` / `created`, `finished` (unix) | full list diffed against cursor state map |
| trilium | `GET /etapi/notes?search=*&orderBy=dateCreated&orderDirection=desc` (`search` is mandatory; `*` is the match-all query ETAPI clients use) | ETAPI token in `Authorization` header | `noteId` / `utcDateCreated` (`2006-01-02 15:04:05.000Z`) | search window filtered by time watermark |
| nocodb | `GET /api/v2/tables/{table_id}/records?limit=100&offset=&sort=-CreatedAt` (+ `viewId` when `view_id` set) | `xc-token` API token | record `Id` / `CreatedAt` | offset paging over the whole configured table, newest first, so the baseline covers every existing record |
| uptimekuma | `GET /metrics` (`monitor_status` gauges) | metrics API key as HTTP Basic (empty username, key as password); optional when UK auth is disabled | `monitor_id` label (else name/type/url composite) / poll time | latest gauge per monitor diffed against cursor state map |
| netalertx | `GET /devices` on the NetAlertX API server (the `GRAPHQL_PORT` service, not the web UI) | Bearer API token | device `devMAC` / `devLastConnection`; presence is `devStatus` (`online`/`offline`) | `{success, devices}` envelope diffed against cursor state map |
| wakapi | `GET /api/compat/wakatime/v1/users/current/summaries?start=&end=` (one day per request) | Basic auth with base64 API key | day `range.date` / `grand_total.total_seconds` | cursor is the last summarized day; polls catch up day by day |

Homepage-wave vendor mappings (checked against each vendor's public API or, for Flowbot, the automate JSON handlers in the Flowbot repo — Lynx does not import that module):

| Vendor | Endpoint | Auth | Native ID / timestamp | Incremental mechanism |
|--------|----------|------|-----------------------|-----------------------|
| komga | `POST /api/v1/books/list` and `POST /api/v1/series/list` with `sort=createdDate,desc` | `X-API-Key` | book/series `id` / `created` | paged at 100, newest first, time watermark with same-timestamp keys `book:<id>` / `series:<id>` |
| metube | `GET /history` | optional HTTP basic auth | `done[].id` plus `timestamp` | full `done` list filtered by time watermark; queue/pending ignored |
| navidrome | `GET /rest/getAlbumList2.view?type=newest&size=500&f=json` | OpenSubsonic `u`+`apiKey` | album `id` / `created` | newest window filtered by time watermark |
| duplicati | `POST /api/v1/auth/login` then `GET /api/v1/backups` | server password → short-lived `AccessToken` Bearer | job `Backup.ID` / `Metadata.LastBackupFinished` and `LastErrorDate` | per-job stamp of those two fields; at most the latest run per job per poll |
| n8n | `GET /api/v1/executions?limit=100` | `X-N8N-API-KEY` | execution `id` / `stoppedAt` | `nextCursor` pages, stop after the time watermark; only terminal statuses |
| grafana | `GET /api/alertmanager/grafana/api/v2/alerts` | Grafana service-account Bearer token | alert `fingerprint` / `startsAt` | cursor state map of firing fingerprints; first sighting silent; disappear or leave `active`/`suppressed` emits resolved |
| prometheus | `GET /api/v1/alerts` | optional HTTP basic auth | sorted `labels` / `activeAt` | same firing/resolved state map; `pending` is not firing |
| flowbot | `GET /service/automate/pipeline/list` and `.../pipeline/runs/:name`, plus `.../workflow/list` and `.../workflow/runs/:name` | `Authorization: Bearer` or `X-AccessToken` | pipeline and workflow run `id` (separate sequences) / `completed_at` | two last_id watermarks; in-progress statuses are ignored |

One mapping carries a deployment caveat the operator must confirm:
NetAlertX serves its Devices collection API from a separate API
server (the `GRAPHQL_PORT` service), so its `endpoint` must point
there, not at the web UI, whose older
`query_json.php?file=table_devices.json` JSON files are superseded.
Uptime Kuma has no complete official REST monitor API, so this
connector polls the Prometheus `/metrics` feed instead; once the
first metrics API key exists, username/password Basic Auth for
`/metrics` is permanently disabled upstream.

Per-vendor `testdata/*.json` fixtures mirror the documented
response structures above (full vendor objects and envelopes, not
minimal hand-made shapes); the mapping table is the source each
fixture was checked against.

## Testing

Per testing policy: table-driven unit tests per vendor against
`testdata/*.json` response samples served by `httptest` (auth headers,
session handshake, cursor advance, backfill windows, same-timestamp
convergence); Runner behavior tests with a fake connector (cursor
advances only after a successful write, any failure is recorded and
leaves the cursor untouched, stored errors are sanitized); BDD
specs in `tests/specs` drive every polling connector (Miniflux via
the shared `minifluxtest` fake, the others via `tests/specs/fakes`)
through `PollConnectors` to a projected Event, and post official
GitHub webhook samples through the signed webhook path. Slack mapping
and signature tests cover the Events API envelope, URL verification
challenge, and signing-secret rejection cases. Trello tests cover
OAuth 1.0a signatures and token exchange, webhook HMAC verification
(missing secret, bad signature, valid, and the HEAD probe), and
mapping of the common action types.
