# Wire `task check` into CI

## Why

`go tool task check` was documented as a local-only gate. CI already
ran lint, unit tests, race, and specs as separate jobs, but it did
not assert templ/Ent generate-sync or cross-vet exporter CLIs, so a
PR could pass CI while `task check` failed locally.

## Decision

The Build workflow `check` job is the official gate and runs
`go tool task check COUNT=10`. That covers generate-sync, exporter
vet, lint (including oxlint), race, and Docker-backed specs, in the
same order as a local `check`. COUNT=10 preserves the previous race
job's repeat count; local `check` still defaults to 1.

The standalone lint, test, race, and bdd jobs were removed as
redundant with `check` (unit tests are included in `test:race`).
`build` (`task build:all`) and `secure` (gosec, govulncheck) stay as
separate jobs. Docker image publish and exporter packaging workflows
are unchanged.

## Gave up

Keeping `test:specs:ci` (JUnit XML). The report was never uploaded,
and the official gate uses `test:specs` like a local `check`.
