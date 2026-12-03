# Web UI: local design system, templ pages everywhere

## Why

The panel looked unfinished and was not built to a standard: Tailwind ran
as a browser CDN script and DaisyUI came from a CDN (both fail on an
offline LAN and flash unstyled content), `app.css` held four rules, the
navigation had no current-page state, and every page except Events,
Login, and Setup was assembled with `fmt.Sprintf` HTML strings in
`internal/server/web_handlers.go` — no shared components, inconsistent
spacing, no empty states, and login errors surfaced as `alert()`.

## Decision

- One local design system in `public/css/app.css`: design tokens,
  semantic component classes (header/nav, cards, tables, badges, forms,
  alerts, stat cards), light and dark themes that follow
  `prefers-color-scheme` until the operator uses the theme toggle, then
  persist `light` or `dark` in `localStorage` (`lynx-theme`) and apply
  the same tokens via `html[data-theme]`, responsive layout,
  `:focus-visible`, and `prefers-reduced-motion`. No CDN assets anywhere;
  favicon is `public/img/favicon.svg` (glyph source: `public/img/logo.svg`).
- Every `/app` page is a templ component in `internal/views`
  (`EventsPage`, `EventDetailPage`, `StatsPage`, `PipelinesPage`,
  `NotificationsPage`, `HealthPage`, `AuthPage`, `OAuthPage`).
  `web_handlers.go` only maps store rows to view models. The raw-HTML
  `SimplePage` injection path is removed.
- Shared shell components: sticky header with brand mark, nav links
  with `aria-current="page"`, skip link, `PageHeader`, and `EmptyState`.
  Event severity renders as a badge; timestamps use `<time datetime>`
  with a compact UTC display instead of raw RFC3339 strings.
- Login is a real `<form>` (Enter submits) with labelled fields,
  autocomplete hints, and an inline error region; `lynxLogin` takes the
  submit event and reports failures inline.

## Gave up

- Tailwind/Daisy utility classes and their CDN availability. Templates
  and `app.js` now use the semantic classes from `app.css`; this
  supersedes the CDN part of
  `2026-11-27-templ-htmx-ui.md`. A CSS build step was rejected: plain
  CSS keeps the module dependency-free and viewable in the repo.

## How we know

- `internal/views/pages_test.go` asserts local-only assets, the active
  nav link, empty states, severity badges with `<time datetime>`, and
  the login form/error region. Tests that referenced the old DaisyUI
  `navbar` class and `SimplePage` were updated to the new behavior
  (semantic header, dedicated `HealthPage`).
- Pages were rendered with sample data and visually checked in a
  browser at desktop, mobile (390px), light, and dark.
- `go tool task lint` and `go tool task test` pass.
