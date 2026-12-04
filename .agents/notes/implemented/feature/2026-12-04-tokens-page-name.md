# Tokens page name

## Why

The page in the primary navigation was labelled Auth, but its controls
only list, create, and revoke ingest API tokens. Calling it Auth made
it sound like the place to manage panel sign-in, password, or TOTP.

## Decision

- Rename the visible page name to Tokens: the primary navigation,
  browser title, page heading, and cross-references from Events,
  Stats, Setup, and the operator guides.
- The heading now says the page manages ingest API tokens for
  exporters and agents.
- Keep the `/app/auth` route, the `AuthPage` component, handler, and
  internal navigation key unchanged. This is a display rename;
  authentication, sessions, TOTP, OAuth, and token APIs are not
  renamed.

## How we know

`go test ./internal/views -run 'Test(Layout|EventsPage_ShowsEmptyState|StatsPage_ShowsEmptyState|AuthPage|SetupPage)'`
and `go tool task lint`.
