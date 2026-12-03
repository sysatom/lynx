//go:build integration

package specs

import (
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/sysatom/lynx/tests/specs/fakes"
)

var _ = Describe("Connector: Transmission polling", func() {
	It("baselines silently, then projects added, completed, and removed torrents once", func() {
		e := shared
		e.requireInProcessStack()
		sess := e.login()
		e.pollConnectors()

		e.fakes.Transmission.CompleteFirst()
		e.fakes.Transmission.Add(map[string]any{
			"hashString": "def456", "name": "BDD new torrent " + uniqueSuffix(), "status": 4,
			"dateCreated": time.Now().UTC().Unix(), "doneDate": 0, "percentDone": 0.1, "totalSize": 100,
		})
		e.pollConnectors()
		completed := e.waitForType(sess.client, "transmission.torrent.completed", "completed torrent is projected")
		Expect(completed.Title).To(ContainSubstring("ubuntu.iso"))
		added := e.waitForType(sess.client, "transmission.torrent.added", "new torrent is projected")
		Expect(added.Title).To(ContainSubstring("BDD new torrent"))

		before := e.health().Events
		e.pollConnectors()
		Expect(e.health().Events).To(Equal(before), "duplicate poll creates no second Event")

		e.fakes.Transmission.RemoveHash("def456")
		e.pollConnectors()
		removed := e.waitForType(sess.client, "transmission.torrent.removed", "removed torrent is projected")
		Expect(removed.Status).To(Equal("unread"))
	})
})

var _ = Describe("Connector: Memos polling", func() {
	It("baselines silently, then projects new memos exactly once", func() {
		e := shared
		e.requireInProcessStack()
		sess := e.login()
		e.pollConnectors()

		title := "BDD memo " + uniqueSuffix()
		now := time.Now().UTC().Format(time.RFC3339)
		e.fakes.Memos.Add(map[string]any{"name": "memos/bdd1", "uid": "bdd1", "createTime": now, "content": title, "snippet": title})
		e.pollConnectors()
		ev := e.waitForEvent(sess.client, "memos.memo.created", title, "new memo is projected")
		Expect(ev.Status).To(Equal("unread"))
		before := e.health().Events
		e.pollConnectors()
		Expect(e.health().Events).To(Equal(before))
	})
})

var _ = Describe("Connector: Gitea polling", func() {
	It("baselines silently, then projects a new issue and a close transition once", func() {
		e := shared
		e.requireInProcessStack()
		sess := e.login()
		e.pollConnectors()

		title := "BDD gitea issue " + uniqueSuffix()
		now := time.Now().UTC().Format(time.RFC3339)
		e.fakes.Gitea.AddIssue(map[string]any{"id": 22, "number": 8, "title": title, "state": "open", "created_at": now})
		e.pollConnectors()
		created := e.waitForEvent(sess.client, "gitea.issue.created", title, "new issue is projected")
		Expect(created.Status).To(Equal("unread"))

		e.fakes.Gitea.SetIssueState(11, "closed", now)
		e.pollConnectors()
		closed := e.waitForType(sess.client, "gitea.issue.closed", "closed issue is projected")
		Expect(closed.Title).To(Equal("Closed: BDD baseline issue"))
		before := e.health().Events
		e.pollConnectors()
		Expect(e.health().Events).To(Equal(before))
	})
})

var _ = Describe("Connector: Shiori polling", func() {
	It("baselines silently, then projects new bookmarks exactly once", func() {
		e := shared
		e.requireInProcessStack()
		sess := e.login()
		e.pollConnectors()

		title := "BDD shiori " + uniqueSuffix()
		e.fakes.Shiori.Add(map[string]any{"id": 99, "url": "https://example.com/bdd", "title": title, "modified": time.Now().UTC().Format("2006-01-02 15:04:05")})
		e.pollConnectors()
		ev := e.waitForEvent(sess.client, "shiori.bookmark.created", title, "new bookmark is projected")
		Expect(ev.Status).To(Equal("unread"))
		before := e.health().Events
		e.pollConnectors()
		Expect(e.health().Events).To(Equal(before))
	})
})

