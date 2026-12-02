//go:build integration

package specs

import (
	"net/http"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type healthJSON struct {
	RawEvents int64 `json:"raw_events"`
	Events    int64 `json:"events"`
}

func (e *bddEnv) health() healthJSON {
	status, body := e.do(nil, http.MethodGet, "/healthz", "", "", nil)
	Expect(status).To(Equal(http.StatusOK), "body: %s", string(body))
	var out healthJSON
	unmarshal(body, &out)
	return out
}

var _ = Describe("Ingest: RawEvent persistence and Event projection", func() {
	It("persists RawEvents idempotently and projects each to a 1:1 Event", func() {
		e := shared
		sess := e.login()
		before := e.health()

		suffix := uniqueSuffix()
		source := "bdd-" + suffix
		eventType := "bdd.projection." + suffix
		title := "BDD projection " + suffix

		// Ingest requires a valid bearer token.
		status, _ := e.do(nil, http.MethodPost, "/api/v1/ingest/events", "", "",
			marshal(map[string]any{"events": []map[string]any{ingestItem(source, "ext-1", eventType, title, map[string]any{"message": "hello"})}}))
		Expect(status).To(Equal(http.StatusUnauthorized))
		status, _ = e.do(nil, http.MethodPost, "/api/v1/ingest/events", "not-a-real-token", "",
			marshal(map[string]any{"events": []map[string]any{ingestItem(source, "ext-1", eventType, title, map[string]any{"message": "hello"})}}))
		Expect(status).To(Equal(http.StatusUnauthorized))

		// Malformed and invalid batches are rejected before anything persists.
		status, _ = e.do(nil, http.MethodPost, "/api/v1/ingest/events", e.ingestToken, "", []byte(`{"events": [`))
		Expect(status).To(Equal(http.StatusBadRequest))
		status, _ = e.do(nil, http.MethodPost, "/api/v1/ingest/events", e.ingestToken, "",
			marshal(map[string]any{"events": []map[string]any{}}))
		Expect(status).To(Equal(http.StatusBadRequest))
		status, _ = e.do(nil, http.MethodPost, "/api/v1/ingest/events", e.ingestToken, "",
			marshal(map[string]any{"events": []map[string]any{ingestItem(source, "", eventType, title, map[string]any{})}}))
		Expect(status).To(Equal(http.StatusBadRequest), "missing external_id must be rejected")

		// A two-item batch: one with an explicit title, one relying on the
		// Catalog default for demo.ping.
		results := e.ingest([]map[string]any{
			ingestItem(source, "ext-1", eventType, title, map[string]any{"message": "hello", "marker": suffix}),
			ingestItem(source, "ext-2", "demo.ping", "", map[string]any{}),
		})
		Expect(results[0].Created).To(BeTrue())
		Expect(results[1].Created).To(BeTrue())
		Expect(results[0].RawEventID).NotTo(BeEmpty())
		Expect(results[1].RawEventID).NotTo(BeEmpty())
		Expect(results[0].RawEventID).NotTo(Equal(results[1].RawEventID))

		// Re-ingesting the same (source, external_id) returns the original
		// RawEvent without creating a duplicate.
		duplicate := e.ingest([]map[string]any{
			ingestItem(source, "ext-1", eventType, title, map[string]any{"message": "hello", "marker": suffix}),
		})
		Expect(duplicate[0].Created).To(BeFalse())
		Expect(duplicate[0].RawEventID).To(Equal(results[0].RawEventID))
		Expect(e.health().RawEvents).To(Equal(before.RawEvents+2),
			"exactly the two unique RawEvents persist; the duplicate adds none")

		// The outbox worker projects each RawEvent to an Event asynchronously.
		var projected EventJSON
		Eventually(func() bool {
			var ok bool
			projected, ok = e.findEvent(sess.client, results[0].RawEventID)
			return ok
		}).WithTimeout(15*time.Second).WithPolling(200*time.Millisecond).
			Should(BeTrue(), "ingested RawEvent is projected to an Event")
		Expect(projected.Type).To(Equal(eventType))
		Expect(projected.Title).To(Equal(title), "explicit ingest title wins over the Catalog template")
		Expect(projected.Severity).To(Equal("info"))
		Expect(projected.Status).To(Equal("unread"))

		var catalogued EventJSON
		Eventually(func() bool {
			var ok bool
			catalogued, ok = e.findEvent(sess.client, results[1].RawEventID)
			return ok
		}).WithTimeout(15*time.Second).WithPolling(200*time.Millisecond).
			Should(BeTrue(), "catalogued RawEvent is projected to an Event")
		Expect(catalogued.Type).To(Equal("demo.ping"))
		Expect(catalogued.Title).To(Equal("Ping"), "Catalog title template applies when ingest sends no title")

		// Projection stays 1:1 even though ext-1 was ingested twice, and the
		// projected Events are counted by /healthz.
		Eventually(func() bool {
			events, err := e.listEvents(sess.client)
			if err != nil {
				return false
			}
			count := 0
			for _, ev := range events {
				if ev.RawEventID == results[0].RawEventID {
					count++
				}
			}
			return count == 1 && e.health().Events >= before.Events+2
		}).WithTimeout(15*time.Second).WithPolling(200*time.Millisecond).
			Should(BeTrue(), "exactly one Event per RawEvent, counted by /healthz")
	})
})
