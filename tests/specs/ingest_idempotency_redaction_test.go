//go:build integration

package specs

import (
	"net/http"

	"github.com/bytedance/sonic"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Ingest: Idempotency-Key and payload redaction", func() {
	It("replays a header key without writing a second RawEvent and masks secrets before persist", func() {
		e := shared
		sess := e.login()
		before := e.health()
		suffix := uniqueSuffix()
		source := "bdd-idem-" + suffix
		eventType := "bdd.idem." + suffix
		title := "BDD idem " + suffix
		body := marshal(map[string]any{
			"events": []map[string]any{
				ingestItem(source, "ext-1", eventType, title, map[string]any{
					"Authorization": "Bearer super-secret",
					"ok":            true,
				}),
			},
		})

		status, raw := e.doHeaders(http.MethodPost, "/api/v1/ingest/events", e.ingestToken, map[string]string{
			"Idempotency-Key": "key-" + suffix,
		}, body)
		Expect(status).To(Equal(http.StatusOK), "body: %s", string(raw))
		var first struct {
			Results  []ingestResult `json:"results"`
			Replayed bool           `json:"replayed"`
		}
		unmarshal(raw, &first)
		Expect(first.Replayed).To(BeFalse())
		Expect(first.Results).To(HaveLen(1))
		Expect(first.Results[0].Created).To(BeTrue())
		rawID := first.Results[0].RawEventID
		Expect(rawID).NotTo(BeEmpty())

		status, raw = e.doHeaders(http.MethodPost, "/api/v1/ingest/events", e.ingestToken, map[string]string{
			"Idempotency-Key": "key-" + suffix,
		}, body)
		Expect(status).To(Equal(http.StatusOK), "replay body: %s", string(raw))
		var replay struct {
			Results  []ingestResult `json:"results"`
			Replayed bool           `json:"replayed"`
		}
		unmarshal(raw, &replay)
		Expect(replay.Replayed).To(BeTrue())
		Expect(replay.Results).To(HaveLen(1))
		Expect(replay.Results[0].RawEventID).To(Equal(rawID))
		Expect(e.health().RawEvents).To(Equal(before.RawEvents+1),
			"header replay must not write a second RawEvent")

		_, env := e.mcpCallTool(e.ingestToken, "get_event", map[string]any{"raw_event_id": rawID})
		Expect(env.Result).NotTo(BeNil())
		Expect(env.Result.IsError).To(BeFalse(), "get_event: %s", env.Raw)
		rawEvent, ok := env.Result.StructuredContent["raw_event"].(map[string]any)
		Expect(ok).To(BeTrue())
		payload, _ := sonic.Marshal(rawEvent["payload"])
		Expect(string(payload)).NotTo(ContainSubstring("super-secret"))
		Expect(string(payload)).To(ContainSubstring("***"))
		_ = sess
	})
})
