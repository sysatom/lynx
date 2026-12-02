# CI lint annotations: template-called JS, vendored JS, and Node 20 actions

## Why

Every CI job carried annotations: `oxlint` reported the `lynx*` functions in
`public/js/app.js` as unused (GitHub shows at most 10 per step, so the 11th,
`lynxLogin`, never appeared) and reported hundreds of warnings in
`public/js/qrcode.js`; all four jobs also warned that
`actions/checkout@v4`, `actions/setup-go@v5`, and `actions/setup-node@v4`
target the deprecated Node.js 20 runtime.

## Decision

- The `lynx*` functions are entry points, not dead code: templ templates call
  them from inline `on*` handlers, which resolve through `window`. `app.js`
  now ends with an explicit `Object.assign(window, { ... })` listing every
  template-called function, so the contract is visible to the linter and to
  readers instead of relying on implicit globals from function declarations.
- `public/js/qrcode.js` (qrcode-generator 1.4.4, MIT, Kazuhiko Arase) and
  `public/js/htmx.min.js` (HTMX 2.0.4) are vendored upstream files. Both are
  now in `ignorePatterns` of `.oxlintrc.json` and `.oxfmtrc.json`; the
  previous `public/vendor/**` pattern matched nothing. This also stops
  `task format` from rewriting upstream code: `oxfmt --check` flagged both
  files.
- Workflow actions are bumped to `actions/checkout@v6`,
  `actions/setup-go@v6`, and `actions/setup-node@v6`, which run on Node.js
  24 (runner 2.327.1+, satisfied by GitHub-hosted runners).

## Gave up

- Fixing `qrcode.js` diagnostics in place. Renaming shadowed variables in
  2,000+ lines of upstream code diverges from the 1.4.4 release and the next
  vendor refresh would reintroduce every warning.
- Replacing inline handlers with `addEventListener` wiring. That is a larger
  templ change with no behavior gain today; the explicit `window` export
  documents the contract the templates already depend on.

## How we know

- `oxlint ./public` exits 0 (locally with oxlint 1.69 it previously reported
  663 diagnostics: 11 `no-unused-vars` in `app.js` and 652 in `qrcode.js`).
- `oxfmt --check ./public` exits 0.
- A Node `vm` smoke loads `app.js` and confirms all 12 functions named by
  the templates' inline handlers are functions on `window`.
- `go tool task lint` (including actionlint on the updated workflow),
  `go tool task lint:js`, and
  `go test ./internal/views/... ./internal/server/...` pass.
