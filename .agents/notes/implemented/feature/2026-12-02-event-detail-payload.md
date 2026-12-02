# Event detail shows the RawEvent payload

## Decision

The event detail page (`/app/events/:id`) loads the linked RawEvent via
`GetRawEvent` and renders its payload under a "Payload" heading. The
payload is pretty-printed with the existing `prettyJSON` helper (sonic
indentation; invalid JSON falls back to the raw bytes) and emitted as
escaped templ text inside `<pre><code>`, so payload content can never
inject markup into the page.

## Trade-offs

- The detail page now does one extra RawEvent lookup per view. Accepted:
  it is a single indexed `Get` on a single-user panel, and the payload is
  the main reason an operator opens the detail page.
- If the RawEvent is gone (retention), the page still renders and shows
  "Payload unavailable" instead of failing.

## Success

`internal/views` tests render the payload block with HTML in the payload
escaped, and render the unavailable message when no payload is present.
