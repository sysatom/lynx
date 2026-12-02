# Developer guide

Break-glass procedures and exporter work that day-to-day panel operation
does not need. Operator-facing ingest, pipelines, and notifications live
in the [user guide](../user-guide/README.md).

- [Exporters](./exporters.md) — writing and running ingest exporter CLIs
- [Break-glass auth reset](./break-glass.md) — recover when TOTP and recovery codes are lost
- [Reverse proxy for GitHub OAuth](./reverse-proxy.md) — expose only the GitHub callback and webhook paths
