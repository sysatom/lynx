# BDD coverage for pipeline set, condition, and stop

## Why

The pipeline closed action set includes `set`, `condition`, and `stop`
alongside `notify` and `http_request`. Package unit tests already pinned
the engine semantics. Acceptance specs in `tests/specs` only drove the
two delivery actions.

## Decision

Add Ginkgo specs that save real pipeline definitions through
`POST /api/v1/pipelines`, ingest matching RawEvents, and assert on
in-app notifications, run-history status (`Success` / `Stopped` /
`Failed`), and whether the pipeline name appears on the DLQ page.

- `set` writes `{{ .vars.<name> }}` for a later notify step. Reserved
  names (`raw_event`, `payload`, `type`, `source`, `title`, `vars`) and
  names that do not match `[A-Za-z_][A-Za-z0-9_]*` are rejected at
  save time.
- `condition` continues when `when` yields a recognizable boolean;
  default `on_false` is `stop` (run status `stopped`, not published to
  the DLQ); `fail` fails the run and is published to the DLQ;
  `skip_next` skips the following step; `goto` jumps forward only
  (backward targets are rejected at save). A non-boolean `when` fails
  the run.
- `stop` ends the run as `stopped` without later steps or a DLQ entry.

Product behavior is unchanged; the specs follow the existing
`pkg/pipeline` unit-test conventions.

The specs README already listed the Miniflux connector row. This change
adds the three new pipeline action rows next to `notify` and
`http_request`.

## How we know

`go test -tags integration -c ./tests/specs` compiles the package.
Full `go tool task test:specs` needs Docker for the ephemeral
Postgres/Redis stack.
