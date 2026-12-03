# Source icons in the Web UI

## Why

`IconForSource` already resolved a display icon key from `Event.Source` at
read time, and the Event model already carried `Icon`. The Events list
showed that key as text in its own column (hidden from assistive
technology) and omitted Source. The detail page listed Source and Icon
as separate text fields. Stats showed Source as plain text.

An earlier pass put a typographic first-letter block next to the Source
name. That was not a real service mark; this note describes the graphic
icons that replaced it.

## Decision

Show a 16px monochrome SVG next to the Source name wherever the panel
already displays Source:

- Events list: a visible Source column replaces the icon-only text column.
- Event detail: Source and the icon share one field; the standalone
  Icon row is removed so the same value is not listed twice.
- Stats: the By source breakdown and the details Source column use the
  same `SourceLabel`.

`IconForSource` remains the stable key used by the API and by
`{{ .icon }}`. `IconAssetPath` maps that key to
`/static/img/sources/<key>.svg`. The SVG is painted with the theme ink
color through a CSS mask (`currentColor` / `--lynx-ink`), so one file
works in light and dark. Icons have no drop shadow, no glow, and no
large brand-color tiles.

Known sources each have a graphic mark. Where Simple Icons (CC0-1.0)
publishes a reusable monochrome brand path, that file is used (pinned
at 16.39.0). Services without a clearly reusable official mark get a
restrained custom silhouette in the same 24×24, currentColor style as
the Lynx logomark. Unknown and empty sources use the generic `event`
pulse mark. The graphic is `aria-hidden`; the source name (or the
fallback label `event`) stays visible.

Provenance for each file is listed in `public/img/sources/README.md`.

## How we know

`go test ./pkg/event ./internal/views ./internal/server` covers key
resolution, asset presence, and the list, detail, and Stats markup.
`go tool task lint` stays green.
