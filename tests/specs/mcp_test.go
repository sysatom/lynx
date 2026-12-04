//go:build integration

package specs

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// mcpEnvelope is a JSON-RPC 2.0 response from the SDK Streamable HTTP
// surface. Error stays raw: auth failures return Fiber's {"error": "..."}
// shape, while JSON-RPC failures return an {code, message} object.
type mcpEnvelope struct {
	Result *mcpResult      `json:"result"`
	Error  json.RawMessage `json:"error"`

	// Raw is the unparsed body (the SDK answers some protocol errors as
	// plain text rather than a JSON-RPC envelope).
	Raw string `json:"-"`
}

// rpcError decodes the JSON-RPC error object, or nil when absent.
func (e *mcpEnvelope) rpcError() *mcpRPCError {
	if len(e.Error) == 0 {
		return nil
	}
	var rpcErr mcpRPCError
	if err := sonic.Unmarshal(e.Error, &rpcErr); err != nil {
		return nil
	}
	return &rpcErr
}

type mcpRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpResult struct {
	ProtocolVersion string `json:"protocolVersion"`
	ServerInfo      struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"serverInfo"`
	Tools []struct {
		Name string `json:"name"`
	} `json:"tools"`
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	IsError           bool           `json:"isError"`
	StructuredContent map[string]any `json:"structuredContent"`
}

// mcpRPC posts one JSON-RPC request to /mcp with the given bearer token.
func (e *bddEnv) mcpRPC(token, method string, params map[string]any) (int, mcpEnvelope) {
	payload := map[string]any{"jsonrpc": "2.0", "id": 1, "method": method}
	if params != nil {
		payload["params"] = params
	}
	raw, err := sonic.Marshal(payload)
	Expect(err).NotTo(HaveOccurred())
	req, err := http.NewRequest(http.MethodPost, e.baseURL+"/mcp", bytes.NewReader(raw))
	Expect(err).NotTo(HaveOccurred())
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := e.client.Do(req)
	Expect(err).NotTo(HaveOccurred())
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	Expect(err).NotTo(HaveOccurred())
	env := mcpEnvelope{Raw: string(body)}
	if trimmed := bytes.TrimSpace(body); len(trimmed) > 0 && trimmed[0] == '{' {
		Expect(sonic.Unmarshal(body, &env)).To(Succeed(), "body: %s", string(body))
		env.Raw = string(body)
	}
	return resp.StatusCode, env
}

func (e *bddEnv) mcpCallTool(token, tool string, args map[string]any) (int, mcpEnvelope) {
	params := map[string]any{"name": tool}
	if args != nil {
		params["arguments"] = args
	}
	return e.mcpRPC(token, "tools/call", params)
}

var _ = Describe("MCP: SDK surface with ingest-token auth", func() {
	It("lists tools, lists events, and re-runs pipelines via trigger_pipeline", func() {
		e := shared
		sess := e.login()

		// MCP requires the ingest token or a session.
		status, _ := e.mcpRPC("", "tools/list", nil)
		Expect(status).To(Equal(http.StatusUnauthorized))
		status, _ = e.do(nil, http.MethodGet, "/mcp", "", "", nil)
		Expect(status).To(Equal(http.StatusUnauthorized))
		// Authenticated GET is rejected: Streamable HTTP here is POST-only.
		status, _ = e.do(nil, http.MethodGet, "/mcp", e.ingestToken, "", nil)
		Expect(status).To(Equal(http.StatusMethodNotAllowed))

		// initialize negotiates the protocol and identifies the server.
		status, env := e.mcpRPC(e.ingestToken, "initialize", map[string]any{
			"protocolVersion": "2025-03-26",
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "lynx-bdd", "version": "0.1.0"},
		})
		Expect(status).To(Equal(http.StatusOK))
		Expect(env.rpcError()).To(BeNil())
		Expect(env.Result).NotTo(BeNil())
		Expect(env.Result.ServerInfo.Name).To(Equal("lynx"))

		// tools/list exposes exactly the Lynx tools.
		status, env = e.mcpRPC(e.ingestToken, "tools/list", nil)
		Expect(status).To(Equal(http.StatusOK))
		Expect(env.Result).NotTo(BeNil())
		names := make([]string, 0, len(env.Result.Tools))
		for _, tool := range env.Result.Tools {
			names = append(names, tool.Name)
		}
		Expect(names).To(ContainElements("list_events", "list_pipelines", "get_event", "list_pipeline_runs", "list_dlq_entries", "summarize_events", "dry_run_pipeline", "trigger_pipeline"))
		Expect(names).NotTo(ContainElement("retry_pipeline_dlq"))
		Expect(names).NotTo(ContainElement("save_pipeline"))

		// Unknown methods and tools are protocol errors, not HTTP 200 results.
		_, env = e.mcpRPC(e.ingestToken, "tools/nope", map[string]any{})
		Expect(env.rpcError() != nil || strings.Contains(env.Raw, "unsupported")).To(BeTrue(),
			"unknown method returns a protocol error, got: %s", env.Raw)
		_, env = e.mcpCallTool(e.ingestToken, "nope", nil)
		Expect(env.rpcError() != nil || (env.Result != nil && env.Result.IsError)).To(BeTrue(),
			"unknown tool returns a JSON-RPC or tool error")

		// A notify pipeline plus one ingested RawEvent: the worker delivers
		// the first notification, then an MCP trigger delivers a second.
		suffix := uniqueSuffix()
		eventType := "bdd.mcp." + suffix
		title := "BDD mcp " + suffix
		status, body := e.savePipeline(sess, map[string]any{
			"name":    "bdd-mcp-" + suffix,
			"enabled": true,
			"trigger": map[string]any{"type": eventType},
			"steps": []map[string]any{
				{
					"name":   "notify",
					"action": "notify",
					"config": map[string]any{"title": title, "body": "marker={{ .payload.marker }}"},
				},
			},
		})
		Expect(status).To(Equal(http.StatusOK), "body: %s", string(body))

		results := e.ingest([]map[string]any{
			ingestItem("bdd-mcp-"+suffix, "ext-1", eventType, "", map[string]any{"marker": suffix}),
		})
		rawID := results[0].RawEventID
		Eventually(func() bool {
			return e.countNotifications(sess.client, title) == 1
		}).WithTimeout(15*time.Second).WithPolling(200*time.Millisecond).
			Should(BeTrue(), "worker runs the pipeline for the ingested RawEvent")

		// list_events over MCP sees the projected Event.
		Eventually(func() bool {
			callStatus, callEnv := e.mcpCallTool(e.ingestToken, "list_events", nil)
			if callStatus != http.StatusOK || callEnv.Result == nil || callEnv.Result.IsError {
				return false
			}
			var out struct {
				Events []EventJSON `json:"events"`
			}
			if len(callEnv.Result.Content) == 0 ||
				sonicUnmarshal([]byte(callEnv.Result.Content[0].Text), &out) != nil {
				return false
			}
			for _, ev := range out.Events {
				if ev.RawEventID == rawID {
					return true
				}
			}
			return false
		}).WithTimeout(15*time.Second).WithPolling(200*time.Millisecond).
			Should(BeTrue(), "MCP list_events returns the projected Event")

		// get_event returns the Event and the complete RawEvent payload.
		_, env = e.mcpCallTool(e.ingestToken, "get_event", map[string]any{"raw_event_id": rawID})
		Expect(env.Result).NotTo(BeNil())
		Expect(env.Result.IsError).To(BeFalse(), "get_event: %s", env.Raw)
		Expect(env.Result.StructuredContent).To(HaveKey("event"))
		Expect(env.Result.StructuredContent).To(HaveKey("raw_event"))
		rawEvent, ok := env.Result.StructuredContent["raw_event"].(map[string]any)
		Expect(ok).To(BeTrue())
		Expect(rawEvent).To(HaveKeyWithValue("id", rawID))
		payload, ok := rawEvent["payload"].(map[string]any)
		Expect(ok).To(BeTrue(), "payload is the complete JSON object, not a preview string")
		Expect(payload).To(HaveKeyWithValue("marker", suffix))

		_, env = e.mcpCallTool(e.ingestToken, "get_event", nil)
		Expect(env.Result).NotTo(BeNil())
		Expect(env.Result.IsError).To(BeTrue())
		Expect(env.Result.Content[0].Text).To(ContainSubstring("id or raw_event_id required"))

		_, env = e.mcpCallTool(e.ingestToken, "list_pipeline_runs", map[string]any{"name": "bdd-mcp-" + suffix, "limit": 20})
		Expect(env.Result).NotTo(BeNil())
		Expect(env.Result.IsError).To(BeFalse(), "list_pipeline_runs: %s", env.Raw)
		Expect(env.Result.StructuredContent).To(HaveKey("runs"))
		runs, ok := env.Result.StructuredContent["runs"].([]any)
		Expect(ok).To(BeTrue())
		Expect(runs).NotTo(BeEmpty(), "worker records a run for the ingested RawEvent")
		firstRun, ok := runs[0].(map[string]any)
		Expect(ok).To(BeTrue())
		Expect(firstRun).To(HaveKeyWithValue("pipeline", "bdd-mcp-"+suffix))
		Expect(firstRun).To(HaveKeyWithValue("raw_event_id", rawID))
		Expect(firstRun).To(HaveKey("status"))
		Expect(firstRun).To(HaveKey("created_at"))

		_, env = e.mcpCallTool(e.ingestToken, "list_dlq_entries", map[string]any{"name": "bdd-mcp-" + suffix})
		Expect(env.Result).NotTo(BeNil())
		Expect(env.Result.IsError).To(BeFalse(), "list_dlq_entries: %s", env.Raw)
		Expect(env.Result.StructuredContent).To(HaveKey("entries"))
		Expect(env.Result.StructuredContent).To(HaveKey("has_more"))

		// trigger_pipeline reports an unknown RawEvent id as a tool error,
		// requires a pipeline name, and re-runs only that named pipeline.
		pipeName := "bdd-mcp-" + suffix
		_, env = e.mcpCallTool(e.ingestToken, "trigger_pipeline", map[string]any{"raw_event_id": "no-such-raw-event", "name": pipeName})
		Expect(env.Result).NotTo(BeNil())
		Expect(env.Result.IsError).To(BeTrue(), "unknown RawEvent id is a tool error")
		Expect(env.Result.Content).NotTo(BeEmpty())
		Expect(env.Result.Content[0].Text).To(ContainSubstring("raw event not found"))

		_, env = e.mcpCallTool(e.ingestToken, "trigger_pipeline", map[string]any{"raw_event_id": rawID})
		Expect(env.Result).NotTo(BeNil())
		Expect(env.Result.IsError).To(BeTrue(), "missing pipeline name is a tool error")
		Expect(env.Result.Content[0].Text).To(ContainSubstring("pipeline name required"))

		_, env = e.mcpCallTool(e.ingestToken, "trigger_pipeline", map[string]any{"raw_event_id": rawID, "name": "no-such-pipeline"})
		Expect(env.Result).NotTo(BeNil())
		Expect(env.Result.IsError).To(BeTrue(), "unknown pipeline is a tool error")
		Expect(env.Result.Content[0].Text).To(ContainSubstring("pipeline not found"))

		status, env = e.mcpCallTool(e.ingestToken, "trigger_pipeline", map[string]any{"raw_event_id": rawID, "name": pipeName})
		Expect(status).To(Equal(http.StatusOK))
		Expect(env.Result).NotTo(BeNil())
		Expect(env.Result.IsError).To(BeFalse())
		Expect(env.Result.StructuredContent).To(HaveKeyWithValue("ok", true))
		Expect(env.Result.StructuredContent).To(HaveKeyWithValue("raw_event_id", rawID))
		Expect(env.Result.StructuredContent).To(HaveKeyWithValue("pipeline", pipeName))

		Eventually(func() bool {
			return e.countNotifications(sess.client, title) == 2
		}).WithTimeout(15*time.Second).WithPolling(200*time.Millisecond).
			Should(BeTrue(), "MCP trigger re-runs the notify pipeline")
	})
})
