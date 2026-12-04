# FieldTip clipped at dialog edges

## Context

`FieldTip` uses a CSS `::after` tooltip. In Create token (and other dialogs),
hover showed a tip cut off at the top-left of the dialog instead of next to
the `?` control.

## Decision

Keep the CSS-only tip (no floating-UI / portal). Change placement to **below**
the control and **left-aligned** with it, raise z-index, and set `.dialog {
overflow: visible }` so tips can extend past the dialog box (UA stylesheet
defaults `dialog` to `overflow: auto`).

## Trade-offs

- Tips no longer open upward; near the bottom of a short dialog they may sit
  over actions or slightly past the dialog edge (acceptable with visible
  overflow).
- Left-align can overhang the right edge on very narrow viewports; `max-width`
  uses `100vw` padding to limit that.
- Scrollable bodies (e.g. `.var-dialog .dialog-body`) can still clip tips that
  stick outside the scrollport — those surfaces barely use FieldTip today.

## Verification

- Hover / focus Name, Note, and Limit sources tips in Create token: full text
  visible, anchored under the `?`, not cropped by the dialog frame.
- Spot-check FieldTips on Notifications Delivery rules and Pipeline editor.
