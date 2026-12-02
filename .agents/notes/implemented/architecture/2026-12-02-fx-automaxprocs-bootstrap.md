# Fx and automaxprocs bootstrap

## Decision

Both binaries (`cmd/lynx`, `cmd/exporter/docker`) blank-import `go.uber.org/automaxprocs` so `GOMAXPROCS` follows container CPU quotas, and build their wiring with `go.uber.org/fx`: constructors are providers (`config.Load` via `loadConfig`, `server.New`; `exporter.NewClient` via `newClient`) and blocking work (`App.Listen`, the docker/stdin event loop) runs from `fx.Lifecycle` OnStart hooks, with OnStop performing the existing graceful shutdown. `fx.NopLogger` keeps operator output on the stdlib `log`; graph errors are surfaced via `app.Err()` before `Run`, and runtime failures request `fx.ExitCode(1)` through the `Shutdowner` so exit codes match the previous hand-rolled `main` functions.

## Trade-offs

- Fx adds `dig`/`multierr`/`zap` (transitive) to the module graph for two small binaries; accepted for a uniform lifecycle story as more exporters and server components land.
- Blocking loops run in goroutines owned by OnStart hooks, so a `stopping` flag distinguishes a real listen/run failure (exit 1) from the error returned while OnStop is already shutting down.

## Success

`go build ./cmd/lynx ./cmd/exporter/docker`, `go tool task lint`, and `go tool task test` pass; missing `LYNX_TOKEN` and a bad `-config` still fail fast with exit 1, and SIGINT/SIGTERM stop both binaries gracefully.
