# govulncheck: bump Go 1.27.5 and x/net

## Why

CI `secure` failed with govulncheck annotations on HTTP/2 call stacks
(`ServeConn`, `GracefulShutdown`, `NetHTTPClientConn.RoundTrip`, …). They
map to GO-2026-7052 (and related Dec 2026 stdlib / x/net findings): fixed
in Go 1.27.5 and `golang.org/x/net` ≥ v0.64.0. The tree was on 1.27.4 /
x/net v0.62.0.

## Decision

- Raise the toolchain pin to Go 1.27.5 (`go.mod`, Actions, Dockerfile,
  `AGENTS.md`).
- Bump `golang.org/x/net` to v0.65.0 (cached fix line; ≥ v0.64.0).

No application-code changes: the reachable symbols are stdlib / x/net
HTTP machinery used by pprof, Fiber, OAuth clients, and test fakes.

## Gave up

Pinning exactly v0.64.0. Local module cache already had v0.65.0; same
fix floor.

## How we know

`go tool task secure` (govulncheck) reports no vulnerabilities on
Go 1.27.5 with x/net v0.65.0.
