# Share notify dialog helpers with lynxShowDialog

## Why

After `lynxShowDialog` / `lynxCloseDialog` were centralized in `app.js`,
`public/js/notifications.js` still had `lynxShowNotifyDialog` and
`lynxCloseNotifyDialog` with the same body. A later edit to only one
copy would change Auth/Pipelines or the Notifications channel dialog
silently.

## Decision

Delete the notify-specific copies and call the shared helpers in
`app.js`. The Notifications page loads `notifications.js` in the body
and `app.js` in the layout footer; New/Edit still run on click after
both scripts have loaded.

## Gave up

Nothing else in `notifications.js` needed to move into `app.js`.

## How we know

A search of `public/js` finds `function lynxShowDialog` only in
`app.js`. Channel open/close/edit call `lynxShowDialog` /
`lynxCloseDialog`.
