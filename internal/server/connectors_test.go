package server

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/config"
)

// allConnectorsConfig enables every polling connector with the
// smallest config its constructor accepts.
func allConnectorsConfig() config.Config {
	cfg := config.Default()
	polling := config.ConnectorConfig{Enabled: true, Endpoint: "http://example:8080"}
	cfg.Connectors.Miniflux = config.MinifluxConfig{ConnectorConfig: polling, APIKey: "k"}
	cfg.Connectors.Transmission = config.TransmissionConfig{ConnectorConfig: polling}
	cfg.Connectors.Memos = config.MemosConfig{ConnectorConfig: polling, Token: "t"}
	cfg.Connectors.Gitea = config.GiteaConfig{ConnectorConfig: polling, Token: "t", Repos: []string{"o/r"}}
	cfg.Connectors.Shiori = config.ShioriConfig{ConnectorConfig: polling, Username: "u", Password: "p"}
	cfg.Connectors.Karakeep = config.KarakeepConfig{ConnectorConfig: polling, APIKey: "k"}
	cfg.Connectors.Kanboard = config.KanboardConfig{ConnectorConfig: polling, Token: "t", ProjectID: 1}
	cfg.Connectors.FireflyIII = config.FireflyIIIConfig{ConnectorConfig: polling, Token: "t"}
	cfg.Connectors.Drone = config.DroneConfig{ConnectorConfig: polling, Token: "t", Repos: []string{"o/r"}}
	cfg.Connectors.Trilium = config.TriliumConfig{ConnectorConfig: polling, Token: "t"}
	cfg.Connectors.NocoDB = config.NocoDBConfig{ConnectorConfig: polling, Token: "t", TableID: "tbl1"}
	cfg.Connectors.UptimeKuma = config.UptimeKumaConfig{ConnectorConfig: polling}
	cfg.Connectors.NetAlertX = config.NetAlertXConfig{ConnectorConfig: polling, Token: "t"}
	cfg.Connectors.Wakapi = config.WakapiConfig{ConnectorConfig: polling, APIKey: "k"}
	cfg.Connectors.Komga = config.KomgaConfig{ConnectorConfig: polling, APIKey: "k"}
	cfg.Connectors.MeTube = config.MeTubeConfig{ConnectorConfig: polling}
	cfg.Connectors.Navidrome = config.NavidromeConfig{ConnectorConfig: polling, Username: "u", APIKey: "k"}
	cfg.Connectors.Duplicati = config.DuplicatiConfig{ConnectorConfig: polling, Password: "p"}
	cfg.Connectors.N8n = config.N8nConfig{ConnectorConfig: polling, APIKey: "k"}
	cfg.Connectors.Grafana = config.GrafanaConfig{ConnectorConfig: polling, Token: "t"}
	cfg.Connectors.Prometheus = config.PrometheusConfig{ConnectorConfig: polling}
	cfg.Connectors.Flowbot = config.FlowbotConfig{ConnectorConfig: polling, Token: "t"}
	return cfg
}

func TestBuildConnectors_AllPollingConnectorsAndEventTypes(t *testing.T) {
	connectors, entries, err := buildConnectors(allConnectorsConfig())
	require.NoError(t, err)

	names := make([]string, 0, len(connectors))
	for _, c := range connectors {
		names = append(names, c.Name())
	}
	// Twenty-two polling connectors; GitHub stays on its webhook path,
	// so it is not built here.
	require.ElementsMatch(t, []string{
		"miniflux", "transmission", "memos", "gitea", "shiori", "karakeep",
		"kanboard", "fireflyiii", "drone", "trilium", "nocodb",
		"uptimekuma", "netalertx", "wakapi",
		"komga", "metube", "navidrome", "duplicati", "n8n",
		"grafana", "prometheus", "flowbot",
	}, names)

	types := map[string]bool{}
	for _, e := range entries {
		types[e.Type] = true
	}
	for _, want := range []string{
		// Built-in (demo, Docker exporter, GitHub webhook).
		"demo.ping",
		"docker.container.created", "docker.container.started",
		"docker.container.died", "docker.container.oom_killed",
		"systemd.unit.failed", "systemd.unit.recovered", "systemd.unit.changed",
		"nut.ups.on_battery", "nut.ups.online", "nut.ups.low_battery", "nut.ups.runtime_low",
		"smart.disk.failed", "smart.disk.recovered", "smart.disk.prefail",
		"smart.disk.temperature_high", "smart.disk.temperature_recovered",
		"github.issue.opened", "github.issue.closed", "github.issue.reopened",
		"github.issue.deleted",
		"github.repo.pushed",
		"github.pull_request.opened", "github.pull_request.closed",
		"github.pull_request.merged", "github.pull_request.reopened",
		"github.pull_request.approved", "github.pull_request.changes_requested",
		"github.release.published", "github.release.unpublished", "github.release.deleted",
		"github.branch.created", "github.branch.deleted",
		"github.tag.created", "github.tag.deleted",
		"github.repo.forked", "github.repo.created", "github.repo.deleted",
		"github.repo.archived", "github.repo.unarchived",
		"github.repo.publicized", "github.repo.privatized",
		"github.repo.renamed", "github.repo.transferred",
		"github.discussion.created", "github.discussion.closed",
		"github.discussion.reopened", "github.discussion.deleted",
		"github.discussion.answered",
		// Polling connectors.
		"miniflux.entry.created",
		"transmission.torrent.added", "transmission.torrent.completed", "transmission.torrent.removed",
		"memos.memo.created",
		"gitea.issue.created", "gitea.issue.closed", "gitea.issue.reopened",
		"gitea.pull_request.created", "gitea.pull_request.closed", "gitea.pull_request.merged", "gitea.pull_request.reopened",
		"shiori.bookmark.created",
		"karakeep.bookmark.created",
		"kanboard.task.created", "kanboard.task.closed", "kanboard.task.reopened",
		"fireflyiii.transaction.created",
		"drone.build.created", "drone.build.started", "drone.build.succeeded", "drone.build.failed",
		"drone.build.errored", "drone.build.killed", "drone.build.skipped", "drone.build.declined",
		"trilium.note.created",
		"nocodb.record.created",
		"uptimekuma.monitor.went_down", "uptimekuma.monitor.recovered",
		"uptimekuma.monitor.entered_maintenance", "uptimekuma.monitor.left_maintenance",
		"netalertx.device.connected", "netalertx.device.disconnected",
		"wakapi.day.summarized",
		"komga.book.created", "komga.series.created",
		"metube.download.finished", "metube.download.failed",
		"navidrome.album.added",
		"duplicati.backup.completed", "duplicati.backup.failed",
		"n8n.execution.succeeded", "n8n.execution.failed", "n8n.execution.canceled",
		"grafana.alert.firing", "grafana.alert.resolved",
		"prometheus.alert.firing", "prometheus.alert.resolved",
		"flowbot.pipeline.succeeded", "flowbot.pipeline.failed", "flowbot.pipeline.canceled",
		"flowbot.workflow.succeeded", "flowbot.workflow.failed",
	} {
		require.True(t, types[want], "catalog is missing event type %s", want)
	}
}
