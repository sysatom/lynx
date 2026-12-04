# OAuth page becomes the Apps catalog

## Why

GitHub OAuth, ingest tokens, built-in connectors, and exporters were
managed in disconnected places: the OAuth page showed only GitHub,
tokens had their own page, the 22 polling connectors had no UI at
all (their persisted poll state in `connector_states` was invisible),
and exporters existed only as ingest traffic. Operators had no
single place to see what is connected and what is failing.

## Decision

- `/app/oauth` is replaced by `/app/apps` ("Apps" in the navigation,
  which also drops the separate Tokens entry). The page borrows the
  app-store layout — connected count, search, category filters,
  two-column icon cards in Connected / Available sections — rendered
  in the existing local design system and themes.
- The catalog is read-only plus the actions that already existed.
  Connectors are still configured only in `lynx.yaml`: an app that
  is not enabled gets a Setup dialog with a paste-ready config block
  (credentials as `${VAR}` placeholders), never a write to the file.
  Enabled connectors show their factual state from
  `connector_states` (Error when `last_error` is set, Starting before
  the first success, otherwise Last success), link to their filtered
  Events view, and keep a Configure action that reopens the same
  snippet (disconnect is still a yaml edit + restart). No start/stop,
  test, poll-now, or in-app disconnect API.
- Exporters are registered implicitly: a card appears only for a
  source present in `ingest_heartbeats`, and a source naming a
  catalog app folds into that app's card instead of duplicating.
  Ingest tokens stay on their own page, reached from a banner card
  on Apps; the Tokens page keeps its route but leaves the navigation.
- Display metadata (name, category, one-line description, setup
  snippet) is one static catalog in `internal/server/apps.go`,
  mirroring `docs/reference/config.yaml`. A test reflects over
  `ConnectorsConfig` and fails when a connector lacks an entry, so
  adding a connector now also means adding its Apps entry.

## Gave up

- Editing connector configuration, credentials, or enablement from
  the browser. That would need a second configuration store beside
  `lynx.yaml`, secret handling for stored credentials, and connector
  hot reload; the file stays the single source of truth pre-1.0.
- An explicit exporter registry (registration API or table). Process
  liveness later moved to push heartbeats and `last_alive_at` (see
  `2026-12-04-exporter-process-liveness.md`); this note's earlier
  "no stale threshold" choice is superseded for exporter cards.
- A compatibility redirect from `/app/oauth`; per the pre-1.0
  stance the route is removed, not shimmed. The OAuth API paths
  under `/api/v1/oauth/github` are unchanged.

## How we know

- `go test ./internal/views ./internal/server` covers the Apps page
  (GitHub setup/connect/linked states without ever rendering a
  token), the token banner and catalog cards, catalog coverage of
  every `ConnectorsConfig` key, and status classification
  (Error/Starting/Last success, exporter dedupe by source).
- `go tool task lint` and `go tool task test` pass.

## Follow-up (2026-12-04)

Apps catalog density and scanability: Search sits on the title row
to the left of the global connected count; Connected/Available counts
follow the active search and category filter; timestamps are quieter
than the description; catalog tiles use a low-saturation brand field
and glyph (Simple Icons hex where the mark already comes from that
set; a published product color behind Lynx's custom silhouette
otherwise). Event-list source icons stay monochrome ink. Near-black
brands use theme ink so the glyph stays visible in dark mode.
