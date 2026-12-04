# Footer grouping and quieter chrome

## Why

The footer used `justify-content: space-between` with three direct
children, so About sat alone in the middle between the tagline and
Audit. Links also inherited the global teal underline, which made the
footer louder than a secondary chrome strip.

## Decision

Wrap About and Audit in `nav.site-footer-links` (flex, 16px gap) and
put that group opposite the tagline in `site-footer-inner` with
space-between. No Docs or GitHub links were added; they were not
already in the footer.

The footer is 12px muted type. Links have no default underline and
darken plus underline on hover or focus-visible. A full-width hairline
(`var(--lynx-border)`) sits above 16px padding and 32px top margin,
with 24px below. On the existing 760px breakpoint the inner row stacks
so the tagline and links do not collide.

## Gave up

Putting Docs or GitHub into the footer. Changing container bottom
padding, which already separates page content from the footer rule.
