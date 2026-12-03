# Theme toggle and Lynx logomark

## Why

The panel already had a complete dark token set under
`prefers-color-scheme`, but there was no visible control: theme
followed the system only, and that had been recorded as out of scope.
The operator asked for an explicit light/dark button that takes effect
immediately and is remembered, and for a project mark that replaces
the mismatched favicon “L” and header waveform.

## Decision

- Reuse the existing light and dark tokens from the 2026-12-02 visual
  pass (`#15665f` / `#4db8ac`, hairline cards, 4px/3px radii, no
  shadow). `html[data-theme="light"|"dark"]` applies the same blocks
  as the system media query. No new palette or “dashboard” chrome.
- Until the operator presses the button, the panel follows
  `prefers-color-scheme`. The first click stores `light` or `dark` in
  `localStorage` under `lynx-theme` and that choice wins on later
  visits. A tiny inline script in the layout `<head>` sets
  `data-theme` before paint so a stored preference does not flash the
  system theme.
- The toggle sits in the authenticated header next to Log out, and in
  the top-right corner of the sign-in and setup pages (those pages
  have no site header). The button has a stable accessible name
  (“Toggle color theme”) and visible Light / Dark text plus a simple
  sun or moon stroke, so state is not color-only.
- The logomark is a tufted letter L: a solid L with one sharp triangle
  at the top left, a reduced lynx-ear cue rather than a face or a
  pulse line. One glyph, `currentColor` on the accent square in the
  UI, and `public/img/logo.svg` as the source. `public/img/favicon.svg`
  is the same glyph on a 3px-radius badge in the accent color (the
  badge follows the system scheme so the tab icon stays readable).

## Gave up

A three-way “system / light / dark” control. After the first click the
stored choice is explicit; returning to system-follow would need a
third state the request did not ask for.

## How we know

`internal/views/pages_test.go` asserts the toggle, the local favicon
path, the tufted-L path, and that the old waveform and data-URI
favicon are gone, on both anonymous and authenticated layouts.
`go test ./internal/views ./internal/server` and `go tool task lint`.
