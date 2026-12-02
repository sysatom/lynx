//go:build integration

package specs

import (
	"context"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/sysatom/lynx/pkg/connector/miniflux/minifluxtest"
)

var _ = Describe("Connector: Miniflux polling", func() {
	It("baselines silently, then projects new entries to Events exactly once", func() {
		e := shared
		if e.miniflux == nil || e.app == nil {
			Skip("connector spec needs the in-process stack")
		}
		sess := e.login()

		Eventually(e.miniflux.SawBaseline).WithTimeout(15 * time.Second).WithPolling(200 * time.Millisecond).
			Should(BeTrue(), "first poll establishes the silent baseline")

		title := "BDD connector entry " + uniqueSuffix()
		e.miniflux.Add(minifluxtest.Entry{ID: 9002, Title: title, PublishedAt: time.Now().UTC().Format(time.RFC3339)})
		Expect(e.app.PollConnectors(context.Background())).To(Succeed())

		var found EventJSON
		Eventually(func() bool {
			events, err := e.listEvents(sess.client)
			if err != nil {
				return false
			}
			for _, ev := range events {
				if ev.Type == "miniflux.entry.created" && ev.Title == title {
					found = ev
					return true
				}
			}
			return false
		}).WithTimeout(15*time.Second).WithPolling(200*time.Millisecond).
			Should(BeTrue(), "polled entry is projected to an Event")
		Expect(found.Severity).To(Equal("info"))
		Expect(found.Status).To(Equal("unread"))

		before := e.health().Events
		Expect(e.app.PollConnectors(context.Background())).To(Succeed(),
			"re-polling the same window is idempotent")
		Expect(e.health().Events).To(Equal(before), "duplicate poll creates no second Event")
	})
})
