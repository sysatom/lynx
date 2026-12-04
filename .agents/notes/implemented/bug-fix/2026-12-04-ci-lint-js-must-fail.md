# CI lint must fail on oxlint errors

## Why

The Build workflow lint job stayed green while GitHub recorded
`eslint(no-unused-vars)` annotations on `public/js/app.js`,
`public/js/health.js`, and `public/js/pipelines.js`. The linter ran and
its output was parsed into annotations, but the job did not fail.

## Decision

- Root cause: `taskfile.yaml` `lint:js` ran `oxlint ./public` with
  `ignore_error: true`. CI already had a "Lint JS" step that called
  `go tool task lint:js`, so oxlint's non-zero exit was swallowed and
  the step succeeded. There is no `continue-on-error` on the workflow.
  The repo lints JS with oxlint (rules are reported with `eslint(...)`
  names); there is no separate ESLint job.
- Remove `ignore_error: true` from `lint:js`. Include `lint:js` in
  `go tool task lint` so local lint and the CI lint job are the same
  path. The CI lint job still installs oxlint, then runs only
  `go tool task lint` (the extra Lint JS step is redundant).
- Token Edit/Save and DLQ batch-retry handlers stay assigned on
  `window`; unused catch bindings in `health.js` stay omitted. Those
  fixes are what make this tree able to pass oxlint honestly.
- `format`'s `oxfmt` `ignore_error: true` is unchanged: that is
  formatting when the tool is missing, not a lint gate.

## How we know

- With a temporary unused-var probe, `go tool task lint` / `lint:js`
  exited non-zero.
- After removing the probe, `go tool task lint` and `oxlint ./public`
  exited 0.
- `go tool task lint:action` was run after editing the workflow.
- Nothing was committed or pushed.
