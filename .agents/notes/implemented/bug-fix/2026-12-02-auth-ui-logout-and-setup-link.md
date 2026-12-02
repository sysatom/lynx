# Auth UI: Log out button, and Setup hidden once the owner exists

## Why

Two dead ends in the panel: after sign-in there was no way to log out from
the web UI (the `POST /api/v1/logout` endpoint existed but nothing called
it), and the login page always showed "First-time setup", even after the
owner account had been created — sending operators back into a flow that
can only fail with "already set up".

## Decision

- `Layout` takes an explicit `authenticated` flag instead of guessing from
  the CSRF token. Authenticated pages show the panel navigation plus a
  "Log out" button and load `app.js` from the layout (so `lynxLogout` is
  available on every panel page, not just login/setup); anonymous pages
  (login, setup) render no top nav bar at all — just the card — because a
  brand-only bar still read as navigation and every link on it would only
  bounce back to login. `lynxLogout` posts to the existing session+CSRF
  logout endpoint and lands on `/app/login` either way.
- `LoginPage` takes `setupAvailable`; `handleLoginPage` sets it from
  `store.GetUser` (no user yet), so the setup link disappears once the
  owner exists. `handleSetupPage` mirrors it: with an owner present it
  redirects to `/app/login` instead of rendering the create form.

## Gave up

- Deriving "logged in" from a non-empty CSRF token in the layout. It works
  today, but an explicit flag survives CSRF wiring changes and reads as
  intent at every call site.

## How we know

- `pages_test.go` renders both states: login shows the setup link only
  before setup, and the layout emits "Log out" / `lynxLogout` only when
  authenticated.
- `go tool task lint` and `go test ./internal/views/... ./internal/server/...`
  pass; a Node smoke of `lynxLogout` verifies the endpoint, CSRF header,
  and redirect.
