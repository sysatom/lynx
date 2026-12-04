//go:build integration

package specs

import (
	"net/http"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Audit log and MCP context tools", func() {
	It("records a failed login on the Audit page without blocking a later sign-in", func() {
		e := shared
		status, body := e.do(nil, http.MethodPost, "/api/v1/login", "", "",
			marshal(map[string]any{"password": "definitely-not-the-password"}))
		Expect(status).To(Equal(http.StatusUnauthorized), "body: %s", string(body))
		Expect(string(body)).To(ContainSubstring("invalid credentials"))

		sess := e.login()
		status, html := e.getHTML(sess, "/app/audit")
		Expect(status).To(Equal(http.StatusOK))
		Expect(html).To(ContainSubstring("login"))
		Expect(html).To(ContainSubstring("failure"))
	})

	It("summarizes events and dry-runs a stored pipeline without side effects", func() {
		e := shared
		sess := e.login()
		suffix := uniqueSuffix()
		eventType := "bdd.ctx." + suffix
		title := "BDD ctx error " + suffix
		pipeName := "bdd-dry-" + suffix

		status, body := e.savePipeline(sess, map[string]any{
			"name":    pipeName,
			"enabled": true,
			"trigger": map[string]any{"type": eventType},
			"steps": []map[string]any{
				{
					"name":   "notify",
					"action": "notify",
					"config": map[string]any{"title": title, "body": "dry={{ .payload.marker }}"},
				},
			},
		})
		Expect(status).To(Equal(http.StatusOK), "body: %s", string(body))

		results := e.ingest([]map[string]any{
			ingestItem("bdd-ctx-"+suffix, "ext-1", eventType, title, map[string]any{"marker": suffix}),
		})
		rawID := results[0].RawEventID
		Eventually(func() bool {
			ev, ok := e.findEvent(sess.client, rawID)
			return ok && ev.ID != ""
		}).WithTimeout(15*time.Second).WithPolling(200*time.Millisecond).
			Should(BeTrue(), "event should be projected")
		// The enabled pipeline also runs from ingest. Wait for that notify
		// so a later dry-run can be distinguished from production delivery.
		Eventually(func() int { return e.countNotifications(sess.client, title) }).
			WithTimeout(15*time.Second).WithPolling(200*time.Millisecond).
			Should(Equal(1), "ingest should deliver the notify step once")
		beforeNotes := e.countNotifications(sess.client, title)

		_, env := e.mcpCallTool(e.ingestToken, "summarize_events", map[string]any{})
		Expect(env.Result).NotTo(BeNil())
		Expect(env.Result.IsError).To(BeFalse(), "summarize_events: %s", env.Raw)
		sc := env.Result.StructuredContent
		Expect(sc).To(HaveKey("total"))
		Expect(sc).To(HaveKey("by_type"))
		Expect(sc).To(HaveKey("by_source"))
		Expect(sc).To(HaveKey("by_severity"))
		Expect(sc).To(HaveKey("sample"))

		_, env = e.mcpCallTool(e.ingestToken, "dry_run_pipeline", map[string]any{
			"name":         pipeName,
			"raw_event_id": rawID,
		})
		Expect(env.Result).NotTo(BeNil())
		Expect(env.Result.IsError).To(BeFalse(), "dry_run_pipeline: %s", env.Raw)
		sc = env.Result.StructuredContent
		Expect(sc).To(HaveKeyWithValue("pipeline", pipeName))
		Expect(sc).To(HaveKeyWithValue("delivered", false))
		Expect(sc).To(HaveKeyWithValue("raw_event_id", rawID))
		Expect(sc).To(HaveKey("trigger_matched"))
		Expect(sc).To(HaveKey("steps"))
		Consistently(func() int { return e.countNotifications(sess.client, title) }).
			WithTimeout(2*time.Second).WithPolling(200*time.Millisecond).
			Should(Equal(beforeNotes), "dry-run must not send notify")

		_, env = e.mcpCallTool(e.ingestToken, "dry_run_pipeline", map[string]any{"name": pipeName})
		Expect(env.Result.IsError).To(BeTrue())
		Expect(env.Result.Content[0].Text).To(ContainSubstring("raw_event_id required"))
	})
})
