# Auth page can issue and revoke ingest tokens

## Why

Setup tells the operator they can issue more ingest tokens later under Auth,
but the Auth page only listed token metadata. Creating and deleting tokens
required `POST` / `DELETE /api/v1/tokens` by hand, so the documented path was
not operable from the panel.

## Decision

Reuse the existing session+CSRF token APIs. The Auth page now has a New token
control (and the same action in the empty state) that posts `{name}` to
`POST /api/v1/tokens`. The plaintext secret is shown once in a dialog with
Show/Copy, matching the setup ingest-token field, then cleared on close.
Each row has a Revoke action that confirms and calls
`DELETE /api/v1/tokens/:id`. No new endpoints or token store methods.

The create/revoke JavaScript lives in `public/js/app.js` because the Auth
layout already loads that file. Dialog and confirm patterns follow the
Pipelines list (modal create, `btn-danger-text` + `window.confirm` for a
destructive action).

## Gave up

HTMX-only forms that would re-render the table without a reload, and a
separate JS file. A reload after save/revoke is enough for this short list
and keeps the CSRF/session handling in one place.

## How we know

`TestAuthPage_ShowsCreateControlsWhenEmpty` and
`TestAuthPage_ListsTokensWithRevoke` assert the create dialogs and revoke
control render, and that the page no longer points operators only at
`POST /api/v1/tokens`. The click handlers call the existing API routes
already covered by the server handlers.
