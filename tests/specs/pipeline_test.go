//go:build integration

package specs

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type pipelineJSON struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	Trigger struct {
		Type string `json:"type"`
	} `json:"trigger"`
}

func (e *bddEnv) savePipeline(sess *session, def map[string]any) (int, []byte) {
	return e.do(sess.client, http.MethodPost, "/api/v1/pipelines", "", sess.csrf, marshal(def))
}

func (e *bddEnv) listPipelines(sess *session) []pipelineJSON {
	status, body := e.do(sess.client, http.MethodGet, "/api/v1/pipelines", "", "", nil)
	Expect(status).To(Equal(http.StatusOK), "body: %s", string(body))
	var out struct {
		Pipelines []pipelineJSON `json:"pipelines"`
	}
	unmarshal(body, &out)
	return out.Pipelines
}

func (e *bddEnv) getHTML(sess *session, path string) (int, string) {
	status, body := e.do(sess.client, http.MethodGet, path, "", "", nil)
	return status, string(body)
}

func (e *bddEnv) waitForPipelineRunStatus(sess *session, name, label string) {
	Eventually(func() string {
		status, body := e.getHTML(sess, "/app/pipelines/"+name+"/runs")
		if status != http.StatusOK {
			return ""
		}
		return body
	}).WithTimeout(15*time.Second).WithPolling(200*time.Millisecond).
		Should(ContainSubstring(label), "pipeline %s should record a %s run", name, label)
}

func (e *bddEnv) dlqListsPipeline(sess *session, name string) bool {
	status, body := e.getHTML(sess, "/app/pipeline-dlq")
	Expect(status).To(Equal(http.StatusOK), "dlq page: %s", body)
	return strings.Contains(body, name)
}

var _ = Describe("Pipeline: notify action", func() {
	It("runs on matching RawEvents and stops when disabled", func() {
		e := shared
		sess := e.login()

		suffix := uniqueSuffix()
		name := "bdd-notify-" + suffix
		eventType := "bdd.notify." + suffix
		source := "bdd-pipeline-" + suffix

		// Actions are a closed set; unknown actions are rejected at save time.
		status, _ := e.savePipeline(sess, map[string]any{
			"name":    name + "-invalid",
			"enabled": true,
			"trigger": map[string]any{"type": eventType},
			"steps": []map[string]any{
				{"name": "bad", "action": "webhook", "config": map[string]any{}},
			},
		})
		Expect(status).To(Equal(http.StatusBadRequest), "unknown actions are rejected at save time")

		status, body := e.savePipeline(sess, map[string]any{
			"name":    name,
			"enabled": true,
			"trigger": map[string]any{"type": eventType},
			"steps": []map[string]any{
				{
					"name":   "notify",
					"action": "notify",
					"config": map[string]any{
						"title": "BDD notify {{ .payload.message }}",
						"body":  "marker={{ .payload.marker }}",
					},
				},
			},
		})
		Expect(status).To(Equal(http.StatusOK), "body: %s", string(body))

		found := false
		for _, def := range e.listPipelines(sess) {
			if def.Name == name {
				found = true
				Expect(def.Enabled).To(BeTrue())
				Expect(def.Trigger.Type).To(Equal(eventType))
			}
		}
		Expect(found).To(BeTrue(), "saved pipeline is listed")

		firstTitle := "BDD notify hello-" + suffix
		e.ingest([]map[string]any{
			ingestItem(source, "ext-1", eventType, "", map[string]any{"message": "hello-" + suffix, "marker": suffix}),
		})
		Eventually(func() bool {
			return e.countNotifications(sess.client, firstTitle) == 1
		}).WithTimeout(15*time.Second).WithPolling(200*time.Millisecond).
			Should(BeTrue(), "notify step delivers a rendered in-app notification")
		notifications, err := e.listNotifications(sess.client)
		Expect(err).NotTo(HaveOccurred())
		bodyByTitle := ""
		for _, notification := range notifications {
			if notification.Title == firstTitle {
				bodyByTitle = notification.Body
			}
		}
		Expect(bodyByTitle).To(Equal("marker="+suffix), "step templates render against the RawEvent payload")

		// Disabling the pipeline stops the action for later RawEvents.
		status, _ = e.do(sess.client, http.MethodPost, "/api/v1/pipelines/"+name+"/enabled", "", sess.csrf,
			marshal(map[string]bool{"enabled": false}))
		Expect(status).To(Equal(http.StatusOK))

		second := e.ingest([]map[string]any{
			ingestItem(source, "ext-2", eventType, "", map[string]any{"message": "again-" + suffix, "marker": suffix + "-2"}),
		})
		Eventually(func() bool {
			_, ok := e.findEvent(sess.client, second[0].RawEventID)
			return ok
		}).WithTimeout(15*time.Second).WithPolling(200*time.Millisecond).
			Should(BeTrue(), "second RawEvent is still projected while its pipeline is disabled")
		// The worker projects and then runs pipelines for the same message, so
		// give a (wrongly) enabled pipeline a window to deliver before
		// asserting that none did.
		time.Sleep(1500 * time.Millisecond)
		Expect(e.countNotifications(sess.client, "BDD notify again-"+suffix)).To(BeZero(),
			"disabled pipeline must not notify")
	})
})

var _ = Describe("Pipeline: http_request action", func() {
	It("calls the configured URL with the rendered body and headers", func() {
		e := shared
		sess := e.login()

		type recorded struct {
			method string
			header string
			body   string
		}
		received := make(chan recorded, 1)
		var once sync.Once
		receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			once.Do(func() {
				received <- recorded{method: r.Method, header: r.Header.Get("X-BDD"), body: string(body)}
			})
			w.WriteHeader(http.StatusNoContent)
		}))
		defer receiver.Close()

		suffix := uniqueSuffix()
		eventType := "bdd.http." + suffix
		status, body := e.savePipeline(sess, map[string]any{
			"name":    "bdd-http-" + suffix,
			"enabled": true,
			"trigger": map[string]any{"type": eventType},
			"steps": []map[string]any{
				{
					"name":   "call",
					"action": "http_request",
					"config": map[string]any{
						"url":     receiver.URL + "/hook",
						"method":  http.MethodPost,
						"headers": map[string]string{"X-BDD": "lynx"},
						"body":    "marker={{ .payload.marker }}",
					},
				},
			},
		})
		Expect(status).To(Equal(http.StatusOK), "body: %s", string(body))

		e.ingest([]map[string]any{
			ingestItem("bdd-http-"+suffix, "ext-1", eventType, "", map[string]any{"marker": suffix}),
		})

		var got recorded
		Eventually(received).WithTimeout(15*time.Second).Should(Receive(&got),
			"http_request step calls the receiver within 15s")
		Expect(got.method).To(Equal(http.MethodPost))
		Expect(got.header).To(Equal("lynx"))
		Expect(got.body).To(Equal("marker=" + suffix))

		Expect(receiver.URL).To(HavePrefix("http://127.0.0.1"),
			"receiver is loopback; reaching it proves the test allowlist, not a public endpoint")
	})
})
