# Version stamp on builds, and race CI

## Why

`lynx --version` was unavailable for smoke checks, and CI also ran unit
tests without the race detector. (Build identity itself was later
aligned to flowbot in `2026-12-04-version-align-flowbot.md`.)

## Decision

- Root cobra command sets `Version: version.Buildtags`, so operators and
  smoke tests can read the stamp with `lynx --version`.
- Docker publish smoke runs `--help` and `--version` in addition to the
  existing binary/assets checks.
- New `test:race` task (`CGO_ENABLED=1 go test -race`) and a `race`
  job in `.github/workflows/build.yml` with `COUNT=10` (each test runs
  ten times under the race detector). Local default stays `-count=1`.
  Kept as a separate job so the plain `test` job stays CGO-free and
  fast; BDD specs stay without `-race`. Local Windows without a C
  compiler cannot run this task; CI ubuntu runners can.

## Gave up

Flowbot-style race sharding and a separate nightly deep scan. Lynx is
smaller; one `race` job at `-count=10` is enough until wall time
forces shards.

## How we know

`go tool task lint` (including actionlint), and `go tool task test:race`
under WSL (468 tests, pass).
