# GitHub OAuth token is readable for linked-account identity

## Why

The GitHub callback sealed the access (and refresh) token into
`oauth_connections`, but the store only had `UpsertOAuth`. Nothing
read the row back, meta was always `{}`, and the OAuth page only
showed whether `connectors.github` was enabled. The sealed token was
never used. OAuth is scoped to `read:user` because webhooks already
deliver repo events; a GitHub poller is not planned.

## Decision

Add `GetOAuth` and `UpdateOAuthMeta`. After a successful link, and
again when the OAuth page or `GET /api/v1/oauth/github` is loaded,
Lynx unseals the access token and calls `GET /user` to store and
display the public identity (`login`, `id`, `name`, `html_url`). If
the live call fails, the page still shows the last stored identity
when it has one, plus a fixed error string. Tokens, sealed blobs, and
Authorization headers are not logged and are not returned to the
panel or the status API.

The panel sign-in stays password and TOTP. Reconnect overwrites the
stored tokens via the existing start/callback flow. A GitHub poller
was not added. Unlink was added later in
`2026-12-03-github-oauth-unlink.md`.

## Gave up

Using the token to fetch issues, releases, or repositories into
RawEvents. That would need a `repo` scope and would look like
on-demand polling, which this project explicitly does not do for
GitHub. Webhook ingest is unchanged.

## How we know

`TestFetchGitHubUser_*` covers a successful identity read, non-200
responses, and that extra JSON fields such as token names are not
copied into meta. View tests render a linked login and a profile
link, and assert the HTML does not contain token material. Existing
webhook mapping tests still pass.
