# GitHub webhook fixtures

Payloads are taken from the public [octokit/webhooks](https://github.com/octokit/webhooks)
examples under `payload-examples/api.github.com` (real GitHub webhook
delivery shape, no secrets). Files listed as derived below start from
those examples and change only the fields named here, because GitHub
sends that event/action but the upstream set has no matching file.

| File | Source | Derivation |
|------|--------|------------|
| `issues_opened.json` | `issues/opened.payload.json` | none |
| `issues_reopened.json` | `issues/reopened.payload.json` | none |
| `issues_deleted.json` | `issues/deleted.payload.json` | none |
| `issues_labeled.json` | `issues/labeled.payload.json` | none |
| `issues_closed.json` | `issues/deleted.payload.json` | `action` set to `closed` (octokit has no issues/closed example; the issue object is already closed) |
| `pull_request_opened.json` | `pull_request/opened.payload.json` | none |
| `pull_request_closed.json` | `pull_request/closed.payload.json` | none (`merged` is false) |
| `pull_request_reopened.json` | `pull_request/reopened.payload.json` | none |
| `pull_request_synchronize.json` | `pull_request/synchronize.payload.json` | none |
| `pull_request_merged.json` | `pull_request/closed.payload.json` | `pull_request.merged` set to true; `merged_at` copied from `closed_at`. GitHub has no `merged` action: a merge is `action=closed` with `pull_request.merged=true` |
| `release_published.json` | `release/published.payload.json` | none |
| `release_deleted.json` | `release/deleted.payload.json` | none |
| `release_created.json` | `release/created.payload.json` | none |
| `release_edited.json` | `release/edited.payload.json` | none |
| `release_unpublished.json` | `release/published.payload.json` | `action` set to `unpublished` (octokit has no unpublished example) |
| `create_tag.json` | `create/payload.json` | none (`ref_type=tag`) |
| `delete_tag.json` | `delete/payload.json` | none (`ref_type=tag`) |
| `create_branch.json` | `create/payload.json` | `ref_type=branch`, `ref=feature-branch` (octokit examples are tags) |
| `delete_branch.json` | `delete/payload.json` | `ref_type=branch`, `ref=feature-branch` |
| `fork.json` | `fork/payload.json` | none |
| `push_branch.json` | `push/with-new-branch.payload.json` | none |
| `ping.json` | `ping/payload.json` | none |
| `public.json` | `public/payload.json` | none |
| `repository_created.json` | `repository/created.payload.json` | none |
| `repository_publicized.json` | `repository/publicized.payload.json` | none |
| `repository_privatized.json` | `repository/privatized.payload.json` | none |
| `repository_renamed.json` | `repository/renamed.payload.json` | none |
| `repository_transferred.json` | `repository/transferred.payload.json` | none |
| `repository_edited.json` | `repository/edited.payload.json` | none |
| `repository_archived.json` | `repository/created.payload.json` | `action` set to `archived` |
| `repository_unarchived.json` | `repository/created.payload.json` | `action` set to `unarchived` |
| `repository_deleted.json` | `repository/created.payload.json` | `action` set to `deleted` |
| `discussion_created.json` | `discussion/created.payload.json` | none |
| `discussion_answered.json` | `discussion/answered.payload.json` | none |
| `discussion_edited.json` | `discussion/edited.payload.json` | none |
| `discussion_closed.json` | `discussion/created.payload.json` | `action` set to `closed` |
| `discussion_reopened.json` | `discussion/created.payload.json` | `action` set to `reopened` |
| `discussion_deleted.json` | `discussion/created.payload.json` | `action` set to `deleted` |
| `pull_request_review_submitted_commented.json` | `pull_request_review/submitted.payload.json` | none (`state=commented`) |
| `pull_request_review_dismissed.json` | `pull_request_review/dismissed.payload.json` | none |
| `pull_request_review_submitted_approved.json` | `pull_request_review/submitted.payload.json` | `review.state` set to `approved` (octokit submitted example is `commented`) |
| `pull_request_review_submitted_changes_requested.json` | `pull_request_review/submitted.payload.json` | `review.state` set to `changes_requested` |
