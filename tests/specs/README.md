# BDD specs

Cross-boundary acceptance tests (ingest → Event, login/TOTP, pipeline actions) live here.

## Running

```bash
# Always green without Docker: specs Skip unless LYNX_BDD=1
go test ./tests/specs/...

# Integration / full BDD (requires Docker + stack):
LYNX_BDD=1 go test ./tests/specs/...
```

Until full Ginkgo suites land, this package uses stdlib `testing` with `t.Skip` unless `LYNX_BDD=1`. Placeholder `TestIngest_ProjectsEvent_Behavior` documents the ingest → Event behavior to flesh out with Docker.

Without Docker: run unit tests via `go tool task test` (or package-scoped `go test`). Do not claim BDD passed if skipped.
