//go:build integration

package specs

import (
	"net/http"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func (e *bddEnv) saveLogicPipeline(sess *session, name, eventType string, steps []map[string]any) (int, []byte) {
	return e.savePipeline(sess, map[string]any{
		"name":    name,
		"enabled": true,
		"trigger": map[string]any{"type": eventType},
		"steps":   steps,
	})
}

var _ = Describe("Pipeline: set action", func() {
	It("writes vars for later steps and rejects reserved or invalid names", func() {
		e := shared
		sess := e.login()

		suffix := uniqueSuffix()
		eventType := "bdd.set." + suffix

		for _, reserved := range []string{"raw_event", "payload", "type", "source", "title", "vars"} {
			status, body := e.saveLogicPipeline(sess, "bdd-set-reserved-"+reserved+"-"+suffix, eventType, []map[string]any{
				{"name": "remember", "action": "set", "config": map[string]any{"name": reserved, "value": "x"}},
			})
			Expect(status).To(Equal(http.StatusBadRequest), "reserved %s: %s", reserved, string(body))
			Expect(string(body)).To(ContainSubstring("reserved"), "reserved %s: %s", reserved, string(body))
		}

		status, body := e.saveLogicPipeline(sess, "bdd-set-invalid-"+suffix, eventType, []map[string]any{
			{"name": "remember", "action": "set", "config": map[string]any{"name": "foo-bar", "value": "x"}},
		})
		Expect(status).To(Equal(http.StatusBadRequest), "invalid name: %s", string(body))
		Expect(string(body)).To(ContainSubstring("must match"), "invalid name: %s", string(body))

		name := "bdd-set-" + suffix
		title := "set-" + suffix
		status, body = e.saveLogicPipeline(sess, name, eventType, []map[string]any{
			{"name": "remember", "action": "set", "config": map[string]any{"name": "marker", "value": "{{ .payload.marker }}"}},
			{"name": "notify", "action": "notify", "config": map[string]any{"title": title, "body": "vars={{ .vars.marker }}"}},
		})
		Expect(status).To(Equal(http.StatusOK), "body: %s", string(body))

		e.ingest([]map[string]any{
			ingestItem("bdd-set-"+suffix, "ext-1", eventType, "", map[string]any{"marker": suffix}),
		})
		Eventually(func() int {
			return e.countNotifications(sess.client, title)
		}).WithTimeout(15*time.Second).WithPolling(200*time.Millisecond).
			Should(Equal(1), "set value is available as {{ .vars.marker }} in a later notify")

		notifications, err := e.listNotifications(sess.client)
		Expect(err).NotTo(HaveOccurred())
		bodyByTitle := ""
		for _, notification := range notifications {
			if notification.Title == title {
				bodyByTitle = notification.Body
			}
		}
		Expect(bodyByTitle).To(Equal("vars=" + suffix))
		e.waitForPipelineRunStatus(sess, name, "Success")
	})
})

var _ = Describe("Pipeline: condition action", func() {
	It("continues when when is a recognizable true value", func() {
		e := shared
		sess := e.login()
		suffix := uniqueSuffix()
		name := "bdd-cond-true-" + suffix
		eventType := "bdd.cond.true." + suffix
		title := "cond-true-" + suffix

		status, body := e.saveLogicPipeline(sess, name, eventType, []map[string]any{
			{"name": "only-down", "action": "condition", "config": map[string]any{"when": `{{ eq .payload.status "down" }}`}},
			{"name": "notify", "action": "notify", "config": map[string]any{"title": title, "body": "x"}},
		})
		Expect(status).To(Equal(http.StatusOK), "body: %s", string(body))

		e.ingest([]map[string]any{
			ingestItem("bdd-cond-true-"+suffix, "ext-1", eventType, "", map[string]any{"status": "down"}),
		})
		Eventually(func() int {
			return e.countNotifications(sess.client, title)
		}).WithTimeout(15*time.Second).WithPolling(200*time.Millisecond).
			Should(Equal(1), "true condition continues to later steps")
		e.waitForPipelineRunStatus(sess, name, "Success")
		Expect(e.dlqListsPipeline(sess, name)).To(BeFalse(), "a successful condition run is not published to the DLQ")
	})

	It("stops by default when the condition is false, without publishing to the DLQ", func() {
		e := shared
		sess := e.login()
		suffix := uniqueSuffix()
		name := "bdd-cond-stop-" + suffix
		eventType := "bdd.cond.stop." + suffix
		title := "cond-stop-" + suffix

		status, body := e.saveLogicPipeline(sess, name, eventType, []map[string]any{
			{"name": "only-down", "action": "condition", "config": map[string]any{
				"when":   `{{ eq .payload.status "down" }}`,
				"reason": "status is {{ .payload.status }}",
			}},
			{"name": "notify", "action": "notify", "config": map[string]any{"title": title, "body": "x"}},
		})
		Expect(status).To(Equal(http.StatusOK), "body: %s", string(body))

		e.ingest([]map[string]any{
			ingestItem("bdd-cond-stop-"+suffix, "ext-1", eventType, "", map[string]any{"status": "up"}),
		})
		e.waitForPipelineRunStatus(sess, name, "Stopped")
		Expect(e.countNotifications(sess.client, title)).To(BeZero(), "default on_false stop skips later steps")
		Expect(e.dlqListsPipeline(sess, name)).To(BeFalse(), "a stopped condition run is not published to the DLQ")
	})

	It("fails the run and publishes to the DLQ when on_false is fail", func() {
		e := shared
		sess := e.login()
		suffix := uniqueSuffix()
		name := "bdd-cond-fail-" + suffix
		eventType := "bdd.cond.fail." + suffix
		title := "cond-fail-" + suffix

		status, body := e.saveLogicPipeline(sess, name, eventType, []map[string]any{
			{"name": "must-down", "action": "condition", "config": map[string]any{
				"when":     `{{ eq .payload.status "down" }}`,
				"on_false": "fail",
				"reason":   "expected down",
			}},
			{"name": "notify", "action": "notify", "config": map[string]any{"title": title, "body": "x"}},
		})
		Expect(status).To(Equal(http.StatusOK), "body: %s", string(body))

		e.ingest([]map[string]any{
			ingestItem("bdd-cond-fail-"+suffix, "ext-1", eventType, "", map[string]any{"status": "up"}),
		})
		e.waitForPipelineRunStatus(sess, name, "Failed")
		Expect(e.countNotifications(sess.client, title)).To(BeZero())
		Eventually(func() bool {
			return e.dlqListsPipeline(sess, name)
		}).WithTimeout(15*time.Second).WithPolling(200*time.Millisecond).
			Should(BeTrue(), "on_false fail is published to the DLQ")
	})

	It("skips the next step when on_false is skip_next", func() {
		e := shared
		sess := e.login()
		suffix := uniqueSuffix()
		name := "bdd-cond-skip-" + suffix
		eventType := "bdd.cond.skip." + suffix
		skipped := "cond-skip-a-" + suffix
		kept := "cond-skip-b-" + suffix

		status, body := e.saveLogicPipeline(sess, name, eventType, []map[string]any{
			{"name": "maybe", "action": "condition", "config": map[string]any{"when": "false", "on_false": "skip_next"}},
			{"name": "skipped", "action": "notify", "config": map[string]any{"title": skipped, "body": "x"}},
			{"name": "kept", "action": "notify", "config": map[string]any{"title": kept, "body": "x"}},
		})
		Expect(status).To(Equal(http.StatusOK), "body: %s", string(body))

		e.ingest([]map[string]any{
			ingestItem("bdd-cond-skip-"+suffix, "ext-1", eventType, "", map[string]any{}),
		})
		Eventually(func() int {
			return e.countNotifications(sess.client, kept)
		}).WithTimeout(15*time.Second).WithPolling(200*time.Millisecond).
			Should(Equal(1), "skip_next continues after the following step")
		Expect(e.countNotifications(sess.client, skipped)).To(BeZero())
		e.waitForPipelineRunStatus(sess, name, "Success")
	})

	It("jumps forward with goto and rejects a backward target at save time", func() {
		e := shared
		sess := e.login()
		suffix := uniqueSuffix()
		eventType := "bdd.cond.goto." + suffix

		status, body := e.saveLogicPipeline(sess, "bdd-cond-goto-back-"+suffix, eventType, []map[string]any{
			{"name": "early", "action": "notify", "config": map[string]any{"title": "early", "body": "x"}},
			{"name": "maybe", "action": "condition", "config": map[string]any{"when": "false", "on_false": "goto", "goto": "early"}},
		})
		Expect(status).To(Equal(http.StatusBadRequest), "backward goto: %s", string(body))
		Expect(string(body)).To(ContainSubstring("not a later step"), "backward goto: %s", string(body))

		name := "bdd-cond-goto-" + suffix
		thenTitle := "cond-goto-then-" + suffix
		elseTitle := "cond-goto-else-" + suffix
		status, body = e.saveLogicPipeline(sess, name, eventType, []map[string]any{
			{"name": "maybe", "action": "condition", "config": map[string]any{"when": "false", "on_false": "goto", "goto": "else"}},
			{"name": "then", "action": "notify", "config": map[string]any{"title": thenTitle, "body": "x"}},
			{"name": "halt", "action": "stop", "config": map[string]any{"reason": "then done"}},
			{"name": "else", "action": "notify", "config": map[string]any{"title": elseTitle, "body": "x"}},
		})
		Expect(status).To(Equal(http.StatusOK), "body: %s", string(body))

		e.ingest([]map[string]any{
			ingestItem("bdd-cond-goto-"+suffix, "ext-1", eventType, "", map[string]any{}),
		})
		Eventually(func() int {
			return e.countNotifications(sess.client, elseTitle)
		}).WithTimeout(15*time.Second).WithPolling(200*time.Millisecond).
			Should(Equal(1), "forward goto runs the named later step")
		Expect(e.countNotifications(sess.client, thenTitle)).To(BeZero())
		e.waitForPipelineRunStatus(sess, name, "Success")
	})

	It("fails the run when when does not yield a recognizable boolean", func() {
		e := shared
		sess := e.login()
		suffix := uniqueSuffix()
		name := "bdd-cond-bad-" + suffix
		eventType := "bdd.cond.bad." + suffix
		title := "cond-bad-" + suffix

		status, body := e.saveLogicPipeline(sess, name, eventType, []map[string]any{
			{"name": "check", "action": "condition", "config": map[string]any{"when": "{{ .payload.status }}"}},
			{"name": "notify", "action": "notify", "config": map[string]any{"title": title, "body": "x"}},
		})
		Expect(status).To(Equal(http.StatusOK), "body: %s", string(body))

		e.ingest([]map[string]any{
			ingestItem("bdd-cond-bad-"+suffix, "ext-1", eventType, "", map[string]any{"status": "down"}),
		})
		e.waitForPipelineRunStatus(sess, name, "Failed")
		Expect(e.countNotifications(sess.client, title)).To(BeZero())
		Eventually(func() bool {
			return e.dlqListsPipeline(sess, name)
		}).WithTimeout(15*time.Second).WithPolling(200*time.Millisecond).
			Should(BeTrue(), "an unrecognizable condition result fails the run and is published to the DLQ")
	})
})

var _ = Describe("Pipeline: stop action", func() {
	It("ends the run as stopped without later steps or a DLQ entry", func() {
		e := shared
		sess := e.login()
		suffix := uniqueSuffix()
		name := "bdd-stop-" + suffix
		eventType := "bdd.stop." + suffix
		first := "stop-first-" + suffix
		later := "stop-later-" + suffix

		status, body := e.saveLogicPipeline(sess, name, eventType, []map[string]any{
			{"name": "first", "action": "notify", "config": map[string]any{"title": first, "body": "x"}},
			{"name": "halt", "action": "stop", "config": map[string]any{"reason": "enough"}},
			{"name": "later", "action": "notify", "config": map[string]any{"title": later, "body": "x"}},
		})
		Expect(status).To(Equal(http.StatusOK), "body: %s", string(body))

		e.ingest([]map[string]any{
			ingestItem("bdd-stop-"+suffix, "ext-1", eventType, "", map[string]any{}),
		})
		Eventually(func() int {
			return e.countNotifications(sess.client, first)
		}).WithTimeout(15*time.Second).WithPolling(200*time.Millisecond).
			Should(Equal(1), "steps before stop still run")
		e.waitForPipelineRunStatus(sess, name, "Stopped")
		Expect(e.countNotifications(sess.client, later)).To(BeZero(), "steps after stop do not run")
		Expect(e.dlqListsPipeline(sess, name)).To(BeFalse(), "a stop is not published to the DLQ")
	})
})
