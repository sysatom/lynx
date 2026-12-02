# Connectors

Built-in connectors poll vendor APIs on the LAN and turn what they find
into RawEvents. They run inside the Lynx server process; they are not
Exporters (external CLIs that POST ingest) and, except for GitHub, they
do not receive webhooks.

## Layout

```
pkg/connector/                  framework only; must not import vendor packages
  connector.go                  Connector, Result, State, StateStore, EventWriter
  runner.go                     scheduling, backoff, cursor advancement
  http.go                       thin shared resty client + HTTPError
  cursor.go, time.go            shared cursor codec and RFC 3339 parsing
  sanitize.go                   credential redaction for logged/stored errors
  miniflux/                     prototype: record stream
    minifluxtest/               fake Miniflux server shared by unit tests and BDD
  transmission/                 prototype: state transitions
  memos/                        prototype: token REST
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

A torrent first seen already complete (at baseline or later) emits
only `torrent.added`: no completion edge was observed, so none is
fabricated.

Legacy two-segment types migrated with this scheme (pre-1.0, no
compatibility shims; stored Pipeline definitions referencing old types
must be renamed):

- `docker.container` -> `docker.container.created|started|died|oom_killed`;
  Docker actions outside this finite set are not ingested. Severity:
  `died` warning, `oom_killed` error.
- `github.issue` -> `github.issue.opened|closed|reopened` from the
  webhook `action`; other issue actions are acknowledged, not
  ingested. ExternalID `issue:<issue.id>:<action>`.
- `github.push` -> `github.repo.pushed`, ExternalID
  `push:<repository.id>:<after>`.
- Webhook deliveries of any other event type (for example `ping`) are
  acknowledged with 204 and not ingested.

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

GitHub lives under `connectors.github` but is the exception that
proves the rule: OAuth + webhook, no polling, assembled nowhere in
`buildConnectors`. Its webhook keeps writing RawEvents directly, with
the native ExternalIDs above so a future GitHub poll would dedupe
against webhook deliveries.

## Second-wave connectors

Package slots are reserved in planning only; empty Go packages are not
created. Each vendor below starts implementation only after its
official API documentation has been checked for endpoint, auth,
stable native ID, timestamp field, and pagination/incremental
mechanism, and the result is written into that vendor's mapping before
code. Guessing a type list from memory is not acceptable.

| Vendor | Archetype | Notes to verify |
|--------|-----------|-----------------|
| gitea | record stream | which repos; issues/PRs via which endpoint |
| shiori | record stream | login session; bookmark list ordering |
| karakeep | record stream | bookmark list cursor |
| kanboard | record stream | project scope; JSON-RPC task queries |
| fireflyiii | record stream | transaction list pagination |
| drone | record stream + transition | repo scope; build status edges |
| trilium | record stream | ETAPI note listing and timestamps |
| nocodb | record stream | operator-configured base/table scope |
| uptimekuma | state transition | no complete official API; verify mechanism before committing |
| netalertx | state transition | device presence source and IDs |
| wakapi | derived | heartbeats are not events; daily-summary edge is the candidate |

## Testing

Per testing policy: table-driven unit tests per vendor against
`testdata/*.json` response samples served by `httptest` (auth headers,
session handshake, cursor advance, backfill windows, same-timestamp
convergence); Runner behavior tests with a fake connector (cursor
advances only after a successful write, any failure is recorded and
leaves the cursor untouched, stored errors are sanitized); one BDD
spec in `tests/specs` drives the shared `minifluxtest` fake through
`PollConnectors` to a projected Event.
