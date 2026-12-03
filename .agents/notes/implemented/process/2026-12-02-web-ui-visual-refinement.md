# Web UI visual refinement

Date: 2026-12-02

The admin panel (templ + HTMX + local `public/css/app.css`) still read as a
generic “clean dashboard” template. This pass tightens the existing design
system. It does not replace the stack, add a UI library, or change routes,
information architecture, or HTMX interactions.

## What felt generated

Not a purple-gradient theme — the accent was already teal — but several
template tells stacked together:

- Frosted sticky header (`color-mix` + `backdrop-filter: blur`)
- Pill chrome: `border-radius: 999px` on nav, badges, chart tracks, and the
  pipeline “add step” control
- Soft 12px / 8px radii and even card shadows on every surface
- Accent values were stock Tailwind teal (`#0f766e` / `#2dd4bf`)
- Generous padding (container, cards, 44px dashed empty states) and a 26px
  page title
- Uniform 15px / 1.55 body type and unusual `font-weight: 650`
- Chart bars filled with a vertical teal gradient
- Login primary action labelled “Continue”; “First time here?” on setup

## Decisions

- Keep the local CSS design tokens and class names. Light and dark themes
  stay in lockstep, including when `data-theme` overrides the system
  `prefers-color-scheme` preference.
- Accent shifts off the Tailwind stops to `#15665f` / `#4db8ac`, with a 2px
  solid header rule instead of glass. Favicon fill and corner radius follow
  in `public/img/favicon.svg`.
- Radii drop to 4px / 3px (marks and badges even tighter). Cards and tables
  use a hairline border and no drop shadow; dialogs keep a single elevation
  shadow so they sit clearly on the dimmed backdrop.
- Nav is a text row with a 2px accent underline on the active item, not a
  pill. Horizontal bars and chart columns are rectangular and solid.
- Type: 14px / 1.45 body, 21px page titles, 600 weights, slightly tighter
  table and form density. The font stack stays system-local (`Segoe UI` on
  Windows, existing mono stack). No CDN fonts and no Inter.
- Empty states use a solid border, left alignment, and tighter padding. The
  pipeline trigger drop zone keeps its dashed treatment because it is a drop
  target, not an empty-state decoration.
- Copy: login button “Sign in”; setup prompt “No owner account yet?”. Product
  terms (RawEvent, Pipeline, Dead letters, and existing empty-state titles)
  are unchanged.

## Files

- `public/css/app.css`
- `internal/views/layout.templ` (favicon only)
- `internal/views/pages.templ` (login copy)
- `internal/views/pages_templ.go` (regenerated from `pages.templ`)

## Verification

- `go test ./internal/views ./internal/server`
- `go tool task lint`

No backend logic, compose ports, or database data were changed. Not committed.
