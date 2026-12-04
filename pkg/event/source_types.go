package event

// Shared ingest type strings used by both polling connectors and
// inbound webhook presets, so pkg/webhook does not import connector
// packages (and thereby pkg/config).
const (
	TypeGiteaIssueCreated        = "gitea.issue.created"
	TypeGiteaIssueClosed         = "gitea.issue.closed"
	TypeGiteaIssueReopened       = "gitea.issue.reopened"
	TypeGiteaPullRequestCreated  = "gitea.pull_request.created"
	TypeGiteaPullRequestClosed   = "gitea.pull_request.closed"
	TypeGiteaPullRequestMerged   = "gitea.pull_request.merged"
	TypeGiteaPullRequestReopened = "gitea.pull_request.reopened"

	TypeGrafanaAlertFiring   = "grafana.alert.firing"
	TypeGrafanaAlertResolved = "grafana.alert.resolved"

	TypeUptimeKumaMonitorWentDown           = "uptimekuma.monitor.went_down"
	TypeUptimeKumaMonitorRecovered          = "uptimekuma.monitor.recovered"
	TypeUptimeKumaMonitorEnteredMaintenance = "uptimekuma.monitor.entered_maintenance"
	TypeUptimeKumaMonitorLeftMaintenance    = "uptimekuma.monitor.left_maintenance"
)
