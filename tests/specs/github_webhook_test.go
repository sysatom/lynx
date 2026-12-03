//go:build integration

package specs

import (
	"net/http"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Connector: GitHub webhook mapping", func() {
	It("ingests mapped official deliveries, ignores the rest, and is idempotent", func() {
		e := shared
		if e.app == nil || e.githubSecret == "" {
			Skip("github webhook spec needs the in-process stack")
		}
		sess := e.login()

		postOK := func(eventName, file, typ, msg string) EventJSON {
			body := githubWebhookPayload(file)
			status, _ := e.postGitHubWebhook(eventName, body, signGitHubBody(e.githubSecret, body))
			Expect(status).To(Equal(http.StatusNoContent), msg)
			ev := e.waitForType(sess.client, typ, msg)
			Expect(ev.Status).To(Equal("unread"))
			return ev
		}

		issue := postOK("issues", "issues_opened.json", "github.issue.opened", "opened issue is projected")
		postOK("issues", "issues_closed.json", "github.issue.closed", "closed issue is projected")
		postOK("pull_request", "pull_request_opened.json", "github.pull_request.opened", "opened pull request is projected")
		postOK("pull_request", "pull_request_merged.json", "github.pull_request.merged", "merged pull request is projected")
		postOK("push", "push_branch.json", "github.repo.pushed", "push is projected")
		postOK("release", "release_published.json", "github.release.published", "published release is projected")

		// Redelivering the same opened-issue payload does not create a second Event.
		before := e.countType(sess.client, "github.issue.opened")
		body := githubWebhookPayload("issues_opened.json")
		status, _ := e.postGitHubWebhook("issues", body, signGitHubBody(e.githubSecret, body))
		Expect(status).To(Equal(http.StatusNoContent))
		Consistently(func() int {
			return e.countType(sess.client, "github.issue.opened")
		}).WithTimeout(2 * time.Second).WithPolling(200 * time.Millisecond).Should(Equal(before))
		Expect(issue.Type).To(Equal("github.issue.opened"))

		// Unmapped deliveries (official ping, issues.labeled) are acknowledged, not ingested.
		eventsBefore := e.health().Events
		ping := githubWebhookPayload("ping.json")
		status, _ = e.postGitHubWebhook("ping", ping, signGitHubBody(e.githubSecret, ping))
		Expect(status).To(Equal(http.StatusNoContent))
		labeled := githubWebhookPayload("issues_labeled.json")
		status, _ = e.postGitHubWebhook("issues", labeled, signGitHubBody(e.githubSecret, labeled))
		Expect(status).To(Equal(http.StatusNoContent))
		Consistently(func() int64 { return e.health().Events }).
			WithTimeout(2*time.Second).WithPolling(200*time.Millisecond).
			Should(Equal(eventsBefore), "unmapped webhook deliveries must not create Events")

		// A bad signature is rejected and does not ingest.
		bad := githubWebhookPayload("issues_reopened.json")
		status, _ = e.postGitHubWebhook("issues", bad, "sha256=0000000000000000000000000000000000000000000000000000000000000000")
		Expect(status).To(Equal(http.StatusUnauthorized))
		Expect(e.countType(sess.client, "github.issue.reopened")).To(Equal(0))
	})
})
