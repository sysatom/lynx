# Ingest and tokens

Ingest is the authenticated write path into RawEvent. The panel sign-in
session is separate; exporters and agents use ingest API tokens.

## Issue and revoke tokens

After setup, open **Tokens** to list tokens, create a named token, and
revoke one. The plaintext secret is shown only at creation; copy it then.
A revoked token immediately stops working for ingest and MCP. The
secret is never shown again, and last-used logs only record the token
id.

Give each token a short name and, if helpful, a note (for example a
hostname) so you can tell machines apart. You can edit the name, note,
and source allowlist later; the secret does not change. **Last used**
updates when the token successfully ingests events, at most once a
minute. MCP calls that only use the token for tools do not update it.

An optional source allowlist restricts which RawEvent `source` values
that token may ingest. An empty list allows every source. If any item
in a batch is not allowed, the whole request is rejected with HTTP 403
and nothing is written. Use this when a retired edge node should lose
access without revoking tokens for other sources, or revoke the token
outright.

The bootstrap token from `/app/setup` is one of these tokens.

## Ingest API

```bash
curl -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"events":[{"source":"demo","external_id":"1","type":"demo.ping","title":"hi","payload":{}}]}' \
  http://127.0.0.1:6123/api/v1/ingest/events
```

Each item should have a stable `(source, external_id)` so retries do not
create duplicate facts. `type` should follow
[`<source>.<entity>.<event>`](../architecture/naming.md). Batch size and
body limits come from the `ingest:` section in `lynx.yaml`.

## Exporters

Exporters are separate CLIs under `cmd/exporter/<name>`. They POST to
ingest and do not write the database. Configure them with `LYNX_URL` and
`LYNX_TOKEN` (optional `LYNX_LOG_LEVEL`). Writing and running exporters,
including the Docker events exporter, is documented in
[the developer guide](../developer-guide/exporters.md).

## MCP

If `mcp.enabled` is true in `lynx.yaml`, Streamable HTTP MCP is served
at `POST /mcp`. Auth is an ingest token or a panel session. The server
exposes three tools: `list_events`, `list_pipelines`, and
`trigger_pipeline` (re-run one named enabled pipeline for a stored
RawEvent id; pass `raw_event_id` and the pipeline `name`). An unknown
or disabled pipeline, or a trigger type that does not match the
RawEvent, is a tool error. Natural ingest still runs every matching
enabled pipeline.