var _ = Describe("Connector: Karakeep polling", func() {
	It("baselines silently, then projects new bookmarks exactly once", func() {
		e := shared
		e.requireInProcessStack()
		sess := e.login()
		e.pollConnectors()

		title := "BDD karakeep " + uniqueSuffix()
		e.fakes.Karakeep.Add(map[string]any{"id": "bm-bdd", "createdAt": time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), "title": title})
		e.pollConnectors()
		ev := e.waitForEvent(sess.client, "karakeep.bookmark.created", title, "new bookmark is projected")
		Expect(ev.Status).To(Equal("unread"))
		before := e.health().Events
		e.pollConnectors()
		Expect(e.health().Events).To(Equal(before))
	})
})

var _ = Describe("Connector: Kanboard polling", func() {
	It("baselines silently, then projects created, closed, and reopened tasks once", func() {
		e := shared
		e.requireInProcessStack()
		sess := e.login()
		e.pollConnectors()

		title := "BDD kanboard " + uniqueSuffix()
		e.fakes.Kanboard.AddOpen(map[string]any{"id": 43, "title": title, "date_creation": time.Now().UTC().Unix(), "project_id": 3, "is_active": true})
		e.pollConnectors()
		e.waitForEvent(sess.client, "kanboard.task.created", title, "new task is projected")

		e.fakes.Kanboard.CloseTask(41)
		e.pollConnectors()
		e.waitForType(sess.client, "kanboard.task.closed", "closed task is projected")

		e.fakes.Kanboard.ReopenTask(41)
		e.pollConnectors()
		e.waitForType(sess.client, "kanboard.task.reopened", "reopened task is projected")
		before := e.health().Events
		e.pollConnectors()
		Expect(e.health().Events).To(Equal(before))
	})
})

var _ = Describe("Connector: Firefly III polling", func() {
	It("baselines silently, then projects new transactions exactly once", func() {
		e := shared
		e.requireInProcessStack()
		sess := e.login()
		e.pollConnectors()

		title := "BDD coffee " + uniqueSuffix()
		now := time.Now().UTC().Format(time.RFC3339)
		e.fakes.Firefly.Add(map[string]any{
			"type": "transactions", "id": "53",
			"attributes": map[string]any{
				"created_at":   now,
				"transactions": []map[string]any{{"description": title, "date": now, "type": "withdrawal", "amount": "5"}},
			},
		})
		e.pollConnectors()
		ev := e.waitForEvent(sess.client, "fireflyiii.transaction.created", title, "new transaction is projected")
		Expect(ev.Status).To(Equal("unread"))
		before := e.health().Events
		e.pollConnectors()
		Expect(e.health().Events).To(Equal(before))
	})
})

var _ = Describe("Connector: Drone polling", func() {
	It("baselines silently, then projects a new running build and a later failure once", func() {
		e := shared
		e.requireInProcessStack()
		sess := e.login()
		e.pollConnectors()

		created := time.Now().UTC().Unix()
		e.fakes.Drone.Add(map[string]any{"id": 73, "number": 7, "status": "running", "created": created, "finished": 0})
		e.pollConnectors()
		e.waitForType(sess.client, "drone.build.created", "new running build is projected as created")

		e.fakes.Drone.SetBuild(73, "failure", time.Now().UTC().Unix())
		e.pollConnectors()
		e.waitForType(sess.client, "drone.build.failed", "failed build is projected")
		before := e.health().Events
		e.pollConnectors()
		Expect(e.health().Events).To(Equal(before))
	})
})

var _ = Describe("Connector: Trilium polling", func() {
	It("baselines silently, then projects new notes exactly once", func() {
		e := shared
		e.requireInProcessStack()
		sess := e.login()
		e.pollConnectors()

		title := "BDD trilium " + uniqueSuffix()
		ts := time.Now().UTC().Format("2006-01-02 15:04:05.000Z")
		e.fakes.Trilium.Add(map[string]any{"noteId": "note-bdd", "title": title, "type": "text", "utcDateCreated": ts, "utcDateModified": ts})
		e.pollConnectors()
		ev := e.waitForEvent(sess.client, "trilium.note.created", title, "new note is projected")
		Expect(ev.Status).To(Equal("unread"))
		before := e.health().Events
		e.pollConnectors()
		Expect(e.health().Events).To(Equal(before))
	})
})

