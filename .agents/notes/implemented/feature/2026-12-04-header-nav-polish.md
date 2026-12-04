# Header nav spacing, theme icon, and hamburger

## Why

The sticky header packed the Lynx mark against Events, used a weight
change on the active tab (which shifted items sideways), labeled the
theme control with the current mode (`Light` / `Dark`), and wrapped
the seven primary links under the tools on narrow widths.

## Decision

Keep the existing surface and teal tokens. A faint `site-header-rule`
separates the brand from the nav and, on the right, the theme control
from Log out. Nav links stay `font-weight: 500` in every state; the
active item is ink plus the teal underline only.

The theme button is icon-only, with a rounded hover background, an
accessible name, and a `data-tip` tooltip (same visual language as
FieldTip). JS updates the tip to "Switch to light/dark appearance"
after the effective theme is known.

Log out keeps a visible label plus a small door/arrow icon and a
divider, rather than an account dropdown: the site has no existing
account menu, and AGENTS.md prefers an obvious control. About stays
in the footer (already linked, not in the primary nav).

Below 56rem, the seven links collapse behind a hamburger
(`site-nav-toggle`). The menu is keyboard-accessible, closes on
Escape (focus returns to the button) and on a click outside,
matching the existing row-menu dismiss behavior.

## Gave up

An account dropdown that would hide About and Log out behind a
second click. Horizontal scrolling of the nav on small screens.
