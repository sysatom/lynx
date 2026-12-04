# Connectors

Built-in connectors run inside the Lynx server and turn vendor APIs into
RawEvents. They are not [exporters](./ingest.md). Except for GitHub,
Slack, and Trello, they poll; they do not receive webhooks.

Enable a connector under `connectors:` in `lynx.yaml`. Credentials may
use `${VAR}` expansion so secrets stay out of the file. Each polling
connector has an `endpoint` plus `interval` and optional `backfill`. An
empty interval uses that connector's default (floored at 30s). An empty
backfill means the first poll only establishes a silent baseline; it
does not replay history unless you set a backfill window.

Polling connectors in the current tree: Miniflux, Transmission, Memos,
Gitea, Shiori, Karakeep, Kanboard, Firefly III, Drone, Trilium, NocoDB,
Uptime Kuma, NetAlertX, Wakapi, Komga, MeTube, Navidrome, Duplicati,
n8n, Grafana, Prometheus, and Flowbot. Field-level mappings, auth, and
caveats (Uptime Kuma uses the metrics API key on `/metrics`;
NetAlertX must target its API port, not the web UI) are in
[`docs/architecture/connectors.md`](../architecture/connectors.md).

The Apps page is the catalog for all of these integrations. It lists
every built-in connector, GitHub, Slack, and Trello (enabled or not), shows each
enabled connector's last poll outcome, and links to its filtered
Events view. Connectors are still configured only in `lynx.yaml`: an
app that is not enabled gets a Setup dialog with the block to paste
in; a connected connector keeps a Configure action that reopens the
same snippet (set `enabled: false` or remove the block to disconnect).
Lynx must be restarted after editing the file. The page does not write
`lynx.yaml`. Exporters have no catalog entry of their own; an exporter
appears after its source first reports an event or a process heartbeat.
Connected requires a fresh process heartbeat (`last_alive_at` within
90s); otherwise the card shows Offline with Last alive / Last seen.
There is no yaml Configure action. Ingest tokens are managed from the
API tokens banner on the Apps page, which leads to the Tokens page.



## Event types

