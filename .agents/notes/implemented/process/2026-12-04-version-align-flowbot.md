# Align build version handling with flowbot

## Why

Lynx had a custom `pkg/version` package (`Version` + `runtime/debug`
fallback) and stamped Docker builds from the `VERSION` build-arg. That
diverged from flowbot's root `version` package, `Buildtags` /
`Buildstamp` ldflags, `git describe` + `date` in the Dockerfile, and
public `GET /version`.

## Decision

- Replace `pkg/version` with root `version` (`Buildtags` default
  `v0.0.0`, `Buildstamp` default `undef`), matching flowbot's shape and
  ldflag paths under `github.com/sysatom/lynx/version`.
- Dockerfile stamps
  `-X …Buildstamp=$(date -u …)` and
  `-X …Buildtags=$(git describe --tags --always)`. OCI `VERSION` /
  `BUILD_DATE` / `VCS_REF` args stay labels only.
- Stop excluding `.git` from `.dockerignore` so `git describe` works in
  the image build (flowbot has no such exclude).
- Public `GET /version` returns `{version, buildstamp}`. About and
  `lynx --version` use `Buildtags`. Startup log includes both fields.
- `task build` is a plain `go build` again (source defaults), like
  flowbot. Docker smoke runs `--version` without grepping the tag.

## Gave up

The `dev+<revision>` VCS fallback and `VERSION=` task ldflags. Plain
local builds show the source `Buildtags`; release identity comes from
Docker/`git describe`.

## How we know

`go test ./version ./cmd/lynx ./internal/server`, `go tool task lint`,
`go tool task gosec`, and `bin/lynx --version` after `task build`
reports the source default.