var _ = Describe("Connector: NocoDB polling", func() {
	It("baselines silently, then projects new records exactly once", func() {
		e := shared
		e.requireInProcessStack()
		sess := e.login()
		e.pollConnectors()

		title := "BDD nocodb " + uniqueSuffix()
		e.fakes.NocoDB.Add(map[string]any{"Id": 3, "Title": title, "CreatedAt": time.Now().UTC().Format("2006-01-02T15:04:05.000Z")})
		e.pollConnectors()
		ev := e.waitForEvent(sess.client, "nocodb.record.created", title, "new record is projected")
		Expect(ev.Status).To(Equal("unread"))
		before := e.health().Events
		e.pollConnectors()
		Expect(e.health().Events).To(Equal(before))
	})
})

var _ = Describe("Connector: Uptime Kuma polling", func() {
	It("baselines silently, then projects down and recovery transitions once", func() {
		e := shared
		e.requireInProcessStack()
		sess := e.login()
		e.pollConnectors()

		e.fakes.UptimeKuma.SetStatus("1", 0, time.Now().UTC().Format("2006-01-02 15:04:05"))
		e.pollConnectors()
		e.waitForType(sess.client, "uptimekuma.monitor.went_down", "monitor down is projected")

		e.fakes.UptimeKuma.SetStatus("1", 1, time.Now().UTC().Format("2006-01-02 15:04:05"))
		e.pollConnectors()
		e.waitForType(sess.client, "uptimekuma.monitor.recovered", "monitor recovery is projected")
		before := e.health().Events
		e.pollConnectors()
		Expect(e.health().Events).To(Equal(before))
	})
})

var _ = Describe("Connector: NetAlertX polling", func() {
	It("baselines silently, then projects disconnect and reconnect once", func() {
		e := shared
		e.requireInProcessStack()
		sess := e.login()
		e.pollConnectors()

		e.fakes.NetAlertX.SetStatus("AA:BB:CC:DD:EE:01", "offline")
		e.pollConnectors()
		e.waitForType(sess.client, "netalertx.device.disconnected", "device disconnect is projected")

		e.fakes.NetAlertX.SetStatus("AA:BB:CC:DD:EE:01", "online")
		e.pollConnectors()
		e.waitForType(sess.client, "netalertx.device.connected", "device reconnect is projected")
		before := e.health().Events
		e.pollConnectors()
		Expect(e.health().Events).To(Equal(before))
	})
})

var _ = Describe("Connector: Wakapi polling", func() {
	It("baselines silently and does not replay the current finished day on later polls", func() {
		e := shared
		e.requireInProcessStack()
		sess := e.login()
		e.pollConnectors()
		Expect(e.countType(sess.client, "wakapi.day.summarized")).To(Equal(0), "first contact only establishes the baseline")
		e.pollConnectors()
		Consistently(func() int { return e.countType(sess.client, "wakapi.day.summarized") }).
			WithTimeout(2*time.Second).WithPolling(200*time.Millisecond).
			Should(Equal(0), "same-day re-poll does not emit a summary")
	})
})

var _ = Describe("Connector: Komga polling", func() {
	It("baselines silently, then projects new books and series exactly once", func() {
		e := shared
		e.requireInProcessStack()
		sess := e.login()
		e.pollConnectors()

		bookTitle := "BDD komga book " + uniqueSuffix()
		seriesTitle := "BDD komga series " + uniqueSuffix()
		now := time.Now().UTC().Format(time.RFC3339)
		e.fakes.Komga.AddBook(map[string]any{"id": "book-bdd", "name": bookTitle, "seriesTitle": "Example", "created": now})
		e.fakes.Komga.AddSeries(map[string]any{"id": "series-bdd", "name": seriesTitle, "created": now, "metadata": map[string]any{"title": seriesTitle}})
		e.pollConnectors()
		book := e.waitForType(sess.client, "komga.book.created", "new book is projected")
		Expect(book.Title).To(ContainSubstring("BDD komga book"))
		series := e.waitForType(sess.client, "komga.series.created", "new series is projected")
		Expect(series.Title).To(ContainSubstring("BDD komga series"))
		before := e.health().Events
		e.pollConnectors()
		Expect(e.health().Events).To(Equal(before))
	})
})

