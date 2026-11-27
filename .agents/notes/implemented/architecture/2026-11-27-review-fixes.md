# Review fixes (standards + spec alignment)

## Decision

Closed the review gaps from the post-M1 audit: sonic everywhere for Marshal/Unmarshal, transactional PG outbox + Watermill Redis streams + pipeline DLQ, CSRF and login lockouts, Host/proxy wiring, templ+HTMX cursor lists, Docker Engine events exporter, MCP bearer auth with `trigger_pipeline`, and ingest icon override.

## Trade-offs

- Ent generate still needs Go 1.26.x when tooling fails on 1.27 (`task ent` notes this).
- MCP remains a thin JSON-RPC surface, not a full MCP SDK server.
- BDD specs skip unless `LYNX_BDD=1`.

## Success

`go test ./...` and `go tool task lint` pass; ingest batch shares one Ent TX with outbox rows.
