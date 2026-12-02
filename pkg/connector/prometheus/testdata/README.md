# Prometheus fixtures

`alerts.json` follows the official Prometheus HTTP API
`GET /api/v1/alerts` envelope (`status` plus `data.alerts`). The sample
alert shape (labels, annotations, state, activeAt, value) matches the
API documentation example. Only `state=firing` is treated as firing;
`pending` is recorded silently. Optional HTTP basic auth is supported
when username/password are set.
