# Built-in polling connectors for vendor APIs

The contract lives in `docs/architecture/connectors.md`; this note
records only why those choices were made and what they cost.

## Why

Homelab services (Miniflux, Transmission, Memos, and a second wave of
eleven more) hold facts Lynx should show as Events, but most expose
only a pull API, not an event feed. The owner supplied the vendor list
with per-vendor endpoints and credentials and asked for the services
to be aligned into Event via API. The design was settled in a
25-question grilling session before code, because the seams
(transport, event semantics, cursor ownership, type taxonomy) each
foreclose different futures and are expensive to reverse across
fifteen vendors.

## Trade-offs chosen

- **Built-in polling over one exporter per vendor.** Fifteen resident
  exporter processes would contradict the centralized `connectors:`
  config and multiply deployment for services the server can already
  reach over the LAN. Docker stays an exporter because it reads a
  host-local socket; that locality, not habit, is the boundary.
- **Polling over webhook-first.** Several vendors have no event
  webhook, so push cannot be the common denominator. GitHub keeps its
  existing webhook as a named exception because it is already built
  and covers events its API polling would not; its ExternalIDs were
  made native so the exception does not foreclose a future poll.
- **Discrete facts and transitions over snapshot diffing.** Diffing
  needs a snapshot store and floods the timeline with field churn.
  The cost is real: a torrent that starts and finishes between polls
  reports `added` but no `completed`, because no edge was observed.
  We accept that rather than fabricate transitions.
- **Silent baseline over replaying history.** A new install should
  not ingest years of bookmarks and transactions. Operators who want
  history opt in per connector with `backfill`, accepting the load.
- **Raw payloads over a universal schema.** Fifteen vendors' fields
  do not share semantics; a forced common shape would lose the
  original record and still not be queried uniformly. Connectors
  render titles instead of making the Catalog guess field names.
- **Three-segment types with legacy migration over compatibility.**
  Pre-1.0, renaming `docker.container`/`github.*` costs less than
  carrying two taxonomies; stored Pipeline definitions referencing
  old types must be renamed by hand.
- **Eleven vendors deferred behind a research gate.** Their API
  shapes (scopes, cursors, even whether an official API exists) were
  not verified; inventing event lists from memory would have baked
  guesses into type names that are painful to rename later.

## How we know

- Per-vendor `httptest` + `testdata` tests cover baseline silence,
  cursor advance and convergence, backfill windows, transition
  detection, and the Transmission session handshake; Runner tests
  cover write-then-advance, failure recording on load/poll/write/save
  errors, and credential redaction in stored errors.
- BDD specs run every polling connector and the GitHub webhook
  against the real stack (PostgreSQL + Redis) through to a projected
  Event, with a duplicate poll or redelivery producing no second
  Event. Miniflux still uses the shared `minifluxtest` fake; the
  other pollers use `tests/specs/fakes`. See
  `2026-12-03-connector-bdd-coverage.md`.
- `go tool task lint`, `go tool task test`, and
  `go tool task test:specs` pass with the local module cache.
