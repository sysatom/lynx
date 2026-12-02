# GitHub OAuth unlink (2026-12-03)

GitHub OAuth could link an account and read back public identity, but
there was no way to clear the sealed token from Lynx.

## Decision

`DELETE /api/v1/oauth/github` requires a panel session and CSRF, like
token revocation and other destructive Auth routes. The OAuth page
adds an Unlink button next to Reconnect; it asks for `window.confirm`
confirmation, then calls that API and reloads.

Unlink deletes the `oauth_connections` row for `github`, which removes
the sealed access and refresh tokens and the stored identity metadata.
The page then shows the unlinked state. Panel sign-in stays password
and TOTP. Scope stays `read:user`. GitHub is not turned into a poller.

If no local connection exists, the API returns 404 (`github connection
not found`), the same style as revoking a missing API token. It is not
idempotent success.

## Remote revocation

When the row can be unsealed and `connectors.github` has both
`client_id` and `client_secret`, Lynx best-effort calls GitHub's OAuth
app API `DELETE /applications/{client_id}/grant` (Basic auth with the
app credentials, access token in the JSON body). That endpoint does
not need extra user scopes. A 204 or 404 from GitHub is treated as
success (already revoked). If the call fails, or the token cannot be
unsealed, or app credentials are missing, unlink still deletes the
local row so the operator is not stuck with a sealed token. The
failure is logged without the token.

## How we know

View tests assert the linked page has Unlink (and confirm hook) and
that the unlinked and disabled pages do not. `revokeGitHubAppAuthorization`
is tested against a fake GitHub endpoint, including 204, 404, and that
error text does not contain the token. `go test ./internal/server
./internal/views ./pkg/pipeline` and `go tool task lint` pass.