var _ = Describe("Connector: MeTube polling", func() {
	It("baselines silently, projects new finished downloads, and ignores queue rows", func() {
		e := shared
		e.requireInProcessStack()
		sess := e.login()
		e.pollConnectors()

		title := "BDD metube " + uniqueSuffix()
		e.fakes.MeTube.SetQueue([]map[string]any{{"id": "queued", "title": "Queued video", "status": "pending", "timestamp": time.Now().UTC().UnixNano()}})
		e.fakes.MeTube.AddDone(map[string]any{"id": "newVid", "title": title, "url": "https://example.com/newVid", "status": "finished", "timestamp": time.Now().UTC().UnixNano(), "error": nil})
		e.pollConnectors()
		ev := e.waitForEvent(sess.client, "metube.download.finished", title, "finished download is projected")
		Expect(ev.Status).To(Equal("unread"))
		Expect(e.countType(sess.client, "metube.download.failed")).To(Equal(0))
		before := e.health().Events
		e.pollConnectors()
		Expect(e.health().Events).To(Equal(before), "queue rows and a duplicate poll create no extra Event")
	})
})

var _ = Describe("Connector: Navidrome polling", func() {
	It("baselines silently, then projects new albums exactly once", func() {
		e := shared
		e.requireInProcessStack()
		sess := e.login()
		e.pollConnectors()

		title := "BDD navidrome " + uniqueSuffix()
		e.fakes.Navidrome.Add(map[string]any{"id": "al-bdd", "name": title, "artist": "Example", "created": time.Now().UTC().Format(time.RFC3339)})
		e.pollConnectors()
		ev := e.waitForType(sess.client, "navidrome.album.added", "new album is projected")
		Expect(ev.Title).To(Equal("Example – " + title))
		Expect(ev.Status).To(Equal("unread"))
		before := e.health().Events
		e.pollConnectors()
		Expect(e.health().Events).To(Equal(before))
	})
})

var _ = Describe("Connector: Duplicati polling", func() {
	It("baselines silently, then projects a completed and a failed backup once", func() {
		e := shared
		e.requireInProcessStack()
		sess := e.login()
		e.pollConnectors()

		e.fakes.Duplicati.UpdateJob("1", map[string]any{
			"LastBackupStarted":  time.Now().UTC().Add(-time.Minute).Format(time.RFC3339),
			"LastBackupFinished": time.Now().UTC().Format(time.RFC3339),
			"LastBackupDuration": "00:01:00.000",
		})
		e.fakes.Duplicati.UpdateJob("2", map[string]any{
			"LastBackupStarted":  time.Now().UTC().Add(-time.Minute).Format(time.RFC3339),
			"LastBackupFinished": time.Now().UTC().Format(time.RFC3339),
			"LastErrorDate":      time.Now().UTC().Format(time.RFC3339),
			"LastErrorMessage":   "Destination folder is missing",
		})
		e.pollConnectors()
		e.waitForEvent(sess.client, "duplicati.backup.completed", "Documents", "completed backup is projected")
		e.waitForEvent(sess.client, "duplicati.backup.failed", "Photos", "failed backup is projected")
		before := e.health().Events
		e.pollConnectors()
		Expect(e.health().Events).To(Equal(before))
	})
})

var _ = Describe("Connector: n8n polling", func() {
	It("baselines silently, projects terminal executions, and ignores running ones", func() {
		e := shared
		e.requireInProcessStack()
		sess := e.login()
		e.pollConnectors()

		now := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
		e.fakes.N8n.Add(map[string]any{"id": "1004", "finished": false, "mode": "webhook", "status": "running", "startedAt": now, "workflowId": "wf-1"})
		e.fakes.N8n.Add(map[string]any{"id": "1003", "finished": true, "mode": "webhook", "status": "success", "startedAt": now, "stoppedAt": now, "workflowId": "wf-1"})
		e.fakes.N8n.Add(map[string]any{"id": "1002", "finished": true, "mode": "webhook", "status": "error", "startedAt": now, "stoppedAt": now, "workflowId": "wf-1"})
		e.pollConnectors()
		e.waitForType(sess.client, "n8n.execution.succeeded", "successful execution is projected")
		e.waitForType(sess.client, "n8n.execution.failed", "failed execution is projected")
		before := e.health().Events
		e.pollConnectors()
		Expect(e.health().Events).To(Equal(before), "running executions and a duplicate poll create no extra Event")
	})
})

