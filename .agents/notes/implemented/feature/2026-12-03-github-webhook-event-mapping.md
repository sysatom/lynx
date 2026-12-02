# GitHub webhook event mapping completed (2026-12-03)

GitHub stays on its existing webhook path. `handleGitHubWebhook` still
verifies `X-Hub-Signature-256` when a secret is configured, maps
`X-GitHub-Event` plus payload fields, and acknowledges unmapped
deliveries with 204 without writing a RawEvent. This change only
widens the mapped set. It does not poll the GitHub API and does not
change panel sign-in.

## Before

Only `issues` actions `opened|closed|reopened` and `push` were
ingested (`github.issue.*`, `github.repo.pushed`). Everything else,
including pull requests and releases, was acknowledged and dropped.

## Mapped types

Each type is a fact GitHub actually delivers. Values come from the
payload fields below; nothing is invented that is not in the event.

| RawEvent type | GitHub event / action | ExternalID | Key payload fields |
|---------------|-----------------------|------------|--------------------|
| `github.issue.opened\|closed\|reopened` | `issues` / same action | `issue:<issue.id>:<action>` | `issue.id`, `issue.title` |
| `github.issue.deleted` | `issues` / `deleted` | `issue:<issue.id>:deleted` | `issue.id`, `issue.title` |
| `github.repo.pushed` | `push` | `push:<repository.id>:<after>` | `repository.id`, `after`, `ref` |
| `github.pull_request.opened\|reopened` | `pull_request` / same action | `pull:<pull_request.id>:<action>` | `pull_request.id`, `title` |
| `github.pull_request.closed` | `pull_request` / `closed` and `merged` is false | `pull:<id>:closed` | `pull_request.id`, `title`, `merged` |
| `github.pull_request.merged` | `pull_request` / `closed` and `merged` is true | `pull:<id>:merged` | `pull_request.merged`, `merged_at` |
| `github.pull_request.approved` | `pull_request_review` / `submitted` and `review.state=approved` | `review:<review.id>:approved` | `review.id`, `review.state`, `pull_request.title` |
| `github.pull_request.changes_requested` | `pull_request_review` / `submitted` and `state=changes_requested` | `review:<review.id>:changes_requested` | same |
| `github.release.published\|unpublished\|deleted` | `release` / same action | `release:<release.id>:<action>` | `release.id`, `name` or `tag_name` |
| `github.branch.created` / `github.tag.created` | `create` / `ref_type` branch or tag | `create:<repository.id>:<ref_type>:<ref>` | `ref`, `ref_type`, `repository.id` |
| `github.branch.deleted` / `github.tag.deleted` | `delete` / `ref_type` branch or tag | `delete:<repository.id>:<ref_type>:<ref>` | same |
| `github.repo.forked` | `fork` | `fork:<forkee.id>` | `forkee.id`, `forkee.full_name` |
| `github.repo.created\|deleted\|archived\|unarchived\|publicized\|privatized\|renamed\|transferred` | `repository` / same action | `repo:<repository.id>:<action>` | `repository.id`, `full_name` |
| `github.repo.publicized` (same type and ExternalID as above) | `public` | `repo:<repository.id>:publicized` | `repository.id`, `full_name` |
| `github.discussion.created\|closed\|reopened\|deleted\|answered` | `discussion` / same action | `discussion:<discussion.id>:<action>` | `discussion.id`, `discussion.title` |

`public` and `repository`/`publicized` share a type and ExternalID so
a double delivery of the same visibility change dedupes.

Ingest title is the object's title (or tag name, or a short
branch/repo phrase). Catalog entries were added for the new types.
Icons still resolve from source `github` at read time.

## Intentionally not ingested (204)

Noise, metadata, field-level edits, or facts that are not a stable
lifecycle edge:

- `ping`, `meta`, `installation`, `installation_repositories`,
  `installation_target`, `github_app_authorization`
- `issues` actions other than opened/closed/reopened/deleted
  (`labeled`, `assigned`, `edited`, `locked`, `milestoned`, …)
- `pull_request` actions other than opened/closed/reopened
  (`synchronize`, `labeled`, `edited`, `review_requested`,
  `ready_for_review`, `converted_to_draft`, auto-merge, enqueue, …)
- `pull_request_review` `commented` and `dismissed`;
  `pull_request_review_comment`, `pull_request_review_thread`
- `release` `created` (overlaps `published` and also fires for
  drafts), `edited`, `prereleased`, `released` (`published` covers
  stable and pre-release publication)
- `star`, `watch` (watch is the legacy star event; both are high
  volume and can cycle)
- comments: `issue_comment`, `commit_comment`, `discussion_comment`
- CI and checks: `workflow_run`, `workflow_job`, `workflow_dispatch`,
  `check_run`, `check_suite`, `status`
- Security and package streams: `dependabot_alert`,
  `code_scanning_alert`, `secret_scanning_alert`,
  `repository_vulnerability_alert`, `security_advisory`, `package`,
  `registry_package`
- Org/admin and projects: `member`, `membership`, `organization`,
  `team`, `team_add`, `org_block`, `deploy_key`,
  `branch_protection_*`, `custom_property*`, `label`, `milestone`,
  `project*`, `projects_v2*`, `gollum`, `page_build`, `deployment*`,
  `marketplace_purchase`, `sponsorship`, `merge_group`,
  `repository_import`, `repository_dispatch`, and other events not
  listed in the table

## How we know

`TestGitHubWebhookEvent_MapsOfficialPayloads_Behavior` loads official
[octokit/webhooks](https://github.com/octokit/webhooks) payload
examples (and a few documented one-field derivatives where octokit
has no file for a real GitHub action, such as a merged pull request).
Existing small mapping cases and OAuth identity tests are unchanged.
`go test ./internal/server ./pkg/event` and `go tool task lint` pass.
