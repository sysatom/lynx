# Flowbot fixtures

These envelopes follow Flowbot's automate JSON API as implemented in
`internal/modules/automate` of the Flowbot repo (not imported by Lynx):

- `GET /service/automate/pipeline/list` → `{status:"ok", data:{pipelines:[{name,...}]}}`
- `GET /service/automate/pipeline/runs/:name` → `{status:"ok", data:{runs:[...]}}`
- `GET /service/automate/workflow/list` and `.../workflow/runs/:name` likewise

Auth is `Authorization: Bearer` or `X-AccessToken`. Pipeline run
`status` uses Flowbot `PipelineState` integers (2=done, 3=cancel,
4=failed). Workflow run `status` uses `WorkflowRunState` (2=done,
3=failed). Names and IDs are fictional; running executions (status 1)
are present in the fixture and must not be emitted.