Each connector emits discrete facts or state transitions, never field-level
edits. The full mapping (source fact, ExternalID, timestamp) is in
[`docs/architecture/connectors.md`](../architecture/connectors.md#event-types).

| Connector | Event types |
|-----------|-------------|
| Miniflux | `miniflux.entry.created` |
| Transmission | `transmission.torrent.added`, `transmission.torrent.completed`, `transmission.torrent.removed` |
| Memos | `memos.memo.created` |
| Gitea | `gitea.issue.created`, `gitea.issue.closed`, `gitea.issue.reopened`, `gitea.pull_request.created`, `gitea.pull_request.closed`, `gitea.pull_request.merged`, `gitea.pull_request.reopened` |
| Shiori | `shiori.bookmark.created` |
| Karakeep | `karakeep.bookmark.created` |
| Kanboard | `kanboard.task.created`, `kanboard.task.closed`, `kanboard.task.reopened` |
| Firefly III | `fireflyiii.transaction.created` |
| Drone | `drone.build.created`, `drone.build.started`, `drone.build.succeeded`, `drone.build.failed`, `drone.build.errored`, `drone.build.killed`, `drone.build.skipped`, `drone.build.declined` |
| Trilium | `trilium.note.created` |
| NocoDB | `nocodb.record.created` |
| Uptime Kuma | `uptimekuma.monitor.went_down`, `uptimekuma.monitor.recovered`, `uptimekuma.monitor.entered_maintenance`, `uptimekuma.monitor.left_maintenance` |
| NetAlertX | `netalertx.device.connected`, `netalertx.device.disconnected` |
| Wakapi | `wakapi.day.summarized` |
| Komga | `komga.book.created`, `komga.series.created` |
| MeTube | `metube.download.finished`, `metube.download.failed` |
| Navidrome | `navidrome.album.added` |
| Duplicati | `duplicati.backup.completed`, `duplicati.backup.failed` |
| n8n | `n8n.execution.succeeded`, `n8n.execution.failed`, `n8n.execution.canceled` |
| Grafana | `grafana.alert.firing`, `grafana.alert.resolved` |
| Prometheus | `prometheus.alert.firing`, `prometheus.alert.resolved` |
| Flowbot | `flowbot.pipeline.succeeded`, `flowbot.pipeline.failed`, `flowbot.pipeline.canceled`, `flowbot.workflow.succeeded`, `flowbot.workflow.failed` |
| Trello (webhook, not a poller) | `trello.card.created`, `trello.card.copied`, `trello.card.updated`, `trello.card.moved`, `trello.card.archived`, `trello.card.unarchived`, `trello.card.deleted`, `trello.card.due_changed`, `trello.comment.added`, `trello.checklist.item_updated`, `trello.list.created`, `trello.list.renamed`, `trello.list.archived`, `trello.list.unarchived`, `trello.board.created`, `trello.board.renamed`, `trello.board.member_added`, `trello.board.member_removed` |
| Slack (Events API, not a poller) | `slack.app.mentioned`, `slack.message.posted`, `slack.reaction.added`, `slack.reaction.removed`, `slack.channel.created`, `slack.channel.archived`, `slack.channel.unarchived`, `slack.channel.renamed`, `slack.channel.deleted`, `slack.member.joined`, `slack.member.left` |
| GitHub (webhook, not a poller) | `github.issue.opened`, `github.issue.closed`, `github.issue.reopened`, `github.issue.deleted`, `github.repo.pushed`, `github.pull_request.opened`, `github.pull_request.closed`, `github.pull_request.merged`, `github.pull_request.reopened`, `github.pull_request.approved`, `github.pull_request.changes_requested`, `github.release.published`, `github.release.unpublished`, `github.release.deleted`, `github.branch.created`, `github.branch.deleted`, `github.tag.created`, `github.tag.deleted`, `github.repo.forked`, `github.repo.created`, `github.repo.deleted`, `github.repo.archived`, `github.repo.unarchived`, `github.repo.publicized`, `github.repo.privatized`, `github.repo.renamed`, `github.repo.transferred`, `github.discussion.created`, `github.discussion.closed`, `github.discussion.reopened`, `github.discussion.deleted`, `github.discussion.answered` |

## GitHub

GitHub is the webhook exception: OAuth plus inbound webhooks, no
polling. Enable `connectors.github` and, if the callback or webhook must
leave the LAN, put a TLS reverse proxy in front of only the paths listed
in [`docs/developer-guide/reverse-proxy.md`](../developer-guide/reverse-proxy.md).

The GitHub card on the Apps page (and `GET /api/v1/oauth/github`) shows
whether integration is enabled, whether an account is linked, and the
GitHub login. After
you connect, Lynx seals the access token and uses it only to call
GitHub's user API (`read:user`) so the panel can show that identity.
The token is never displayed or logged. Panel sign-in stays password
and TOTP. Use Unlink on the Apps page (or `DELETE /api/v1/oauth/github`,
with the same session and CSRF as other Auth writes) to remove the
sealed token and stored identity. If no account is linked, that API
returns 404. Repository events still come from webhooks, not from
polling with that token.

`POST /api/v1/oauth/github/webhook` requires
`connectors.github.webhook_secret`. When the secret is empty, or only
whitespace, deliveries are rejected with HTTP 401 and nothing is
written. A present `X-Hub-Signature-256` header must match (constant-time
compare); a bad signature is also HTTP 401.

The webhook maps discrete repository facts: issue and discussion
lifecycle (including deletion), push, pull request
opened/closed/merged/reopened, approved or changes-requested
reviews, published/unpublished/deleted releases, branch and tag
create/delete, forks, and repository
created/deleted/archived/unarchived/visibility/renamed/transferred.
GitHub deliveries outside that set — handshake events such as
`ping`, labels and edits, PR synchronizes, comment-only reviews,
comments, stars, CI checks, and security or package alert streams —
are acknowledged with HTTP 204 and are not stored. The field-level
mapping is in
[`docs/architecture/connectors.md`](../architecture/connectors.md).

## Slack

Slack is a webhook exception: OAuth v2 bot install plus inbound Events
API deliveries, no polling. Enable `connectors.slack` and, if the
callback or Events API request URL must leave the LAN, put a TLS
reverse proxy in front of only the paths listed in
[`docs/developer-guide/reverse-proxy.md`](../developer-guide/reverse-proxy.md).

### Create the Slack app

1. Create a Slack app (from scratch) at [api.slack.com/apps](https://api.slack.com/apps).
2. Under **OAuth & Permissions**, add the redirect URL
   `https://lynx.example.com/api/v1/oauth/slack/callback` (the same
   value as `connectors.slack.redirect_url`) and the bot token scopes
   listed below.
3. Under **Event Subscriptions**, enable events and set the Request
   URL to `https://lynx.example.com/api/v1/oauth/slack/webhook`. Lynx
   answers Slack's URL verification challenge after the signing secret
   is configured. Subscribe to the bot events listed below.
4. Copy the app's Client ID, Client Secret, and Signing Secret into
   `lynx.yaml` and restart Lynx.

Default bot scopes (used when `connectors.slack.scopes` is empty):
`app_mentions:read`, `channels:history`, `channels:read`,
`groups:history`, `groups:read`, `im:history`, `im:read`,
`mpim:history`, `mpim:read`, `reactions:read`, and `team:read`.
Setting `scopes` replaces this list; it does not merge with it.

Subscribe the bot to: `app_mention`, `message.channels`,
`message.groups`, `message.im`, `message.mpim`, `reaction_added`,
`reaction_removed`, `channel_created`, `channel_archive`,
`channel_unarchive`, `channel_rename`, `channel_deleted`,
`member_joined_channel`, and `member_left_channel`.

Config keys under `connectors.slack`: `enabled`, `client_id`,
`client_secret`, `signing_secret`, `redirect_url`, and optional
`scopes`.

The Slack card on the Apps page (and `GET /api/v1/oauth/slack`) shows
whether integration is enabled, whether a workspace is linked, and the
workspace name. After you connect, Lynx seals the bot token and uses
it only to call Slack's `auth.test` API so the panel can show that
workspace. The token is never displayed or logged. Panel sign-in stays
password and TOTP. Use Unlink on the Apps page (or
`DELETE /api/v1/oauth/slack`, with the same session and CSRF as other
Auth writes) to remove the sealed token and stored identity. If no
workspace is linked, that API returns 404. Workspace events still come
from the Events API, not from polling with that token.

`POST /api/v1/oauth/slack/webhook` requires
`connectors.slack.signing_secret`. When the secret is empty, or only
whitespace, deliveries are rejected with HTTP 401 and nothing is
written — including the URL verification challenge. A present
`X-Slack-Signature` must match `v0=` plus hex(HMAC-SHA256 of
`v0:{timestamp}:{raw body}`) using the signing secret, and
`X-Slack-Request-Timestamp` must be within five minutes of the server
clock (constant-time compare). A bad signature or stale timestamp is
also HTTP 401.

The endpoint maps discrete workspace facts: app mentions, messages in
conversations the bot is in (bot echoes and noisy subtypes such as
edits, typing-adjacent replies, and join/leave system messages are
ignored), reactions added or removed, channel created, archived,
unarchived, renamed, or deleted, and membership join/leave. Slack
deliveries outside that set — for example `app_home_opened` — are
acknowledged with HTTP 204 and are not stored. The field-level mapping
is in
[`docs/architecture/connectors.md`](../architecture/connectors.md).

## Trello

Trello is a webhook exception: OAuth 1.0a plus inbound webhooks, no
polling. Official Trello also offers a `/1/authorize` "token" redirect
(the token arrives in the URL fragment and needs in-browser JavaScript)
and a newer OAuth 2.0 3LO flow whose tokens expire and must be
refreshed. Lynx uses OAuth 1.0a so the access token stays on the
server, the Apps Connect flow is a normal redirect/callback, and a
homelab install can request a `never`-expiring token.

Enable `connectors.trello` and, if the callback or webhook must leave
the LAN, put a TLS reverse proxy in front of only the paths listed in
[`docs/developer-guide/reverse-proxy.md`](../developer-guide/reverse-proxy.md).

### Create the Trello API key

1. Create a Trello Power-Up or integration at
   [trello.com/apps/admin](https://trello.com/apps/admin) (or
   [trello.com/power-ups/admin](https://trello.com/power-ups/admin)).
2. Under the **Trello Auth** tab, generate an API key and copy the
   **application secret**. The secret signs OAuth 1.0a requests and
   verifies `X-Trello-Webhook`.
3. Add your Lynx origin (for example `https://lynx.example.com`) to the
   API key's **allowed origins** so Trello will redirect back after
   consent.
4. Put the API key and application secret in `lynx.yaml` as
   `connectors.trello.api_key` and `connectors.trello.app_secret`, set
   `redirect_url` and `webhook_url` to the public HTTPS URLs below, and
   restart Lynx.

Redirect URL: `https://lynx.example.com/api/v1/oauth/trello/callback`

Webhook callback URL: `https://lynx.example.com/api/v1/oauth/trello/webhook`

Trello sends HTTP HEAD to `webhook_url` when creating a hook and
requires HTTP 200. The URL must be reachable from Trello (HTTPS on
port 443) at connect time.

The Apps page Connect button starts OAuth 1.0a (`read` scope,
`expiration` default `never`). After you allow access, Lynx seals the
access token (and token secret) with the same storage as GitHub and
Slack (`provider=trello`). It then:

- reads the authorized member (`GET /1/members/me`)
- lists that member's open boards (`GET /1/members/me/boards?filter=open`)
- registers a webhook on the **member** and on each open board (or only
  `connectors.trello.board_ids` when that list is set)

A member webhook receives actions involving that member, including
board creation, so Lynx can register a hook for a newly created board.
Board webhooks receive activity on those boards from any member.
Boards created or joined later are picked up automatically when the
member hook sees `createBoard`; otherwise use Reconnect to refresh
hooks. Lynx identifies its hooks by a `Lynx` description prefix and
does not delete unrelated webhooks on the same token.

Unlink removes Lynx webhooks, revokes the Trello token, and deletes the
sealed credentials. If no account is linked, `DELETE /api/v1/oauth/trello`
returns 404.

`POST /api/v1/oauth/trello/webhook` requires both
`connectors.trello.app_secret` and `connectors.trello.webhook_url`.
When either is empty or only whitespace, deliveries are rejected with
HTTP 401 and nothing is written. A present `X-Trello-Webhook` header
must equal base64(HMAC-SHA1 of the raw body concatenated with the
`webhook_url` exactly as it was registered), using the application
secret (constant-time compare). A bad signature is also HTTP 401.

The endpoint maps discrete board facts: card created, copied, updated
(name/description), moved (list or board), archived or unarchived,
deleted, due-date changes, comments, checklist item state changes,
list created/renamed/archived, board created/renamed, and board
membership add/remove. Position-only card moves in the same list,
label changes, and other low-value actions are acknowledged with
HTTP 200 and are not stored. The field-level mapping is in
[`docs/architecture/connectors.md`](../architecture/connectors.md).

