# n8n fixtures

`executions.json` follows the n8n public API `GET /api/v1/executions`
envelope (`data` plus `nextCursor`) and the Execution item fields
documented there (id, finished, mode, status, startedAt, stoppedAt,
workflowId). Auth is the `X-N8N-API-KEY` header. IDs and workflow
references are fictional. Terminal statuses used by the connector are
`success`, `error`, `crashed`, and `canceled`.
