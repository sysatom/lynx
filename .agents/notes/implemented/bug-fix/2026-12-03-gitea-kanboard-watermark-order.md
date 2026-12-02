# Gitea and Kanboard creation watermark must not move mid-poll

Date: 2026-12-03

When close/reopen/merge edges were added, Gitea and Kanboard left the
shared `PollIDRecords` helper (which sorts by id, because vendor lists
may arrive in any order) and walked the full issue/task list in
`applyRecords` / `applyTasks`. Creations still used `id > last_id`,
but `last_id` was raised as soon as a higher id was seen in the same
loop.

A newest-first (or otherwise unsorted) page that contains two new ids
and the previous watermark would emit only the highest new id. The
lower new id failed `id > last_id` and was not `known`, so the
created event was dropped. The record's state is still written into
the map, so a later close/reopen could fire without a preceding
created event.

The watermark is now frozen for the duration of the poll; `last_id` is
still advanced to the max id afterward. Tests feed ids 12, 10, 11
against `last_id=10` and expect created events for both 11 and 12.
