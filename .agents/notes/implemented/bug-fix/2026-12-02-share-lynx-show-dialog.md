# Share lynxShowDialog in app.js

## Why

`public/js/app.js` and `public/js/pipelines.js` both defined
`lynxShowDialog` and `lynxCloseDialog` with the same body. Pipeline
pages load `pipelines.js` in the page body and `app.js` from the layout
footer, so the later definition overwrote the earlier one. The two
copies were identical today, but a future edit to only one of them would
change Auth or Pipelines silently.

## Decision

Keep the functions in `app.js`, which the authenticated layout already
loads on every panel page. Remove the duplicates from `pipelines.js`.
Call sites (`lynxOpenCreatePipeline`, variable picker, token dialogs)
are unchanged; they run after both scripts have loaded.

## Gave up

Also folding `lynxShowNotifyDialog` / `lynxCloseNotifyDialog` in
`notifications.js` into the same helpers. That pair is a rename of the
same idea, but it was not part of this change.

## How we know

A search of `public/js` leaves a single `function lynxShowDialog` in
`app.js`. Pipeline and Auth dialogs still call `lynxShowDialog` /
`lynxCloseDialog` by those names.
