# Fixes from the two-axis review of the connector completion

The contract lives in `docs/architecture/connectors.md`; this note
records only why those choices were made and what they cost. It
follows the Standards/Spec review of
`../architecture/2026-12-02-second-wave-connectors.md` and
`../testing/2026-12-02-connector-testdata-real-structures.md`.

## Why

The review found that several connectors looked complete but
violated the contract in ways the happy-path tests could not see:
event names that were not past tense, edges fabricated for states
that were only ever observed (never transitioned into), a silent
baseline that a second poll could break, backfill settings two
connectors silently ignored, payloads that dropped the vendor's
raw record, and client parsing that accepted shapes no document
describes.

## Trade-offs chosen

- **Renamed `uptimekuma.monitor.down/up` to `went_down/recovered`.**
  Pre-1.0 there are no compatibility shims, and the naming doc
  requires a past-tense event segment; stored Pipeline definitions
  referencing the old names must be renamed by hand, the same cost
  accepted for the earlier Docker/GitHub renames.
- **No fabricated edges, with an opt-in backfill report.**
  Transition connectors now emit only observed transitions
  (`PollTransitions` passes `prev`/`known` so a first sighting
  cannot edge). Operators who want current state at install time
  get it through `backfill`, which reports recent creations,
  currently down monitors, and currently present devices once.
  The shared `PollTransitions` helper in `pkg/connector/stream.go`
  replaces the three hand-copied transition Poll scaffolds; this
  is the framework-seam change the connectors doc anticipates
  ("if one is needed, the framework seam is wrong and gets fixed
  first"), not new surface for its own sake.
- **Strict parsing over speculative fallbacks.** NetAlertX reads
  only the documented `{success, devices}` envelope and `devMAC` /
  `devStatus` / `devLastConnection` fields; NocoDB only the
  documented `Id` / `Title` / `CreatedAt`. Kanboard's
  string-or-number parsing stays: old and current Kanboard
  documents genuinely differ there. The cost is that a vendor
  variant outside the documents now fails the poll loudly instead
  of being silently absorbed.
- **NocoDB baseline pages the whole table, newest first**
  (`sort=-CreatedAt`), so the silent baseline holds for tables
  larger than one page. The cost is a full table scan per poll on
  the one configured table, which the operator opted into by
  configuring that table.

## How we know

- New per-vendor tests cover backfill windows for every record and
  transition connector, same-timestamp convergence for the time
  watermark vendors, first-seen-state silence for Uptime Kuma and
  NetAlertX, and Wakapi payloads retaining the raw day record
  (`categories`/`languages` present); `pkg/connector` tests cover
  `PollTransitions` edge semantics and nil-`fetchSince` reuse.
- `go tool task lint`, `go tool task test`, and
  `go tool task build` pass.
