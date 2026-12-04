# Version stamp on builds, and race CI

## Why

`pkg/version` and the Docker `VERSION` build-arg already existed, but local
`task build` did not stamp a release, `lynx --version` was unavailable, and
the image smoke test never checked that the tag actually landed in the
binary. CI also ran unit tests without the race detector.

## Decision

- `task build` always passes
  `-ldflags=-X=github.com/sysatom/lynx/pkg/version.Version={{.VERSION}}`.
  Release callers set `VERSION=vX.Y.Z`; ordinary builds leave it empty and
  keep the existing `dev+<revision>` fallback.
- Root cobra command sets `Version: version.String()`, so operators and
  smoke tests can read the stamp with `lynx --version`.
- Docker publish smoke runs `--version` and greps for the pushed tag
  (`github.ref_name`), in addition to the existing binary/assets checks.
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

`go test ./cmd/lynx ./pkg/version`, `VERSION=v0.0.0 go tool task build`
then `bin/lynx --version` contains `v0.0.0`, `go tool task lint`
(including actionlint), and `go tool task test:race` under WSL
(468 tests, pass).
