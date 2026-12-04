# Stats range switch and Notifications unread badge

## Why

The Stats page always loaded `panel.default_days` with no way to change
the window. The top nav also had no unread signal for in-app notices.
A general nav badge was declined earlier; this change badges
Notifications only.

## Decision

Stats offers 24 hours, 7 days, and 30 days as a segmented GET control
(`?range=24h|7d|30d`). The selected window is applied to ListRollups,
KPI totals, chart axis padding, details pagination links, and empty
copy. The default is `panel.default_days` when that value is 1, 7, or
30; otherwise 7 days (the documented template default). Invalid or
missing `range` uses that default. The read-only stats API keeps
`panel.default_days` when `range` is omitted, and accepts the same
three values when it is present.

The Notifications nav item (including the hamburger menu, which is the
same nav) shows a small unread count of in-app notices. The count comes
from `CountUnreadNotifications`, is omitted at zero, and is updated in
the page script after mark-as-read or mark-all-as-read. Other nav items
are not badged.

## Gave up

Named Events views, notification deep links, and badges on Events or
any other nav item (previously declined). A cookie for the Stats range
(the site already persists list views in the query string). Extra
ranges beyond 24h, 7d, and 30d.
