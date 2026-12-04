//go:build integration

package specs

import (
	"net/http"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Auth: read-only API tokens", func() {
	It("lets a read-only token read events, stats, and DLQ depth, but not ingest or trigger pipelines", func() {
		e := shared
		sess := e.login()
		status, body := e.do(sess.client, http.MethodPost, "/api/v1/tokens", "", sess.csrf, marshal(map[string]any{
			"name":  "homepage",
			"scope": "read",
		}))
		Expect(status).To(Equal(http.StatusOK), "body: %s", string(body))
		var created struct {
			ID    string `json:"id"`
			Token string `json:"token"`
			Scope string `json:"scope"`
		}
		unmarshal(body, &created)
		Expect(created.ID).NotTo(BeEmpty())
		Expect(created.Token).NotTo(BeEmpty())
		Expect(created.Scope).To(Equal("read"))

		status, body = e.do(nil, http.MethodGet, "/api/v1/events?limit=5", created.Token, "", nil)
		Expect(status).To(Equal(http.StatusOK), "events: %s", string(body))
		status, body = e.do(nil, http.MethodGet, "/api/v1/stats", created.Token, "", nil)
		Expect(status).To(Equal(http.StatusOK), "stats: %s", string(body))
		status, body = e.do(nil, http.MethodGet, "/api/v1/pipeline-dlq", created.Token, "", nil)
		Expect(status).To(Equal(http.StatusOK), "dlq: %s", string(body))
		var dlq struct {
			Depth int64 `json:"depth"`
		}
		unmarshal(body, &dlq)
		Expect(dlq.Depth).To(BeNumerically(">=", 0))

		status, _ = e.do(nil, http.MethodPost, "/api/v1/ingest/events", created.Token, "",
			marshal(map[string]any{"events": []map[string]any{ingestItem("bdd-read-token", "ext-1", "demo.ping", "ping", map[string]any{})}}))
		Expect(status).To(Equal(http.StatusForbidden), "read-only token cannot ingest")

		status, _ = e.do(nil, http.MethodPost, "/api/v1/ingest/hooks/generic?source=bdd-read-token", created.Token, "", []byte(`{"text":"hello"}`))
		Expect(status).To(Equal(http.StatusForbidden), "read-only token cannot use ingest hooks")

		status, _ = e.do(nil, http.MethodGet, "/api/v1/events", e.ingestToken, "", nil)
		Expect(status).To(Equal(http.StatusForbidden), "ingest token cannot read events")
		status, _ = e.do(nil, http.MethodGet, "/api/v1/stats", e.ingestToken, "", nil)
		Expect(status).To(Equal(http.StatusForbidden), "ingest token cannot read stats")
		status, _ = e.do(nil, http.MethodGet, "/api/v1/pipeline-dlq", e.ingestToken, "", nil)
		Expect(status).To(Equal(http.StatusForbidden), "ingest token cannot read DLQ depth")

		results := e.ingest([]map[string]any{
			ingestItem("bdd-read-token", "ext-still-works", "demo.ping", "ping", map[string]any{}),
		})
		Expect(results).NotTo(BeEmpty())
		Expect(results[0].Created).To(BeTrue())

		status, _ = e.do(sess.client, http.MethodGet, "/api/v1/events?limit=5", "", "", nil)
		Expect(status).To(Equal(http.StatusOK), "session can still read events")

		status, _ = e.do(nil, http.MethodPost, "/api/v1/events/not-a-real-id/read", created.Token, "csrf", marshal(map[string]any{}))
		Expect(status).To(BeElementOf(http.StatusUnauthorized, http.StatusForbidden))
		status, _ = e.do(nil, http.MethodGet, "/api/v1/tokens", created.Token, "", nil)
		Expect(status).To(Equal(http.StatusUnauthorized), "read-only token is not a session")
		htmlClient := &http.Client{
			Timeout: 5 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
		status, _ = e.do(htmlClient, http.MethodGet, "/app/events", created.Token, "", nil)
		Expect(status).To(BeElementOf(http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusUnauthorized))

		status, env := e.mcpRPC(created.Token, "tools/list", nil)
		Expect(status).To(Equal(http.StatusOK))
		Expect(env.Result).NotTo(BeNil())
		names := make([]string, 0, len(env.Result.Tools))
		for _, tool := range env.Result.Tools {
			names = append(names, tool.Name)
		}
		Expect(names).To(ContainElements("list_events", "list_pipelines", "get_event", "list_pipeline_runs", "list_dlq_entries", "summarize_events", "dry_run_pipeline"))
		Expect(names).NotTo(ContainElement("trigger_pipeline"))

		status, env = e.mcpCallTool(created.Token, "list_events", nil)
		Expect(status).To(Equal(http.StatusOK))
		Expect(env.rpcError()).To(BeNil())
		Expect(env.Result).NotTo(BeNil())
		Expect(env.Result.IsError).To(BeFalse())

		_, env = e.mcpCallTool(created.Token, "trigger_pipeline", map[string]any{"raw_event_id": "nope", "name": "nope"})
		Expect(env.rpcError() != nil || (env.Result != nil && env.Result.IsError)).To(BeTrue(),
			"read-only token cannot trigger pipelines, got: %s", env.Raw)

		_, env = e.mcpRPC(e.ingestToken, "tools/list", nil)
		Expect(env.Result).NotTo(BeNil())
		ingestNames := make([]string, 0, len(env.Result.Tools))
		for _, tool := range env.Result.Tools {
			ingestNames = append(ingestNames, tool.Name)
		}
		Expect(ingestNames).To(ContainElement("trigger_pipeline"))
	})
})
