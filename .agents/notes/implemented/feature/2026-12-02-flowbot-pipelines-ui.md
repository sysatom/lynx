# Pipelines UI: port flowbot's pipelines pages to the lean definition

## Why

`/app/pipelines` was a read-only table (name, enabled, trigger type, step
count) whose only management path was `POST /api/v1/pipelines` by hand.
flowbot already solved this UI: a list with run counters and lifecycle
actions, a visual editor with trigger/steps zones and a code view, and a
run-history page. None of that had been ported to Lynx — the page existed,
the UI did not.

## Decision

- Port the three flowbot surfaces, adapted to Lynx's lean definition
  (`Definition{Name, Enabled, Trigger{Type}, Steps[{Name, Action, Config}]}`,
  actions closed to `notify` / `http_request`):
  - List (`PipelinesPage` in new `internal/views/pipelines.templ`): total /
    successful / failed run stat cards, a native `<dialog>` create flow
    (name only, then into the editor), and a table with status badge,
    trigger, steps, run counts, last run, and Edit / Runs / Pause-Resume /
    Delete actions.
  - Editor (`PipelineEditorPage` at `/app/pipelines/:name`): sticky header
    with enabled badge, Save, Run history, Download / Import JSON, and a
    Visual/Code toggle. Visual mode is a dashed trigger zone (single
    RawEvent type, empty = all types, plus the enabled toggle) above a
    vertical steps zone with insert points between steps and per-step
    cards (name, action select, typed notify/http_request fields, raw
    config JSON under Advanced, move/duplicate/delete). Each step lives in
    a wrapper with its flow connector (vertical line, `+ Add step` insert
    point, down arrow showing execution order, hidden for the first step),
    and add/duplicate/move operate on the wrapper, so steps added in the
    browser keep the same spacing and arrows between cards instead of
    stacking directly on each other. Code mode edits
    the whole definition JSON; saving there reloads into visual mode.
  - Runs (`PipelineRunsPage` at `/app/pipelines/:name/runs`): total /
    successful / failed counters and the recorded runs with status badge,
    timestamp, and error text.
- Back the pages with real store queries (all in `internal/store`):
  `ListPipelineRuns`, `PipelineRunSummaries` (per-pipeline + total, newest
  first so the first row per pipeline is its last run), and
  `DeletePipeline`. New session+CSRF API routes:
  `POST /api/v1/pipelines/:name/enabled` and
  `DELETE /api/v1/pipelines/:name`. `POST /api/v1/pipelines` now rejects
  step actions outside the closed set instead of storing a definition the
  runner can only fail at runtime.
- Review follow-ups hardened the port: the editor header is actually
  sticky (`position: sticky` below the site header); run history uses
  the same cursor pagination as Events (`ListPipelineRuns` takes a
  `(created_at, id)` cursor, `GET /app/pipelines/:name/runs/rows`);
  creation goes through `POST /api/v1/pipelines/create`, which returns
  409 when the name exists instead of silently overwriting that
  pipeline's trigger and steps (the editor's save still upserts its own
  definition); and run status is a typed `pipeline.RunStatus` (`ok` /
  `failed`) shared by the engine, store, and views rather than bare
  strings compared in three places. Step configs that fail to decode in
  the editor now surface as errors instead of silently emptying fields.
  Advanced config JSON follows last-edit-wins: editing any visual field
  marks the visual side current, editing the raw JSON (including via
  variable insertion) marks Advanced current, and only the current side
  is serialized on save.
- Editor JavaScript is vanilla `public/js/pipelines.js` (no Alpine, no CDN,
  matching the local design system). Visual saves start from each step's
  original config JSON and overlay the typed fields, so unknown config
  keys are not dropped; step templates reference the engine's template
  data (`{{ .title }}`, `{{ .payload.field }}`, ...).
- Preset variables are insertable, not just documented: every field the
  engine actually renders (notify title/body, http_request URL/body, and
  each step's Advanced config JSON) carries a `{{ }}` button that opens a
  variable picker dialog (ported from flowbot's variable picker). The
  picker lists Event variables (`{{ .title }}`, `{{ .type }}`,
  `{{ .source }}`, `{{ .raw_event.* }}`) and `{{ .payload.field }}`, has a
  text filter, and a custom payload-path entry that inserts
  `{{ .payload.<path> }}` for dotted paths. Insertion replaces the current
  selection in the originating field, restores focus there, and selects
  the `field` placeholder of `{{ .payload.field }}` so it can be renamed
  in place. Headers deliberately get no button: the engine renders URL
  and body for http_request, but sends headers verbatim.

## Gave up

- flowbot's draft/published lifecycle, version history with diff compare,
  blueprints, and rename: Lynx definitions have no status/version columns
  and `SavePipeline` upserts by name, so these would be UI over data that
  does not exist. Likewise cron/webhook/manual triggers and the
  capability/operation catalog: Lynx triggers are a single RawEvent type.
- Live run dashboard (SSE), per-step run detail, waterfall, retry, and
  stats charts: Lynx records one `pipeline_runs` row per run (status +
  error, inserted at completion), with no step runs and no start time, so
  there is nothing truthful to stream, expand, or chart. The runs page
  shows exactly what is recorded.
- flowbot's 95 KB Alpine editor (`pipeline-editor.js`): reimplemented as
  ~430 lines of vanilla JS against server-rendered step cards, keeping the
  page usable with the same local-assets-only rule as the rest of the UI.

## How we know

- `internal/views/pages_test.go` renders the list (stats, editor/runs
  links, pause/delete actions, last-run failure badge), the editor
  (trigger field, enabled toggle, both step kinds, code view, step
  template, last-edit-wins markers), and run history (summary, run error,
  load-more cursor URL) and asserts the markup. A placeholder BDD spec
  that only logged and skipped was removed: Docker end-to-end coverage
  for this UI is not implemented yet, and the view/engine tests are the
  executable coverage.
- Templates regenerated offline with templ v0.3.1118 from the local module
  cache (`GOPROXY=file://.../cache/download`, `GOMODCACHE` on the local
  cache, `GOFLAGS=-mod=readonly`).
- The three pages were rendered with sample data and visually checked in a
  browser (dark scheme): list stats/table, the create dialog opening and
  focusing its name field, the editor's trigger zone and both step kinds,
  and run history with a failed run's error. A Node smoke asserts every
  inline handler named in the templates exists on `window` in
  `pipelines.js`.
- `go tool task lint`, `go tool task test` (33 tests, 1 Docker BDD spec
  skipped), and `go tool task build` pass.
- Every preset the picker offers is proven against the engine:
  `pkg/pipeline/engine_test.go` runs a notify step whose title/body use
  all Event presets, `{{ .raw_event.OccurredAt }}`, and nested payload
  paths, and asserts the rendered output. In the browser, clicking a
  field's `{{ }}` button opened the picker, choosing `{{ .title }}`
  appended it at the cursor (`Alert: {{ .title }}`), and the custom path
  `nested.count` inserted `{{ .payload.nested.count }}` into the body
  field; the picker dialog closed and focus returned to the field each
  time. The step connectors were
  measured in the browser at an 84px card-to-card gap with the line,
  insert button, and arrow visible, and adding a step via the trailing
  connector produced a new wrapper with its own connector and arrow.
