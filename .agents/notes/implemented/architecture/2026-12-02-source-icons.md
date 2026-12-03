# Source-resolved event icons

Date: 2026-12-02

`raw_events` and `events` both stored an `icon` column. Projection preferred
the RawEvent value, otherwise the per-type catalog icon. That let three
copies drift (ingest payload, catalog entry, Event row) and put a display
concern in the fact store.

## Decision

- Neither table stores `icon`.
- `events.icon` is **renamed** to `events.source`. This is a column
  rename, not a new `source` column beside `icon`. The Event table did
  not previously have `source`; the renamed column is then filled with
  the real ingest source, projected 1:1 from `RawEvent.Source`.
- Display icons live as constants in `pkg/event`, keyed by source
  (connector/exporter names such as `docker`, `github`, `miniflux`).
  `IconForSource` resolves them at read time and they are not stored.
  Unknown non-empty sources use the source string itself; an empty
  source falls back to `event`.
- Catalog entries no longer carry an icon. Catalog remains type → title
  template and severity.
- Ingest no longer accepts `icon`. Pipeline templates expose
  `{{ .icon }}` as the resolved value (replacing `{{ .raw_event.Icon }}`).

## Existing databases

`store.Open` runs `migrateStoredIconsToSource` before Ent `Schema.Create`.

If the `events` table already exists and still has `icon` but no
`source`, the migration runs `ALTER TABLE events RENAME COLUMN icon TO
source`. The renamed values are old icon labels (for example `ping`),
not sources, so they are then overwritten from `raw_events.source`.
Rows with no matching RawEvent (or an empty source there) fall back to
the first segment of `type` (`demo.ping` → `demo`). Old icon strings
are not kept in `source`. `raw_events.icon` is dropped; that table
already has `source`.

If a database was left mid-way by an earlier add-column-then-drop
attempt (both `source` and `icon` present), `source` is kept, values are
re-backfilled the same way, and the leftover `icon` column is dropped.

Fresh installs have no `events` table yet and skip this step; Ent
creates the current shape (`source`, no `icon`).

## Web UI

The Events list (Source column), Event detail (Source field; the former
standalone Icon row is merged into it), and Stats (By source breakdown and
the details Source column) render a 16px monochrome SVG next to the
source name. `IconForSource` is the stable key; `IconAssetPath` points at
`/static/img/sources/<key>.svg`. The graphic is painted with `currentColor`
via a CSS mask so it follows the light and dark ink tokens. Unknown and
empty sources use the generic `event` mark; the source name remains visible
(empty source shows the fallback label `event`).

## Verification

- `go test ./pkg/event ./pkg/pipeline ./pkg/connector ./internal/views ./internal/server ./internal/store`
- `go tool task lint`
