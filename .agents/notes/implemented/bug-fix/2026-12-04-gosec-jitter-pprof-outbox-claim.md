# Fix gosec G404, G108, G112, and G202 without nosec

## Why

CI gosec failed on four real findings: weak PRNG for connector
jitter, blank-import of `net/http/pprof` onto `DefaultServeMux`,
missing `ReadHeaderTimeout` on the pprof `http.Server`, and SQL
string concatenation when claiming outbox rows. The request was to
fix them, not silence them.

## Decision

- Connector jitter (`firstPollJitter`, `withIntervalJitter`) now draws
  from `crypto/rand` via `rand.Int`. On the rare read error, first-poll
  jitter falls back to 0 and interval jitter keeps the unjittered
  delay — still safe for stampede avoidance, no panic.
- pprof registers on a dedicated `http.ServeMux` (Index/Cmdline/
  Profile/Symbol/Trace) instead of blank-importing onto
  `DefaultServeMux`, and the server sets `ReadHeaderTimeout: 5s`.
- `ClaimOutboxBatch` marks claimed rows with
  `WHERE id = ANY($2)` and a `[]string` bind (pgx stdlib), so the
  query text is a constant.

## Gave up

`#nosec` / gosec exclude-rules for these sites. Homelab-only jitter
does not need crypto strength, but crypto/rand is cheap enough that
keeping the detector clean is better than documenting an exception.

## How we know

`go tool task gosec`, `go tool task lint`, and
`go test ./pkg/connector ./internal/server ./internal/store -count=1`.
