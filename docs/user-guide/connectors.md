# Connectors

Built-in connectors run inside the Lynx server and turn vendor APIs into
RawEvents. They are not [exporters](./ingest.md). Except for GitHub, they
poll; they do not receive webhooks.

Enable a connector under `connectors:` in `lynx.yaml`. Credentials may
use `${VAR}` expansion so secrets stay out of the file. Each polling
connector has an `endpoint` plus `interval` and optional `backfill`. An
empty interval uses that connector's default (floored at 30s). An empty
backfill means the first poll only establishes a silent baseline; it
does not replay history unless you set a backfill window.

Polling connectors in the current tree: Miniflux, Transmission, Memos,
Gitea, Shiori, Karakeep, Kanboard, Firefly III, Drone, Trilium, NocoDB,
Uptime Kuma, NetAlertX, and Wakapi. Field-level mappings, auth, and
caveats (Uptime Kuma reads a published status page; NetAlertX must
target its API port, not the web UI) are in
[`docs/architecture/connectors.md`](../architecture/connectors.md).

## GitHub

GitHub is the webhook exception: OAuth plus inbound webhooks, no
polling. Enable `connectors.github` and, if the callback or webhook must
leave the LAN, put a TLS reverse proxy in front of only the paths listed
in [`docs/developer-guide/reverse-proxy.md`](../developer-guide/reverse-proxy.md).

The OAuth page (and `GET /api/v1/oauth/github`) shows whether integration
is enabled, whether an account is linked, and the GitHub login. After
you connect, Lynx seals the access token and uses it only to call
GitHub's user API (`read:user`) so the panel can show that identity.
The token is never displayed or logged. Panel sign-in stays password
and TOTP. Repository events still come from webhooks, not from polling
with that token.
