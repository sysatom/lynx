package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/bytedance/sonic"
	"github.com/stretchr/testify/require"
)

func loadGitHubWebhookPayload(t *testing.T, name string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "github", name))
	require.NoError(t, err)
	var payload map[string]any
	require.NoError(t, sonic.Unmarshal(raw, &payload))
	return payload
}

func TestGitHubWebhookEvent_MapsOfficialPayloads_Behavior(t *testing.T) {
	cases := []struct {
		name      string
		eventName string
		file      string
		wantType  string
		wantExt   string
		wantTitle string
		wantOK    bool
	}{
		{
			name: "issue opened", eventName: "issues", file: "issues_opened.json",
			wantType: "github.issue.opened", wantExt: "issue:444500041:opened",
			wantTitle: "Spelling error in the README file", wantOK: true,
		},
		{
			name: "issue closed", eventName: "issues", file: "issues_closed.json",
			wantType: "github.issue.closed", wantExt: "issue:444500041:closed",
			wantTitle: "Spelling error in the README file", wantOK: true,
		},
		{
			name: "issue reopened", eventName: "issues", file: "issues_reopened.json",
			wantType: "github.issue.reopened", wantExt: "issue:444500041:reopened",
			wantTitle: "Spelling error in the README file", wantOK: true,
		},
		{
			name: "issue deleted", eventName: "issues", file: "issues_deleted.json",
			wantType: "github.issue.deleted", wantExt: "issue:444500041:deleted",
			wantTitle: "Spelling error in the README file", wantOK: true,
		},
		{
			name: "issue labeled is acknowledged only", eventName: "issues", file: "issues_labeled.json",
			wantOK: false,
		},
		{
			name: "pull request opened", eventName: "pull_request", file: "pull_request_opened.json",
			wantType: "github.pull_request.opened", wantExt: "pull:279147437:opened",
			wantTitle: "Update the README with new information.", wantOK: true,
		},
		{
			name: "pull request closed without merge", eventName: "pull_request", file: "pull_request_closed.json",
			wantType: "github.pull_request.closed", wantExt: "pull:279147437:closed",
			wantTitle: "Update the README with new information.", wantOK: true,
		},
		{
			name: "pull request merged", eventName: "pull_request", file: "pull_request_merged.json",
			wantType: "github.pull_request.merged", wantExt: "pull:279147437:merged",
			wantTitle: "Update the README with new information.", wantOK: true,
		},
		{
			name: "pull request reopened", eventName: "pull_request", file: "pull_request_reopened.json",
			wantType: "github.pull_request.reopened", wantExt: "pull:279147437:reopened",
			wantTitle: "Update the README with new information.", wantOK: true,
		},
		{
			name: "pull request synchronize is acknowledged only", eventName: "pull_request", file: "pull_request_synchronize.json",
			wantOK: false,
		},
		{
			name: "pull request review approved", eventName: "pull_request_review", file: "pull_request_review_submitted_approved.json",
			wantType: "github.pull_request.approved", wantExt: "review:237895671:approved",
			wantTitle: "Update the README with new information.", wantOK: true,
		},
		{
			name: "pull request review changes requested", eventName: "pull_request_review", file: "pull_request_review_submitted_changes_requested.json",
			wantType: "github.pull_request.changes_requested", wantExt: "review:237895671:changes_requested",
			wantTitle: "Update the README with new information.", wantOK: true,
		},
		{
			name: "comment-only pull request review is acknowledged only", eventName: "pull_request_review", file: "pull_request_review_submitted_commented.json",
			wantOK: false,
		},
		{
			name: "dismissed pull request review is acknowledged only", eventName: "pull_request_review", file: "pull_request_review_dismissed.json",
			wantOK: false,
		},
		{
			name: "release published", eventName: "release", file: "release_published.json",
			wantType: "github.release.published", wantExt: "release:17372790:published",
			wantTitle: "0.0.1", wantOK: true,
		},
		{
			name: "release unpublished", eventName: "release", file: "release_unpublished.json",
			wantType: "github.release.unpublished", wantExt: "release:17372790:unpublished",
			wantTitle: "0.0.1", wantOK: true,
		},
		{
			name: "release deleted", eventName: "release", file: "release_deleted.json",
			wantType: "github.release.deleted", wantExt: "release:17372790:deleted",
			wantTitle: "0.0.1", wantOK: true,
		},
		{
			name: "release created is acknowledged only", eventName: "release", file: "release_created.json",
			wantOK: false,
		},
		{
			name: "release edited is acknowledged only", eventName: "release", file: "release_edited.json",
			wantOK: false,
		},
		{
			name: "tag created", eventName: "create", file: "create_tag.json",
			wantType: "github.tag.created", wantExt: "create:186853002:tag:simple-tag",
			wantTitle: "Tag simple-tag created", wantOK: true,
		},
		{
			name: "branch created", eventName: "create", file: "create_branch.json",
			wantType: "github.branch.created", wantExt: "create:186853002:branch:feature-branch",
			wantTitle: "Branch feature-branch created", wantOK: true,
		},
		{
			name: "tag deleted", eventName: "delete", file: "delete_tag.json",
			wantType: "github.tag.deleted", wantExt: "delete:186853002:tag:simple-tag",
			wantTitle: "Tag simple-tag deleted", wantOK: true,
		},
		{
			name: "branch deleted", eventName: "delete", file: "delete_branch.json",
			wantType: "github.branch.deleted", wantExt: "delete:186853002:branch:feature-branch",
			wantTitle: "Branch feature-branch deleted", wantOK: true,
		},
		{
			name: "repository forked", eventName: "fork", file: "fork.json",
			wantType: "github.repo.forked", wantExt: "fork:186853261",
			wantTitle: "Forked to Octocoders/Hello-World", wantOK: true,
		},
		{
			name: "push to branch", eventName: "push", file: "push_branch.json",
			wantType: "github.repo.pushed", wantExt: "push:186853002:6113728f27ae82c7b1a177c8d03f9e96e0adf246",
			wantTitle: "Push to refs/heads/master", wantOK: true,
		},
		{
			name: "ping is acknowledged only", eventName: "ping", file: "ping.json",
			wantOK: false,
		},
		{
			name: "public event maps to repo publicized", eventName: "public", file: "public.json",
			wantType: "github.repo.publicized", wantExt: "repo:186853002:publicized",
			wantTitle: "Repository Codertocat/Hello-World publicized", wantOK: true,
		},
		{
			name: "repository created", eventName: "repository", file: "repository_created.json",
			wantType: "github.repo.created", wantExt: "repo:186853261:created",
			wantTitle: "Repository Octocoders/Hello-World created", wantOK: true,
		},
		{
			name: "repository deleted", eventName: "repository", file: "repository_deleted.json",
			wantType: "github.repo.deleted", wantExt: "repo:186853261:deleted",
			wantTitle: "Repository Octocoders/Hello-World deleted", wantOK: true,
		},
		{
			name: "repository archived", eventName: "repository", file: "repository_archived.json",
			wantType: "github.repo.archived", wantExt: "repo:186853261:archived",
			wantTitle: "Repository Octocoders/Hello-World archived", wantOK: true,
		},
		{
			name: "repository unarchived", eventName: "repository", file: "repository_unarchived.json",
			wantType: "github.repo.unarchived", wantExt: "repo:186853261:unarchived",
			wantTitle: "Repository Octocoders/Hello-World unarchived", wantOK: true,
		},
		{
			name: "repository publicized", eventName: "repository", file: "repository_publicized.json",
			wantType: "github.repo.publicized", wantExt: "repo:186853002:publicized",
			wantTitle: "Repository Codertocat/Hello-World publicized", wantOK: true,
		},
		{
			name: "repository privatized", eventName: "repository", file: "repository_privatized.json",
			wantType: "github.repo.privatized", wantExt: "repo:186853002:privatized",
			wantTitle: "Repository Codertocat/Hello-World privatized", wantOK: true,
		},
		{
			name: "repository renamed", eventName: "repository", file: "repository_renamed.json",
			wantType: "github.repo.renamed", wantExt: "repo:186853261:renamed",
			wantTitle: "Repository Octocoders/Hello-World renamed", wantOK: true,
		},
		{
			name: "repository transferred", eventName: "repository", file: "repository_transferred.json",
			wantType: "github.repo.transferred", wantExt: "repo:186853261:transferred",
			wantTitle: "Repository Octocoders/Hello-World transferred", wantOK: true,
		},
		{
			name: "repository edited is acknowledged only", eventName: "repository", file: "repository_edited.json",
			wantOK: false,
		},
		{
			name: "discussion created", eventName: "discussion", file: "discussion_created.json",
			wantType: "github.discussion.created", wantExt: "discussion:3299614:created",
			wantTitle: "TEST edit", wantOK: true,
		},
		{
			name: "discussion closed", eventName: "discussion", file: "discussion_closed.json",
			wantType: "github.discussion.closed", wantExt: "discussion:3299614:closed",
			wantTitle: "TEST edit", wantOK: true,
		},
		{
			name: "discussion reopened", eventName: "discussion", file: "discussion_reopened.json",
			wantType: "github.discussion.reopened", wantExt: "discussion:3299614:reopened",
			wantTitle: "TEST edit", wantOK: true,
		},
		{
			name: "discussion deleted", eventName: "discussion", file: "discussion_deleted.json",
			wantType: "github.discussion.deleted", wantExt: "discussion:3299614:deleted",
			wantTitle: "TEST edit", wantOK: true,
		},
		{
			name: "discussion answered", eventName: "discussion", file: "discussion_answered.json",
			wantType: "github.discussion.answered", wantExt: "discussion:3299614:answered",
			wantTitle: "TEST edit", wantOK: true,
		},
		{
			name: "discussion edited is acknowledged only", eventName: "discussion", file: "discussion_edited.json",
			wantOK: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			typ, ext, title, ok := githubWebhookEvent(tc.eventName, loadGitHubWebhookPayload(t, tc.file))
			require.Equal(t, tc.wantOK, ok)
			require.Equal(t, tc.wantType, typ)
			require.Equal(t, tc.wantExt, ext)
			require.Equal(t, tc.wantTitle, title)
		})
	}
}
