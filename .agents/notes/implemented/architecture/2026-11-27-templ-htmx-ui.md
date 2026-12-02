# templ + HTMX UI stack

## Decision

Web UI uses `github.com/a-h/templ` for SSR and real HTMX 2.x for Events cursor pagination. Templates live in `internal/views` (not `pkg`). DaisyUI/Tailwind stay on CDN for M1. (CDN styling superseded by `2026-12-02-web-ui-design-system.md`: local `public/css/app.css` only.)

## Trade-offs

- Generated `*_templ.go` is committed; regenerate with `go run github.com/a-h/templ/cmd/templ@latest generate` in `internal/views`.
- Events list assumes "full page ⇒ maybe more" (no `limit+1` probe); empty next page removes the Load more control via HTMX OOB delete.
- CSRF meta/`X-CSRF-Token` wiring is ready from Fiber locals, but CSRF middleware is not yet installed.

## Success

`/app/events` renders via templ; `/app/events/rows` returns a tbody fragment; `public/js/htmx.min.js` is HTMX 2.0.4; login/setup send CSRF header when meta is present.
