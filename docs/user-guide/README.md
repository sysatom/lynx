# User guide

Operator-facing guides for running Lynx and using the panel. Architecture,
config templates, and local development live in the other documentation tiers.

## Contents

- [Getting started](./getting-started.md) — Run Lynx, complete setup, and sign in
- [Events](./events.md) — The Events list, filters, and unread badges
- [Pipelines](./pipelines.md) — Event-triggered `notify`, `http_request`, and logic steps
- [Notifications](./notifications.md) — Delivery channels and in-app notices
- [Ingest and tokens](./ingest.md) — Ingest API, inbound webhooks, exporters, the Tokens page, and MCP
- [Audit](./audit.md) — Security audit log for sign-in, tokens, pipelines, and channels
- [Connectors](./connectors.md) — Built-in pollers and the GitHub webhook exception
- [Operations](./operations.md) — Retention, stream trim, pool caps, pprof, and graceful shutdown

## Related docs

- Runtime config template: [`docs/reference/config.yaml`](../reference/config.yaml)
- Exporters: [`docs/developer-guide/exporters.md`](../developer-guide/exporters.md)
- Break-glass auth reset: [`docs/developer-guide/break-glass.md`](../developer-guide/break-glass.md)
- GitHub OAuth reverse proxy: [`docs/developer-guide/reverse-proxy.md`](../developer-guide/reverse-proxy.md)
- Domain terms: [`docs/architecture/naming.md`](../architecture/naming.md)
