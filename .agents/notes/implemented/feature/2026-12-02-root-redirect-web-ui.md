# Root path redirects to the web UI

## Why

Opening the bare origin (`http://host:port/`) hit no route and returned
404, although the operator intent is always the panel. The UI lived only
under `/app`, which had to be known in advance (README, bookmarks).

## Decision

`GET /` redirects (303) to `/app/` via `handleRoot`. The existing chain
does the rest: `/app/` requires a session in HTML mode, so signed-in
operators land on `/app/events` and everyone else on `/app/login` (and
from there to `/app/setup` only while no owner exists). No new landing
page and no session logic at the root.

## Gave up

- Serving the events page directly at `/`: it would duplicate the SSR
  route surface and break the `/app/...` vs `/api/v1/...` split in
  `docs/architecture/naming.md`. A redirect keeps one home per surface.

## How we know

- `routes_test.go` asserts `GET /` is 303 with `Location: /app/` using a
  bare Fiber app (no store/Redis needed).
- `go tool task lint` and `go test ./internal/server/...` pass.