var _ = Describe("Connector: Grafana polling", func() {
	It("baselines an already-active alert silently, then projects resolve and a new firing once", func() {
		e := shared
		e.requireInProcessStack()
		sess := e.login()
		e.pollConnectors()

		e.fakes.Grafana.ClearAlerts()
		e.pollConnectors()
		e.waitForType(sess.client, "grafana.alert.resolved", "resolved alert is projected")

		e.fakes.Grafana.SetAlerts([]map[string]any{fakes.FiringAlert("a1b2c3d4e5f6a7b8", "HighCPU", time.Now().UTC().Format("2006-01-02T15:04:05.000Z"))})
		e.pollConnectors()
		ev := e.waitForEvent(sess.client, "grafana.alert.firing", "HighCPU", "new firing alert is projected")
		Expect(ev.Status).To(Equal("unread"))
		before := e.health().Events
		e.pollConnectors()
		Expect(e.health().Events).To(Equal(before))
	})
})

var _ = Describe("Connector: Prometheus polling", func() {
	It("baselines an already-firing alert silently, then projects resolve and a new firing once", func() {
		e := shared
		e.requireInProcessStack()
		sess := e.login()
		e.pollConnectors()

		e.fakes.Prometheus.ClearAlerts()
		e.pollConnectors()
		e.waitForType(sess.client, "prometheus.alert.resolved", "resolved alert is projected")

		e.fakes.Prometheus.SetAlerts([]map[string]any{fakes.FiringPromAlert("HighRequestLatency", time.Now().UTC().Format("2006-01-02T15:04:05.000Z"))})
		e.pollConnectors()
		ev := e.waitForEvent(sess.client, "prometheus.alert.firing", "HighRequestLatency", "new firing alert is projected")
		Expect(ev.Status).To(Equal("unread"))
		before := e.health().Events
		e.pollConnectors()
		Expect(e.health().Events).To(Equal(before))
	})
})

var _ = Describe("Connector: Flowbot polling", func() {
	It("baselines silently, then projects terminal pipeline and workflow runs once, ignoring in-progress runs", func() {
		e := shared
		e.requireInProcessStack()
		sess := e.login()
		e.pollConnectors()

		now := time.Now().UTC().Format(time.RFC3339)
		e.fakes.Flowbot.AddPipelineRun(map[string]any{"id": 11, "pipeline_name": "notify-disk", "status": 1, "created_at": now, "started_at": now})
		e.fakes.Flowbot.AddPipelineRun(map[string]any{"id": 12, "pipeline_name": "notify-disk", "status": 4, "created_at": now, "started_at": now, "completed_at": now, "error": "step failed"})
		e.fakes.Flowbot.AddPipelineRun(map[string]any{"id": 13, "pipeline_name": "notify-disk", "status": 2, "created_at": now, "started_at": now, "completed_at": now})
		e.fakes.Flowbot.AddWorkflowRun(map[string]any{"id": 4, "workflow_name": "nightly", "status": 3, "created_at": now, "started_at": now, "completed_at": now, "error": "cancelled by user"})
		e.pollConnectors()
		e.waitForType(sess.client, "flowbot.pipeline.failed", "failed pipeline run is projected")
		e.waitForType(sess.client, "flowbot.pipeline.succeeded", "successful pipeline run is projected")
		e.waitForType(sess.client, "flowbot.workflow.failed", "failed workflow run is projected")
		before := e.health().Events
		e.pollConnectors()
		Expect(e.health().Events).To(Equal(before), "in-progress runs and a duplicate poll create no extra Event")
	})
})
