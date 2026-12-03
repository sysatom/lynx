# Events inbox: source filter, chips, click-through, grouping

## Why

The Events list could already narrow by search, type, severity, and
status, and those values already lived in a shareable URL. Source was
documented as a filter but was not implemented. Clearing filters was
all-or-nothing. Jumping from a type or from Stats into a pre-filtered
list required editing the URL. A long mixed timeline is hard to scan
by origin or kind.

## Decision

- `EventFilter`, `ListEventsQuery`, and `listEventsPredicates` gained a
  `Source` field. The Events form has a Source dropdown (All sources
  plus distinct sources in the panel time window, the same rule as
  Type). A selected value that is missing from the window list is still
  applied and kept visible in the control. Search still matches title
  and type only.
- Shareable query parameters: `q`, `type`, `source`, `severity`,
  `status`, `page`, plus view state `group` (`source` or `type`; omitted
  for the default timeline) and `hide` (comma-separated collapsed group
  keys). Unknown `group` values are ignored.
- Dismissable chips cover Search, Type, Source, Severity, and Status.
  Each chip drops only that dimension and returns to page 1. Clear still
  drops every filter dimension and the page, but keeps the current View.
  Grouping is a view, not a chip.
- Clicking a type on an event row or the event detail page, or a type or
  source entry on Stats (breakdowns and the details table), opens Events
  with that filter. The Source *name* on the list and detail pages
  remains the upstream object link only. A separate, modest filter
  control next to the name narrows by source.
- Group by source or type is presentation over the existing newest-first
  page. Events are not merged or deduplicated; the Event to RawEvent 1:1
  projection is unchanged. Group order is first-seen on the current page
  (newest event first). Header counts use the filtered window, not only
  the current page. Collapse state is in `hide` and is not the default.

## How we know

`go test ./pkg/event ./internal/views ./internal/server ./internal/store`
and `go tool task lint`.
