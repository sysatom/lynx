package webhook

import (
	"github.com/sysatom/lynx/pkg/connector/gitea"
	"github.com/sysatom/lynx/pkg/connector/grafana"
	"github.com/sysatom/lynx/pkg/connector/uptimekuma"
	"github.com/sysatom/lynx/pkg/event"
)

// Types used when a webhook mapper cannot reuse a polling-connector type.
const (
	TypeAlertmanagerInfo     = "alertmanager.alert.info"
	TypeAlertmanagerWarning  = "alertmanager.alert.warning"
	TypeAlertmanagerError    = "alertmanager.alert.error"
	TypeAlertmanagerCritical = "alertmanager.alert.critical"
	TypeAlertmanagerResolved = "alertmanager.alert.resolved"
	TypeGiteaPushed          = "gitea.repo.pushed"
	TypeGiteaRelease         = "gitea.release.published"
	TypeUptimeKumaEvent      = "uptimekuma.monitor.event"
	TypeWebhookEvent         = "webhook.event"
)

// CatalogEntries are type catalog rows for inbound webhook presets.
// Overlapping Gitea, Grafana, and Uptime Kuma types match the polling
// connectors so Event severity stays consistent.
func CatalogEntries() []event.TypeCatalogEntry {
	return []event.TypeCatalogEntry{
		{Type: TypeAlertmanagerInfo, TitleTemplate: "Alert", Severity: event.SeverityInfo},
		{Type: TypeAlertmanagerWarning, TitleTemplate: "Alert", Severity: event.SeverityWarning},
		{Type: TypeAlertmanagerError, TitleTemplate: "Alert", Severity: event.SeverityError},
		{Type: TypeAlertmanagerCritical, TitleTemplate: "Alert", Severity: event.SeverityCritical},
		{Type: TypeAlertmanagerResolved, TitleTemplate: "Alert resolved", Severity: event.SeverityInfo},
		{Type: TypeGiteaPushed, TitleTemplate: "Pushed", Severity: event.SeverityInfo},
		{Type: TypeGiteaRelease, TitleTemplate: "Release published", Severity: event.SeverityInfo},
		{Type: TypeUptimeKumaEvent, TitleTemplate: "Monitor update", Severity: event.SeverityInfo},
		{Type: TypeWebhookEvent, TitleTemplate: "Webhook", Severity: event.SeverityInfo},
		{Type: "webhook.event.info", TitleTemplate: "Webhook", Severity: event.SeverityInfo},
		{Type: "webhook.event.warning", TitleTemplate: "Webhook", Severity: event.SeverityWarning},
		{Type: "webhook.event.error", TitleTemplate: "Webhook", Severity: event.SeverityError},
		{Type: "webhook.event.critical", TitleTemplate: "Webhook", Severity: event.SeverityCritical},
		{Type: gitea.TypeIssueCreated, Severity: event.SeverityInfo},
		{Type: gitea.TypeIssueClosed, Severity: event.SeverityInfo},
		{Type: gitea.TypeIssueReopened, Severity: event.SeverityInfo},
		{Type: gitea.TypePullRequestCreated, Severity: event.SeverityInfo},
		{Type: gitea.TypePullRequestClosed, Severity: event.SeverityInfo},
		{Type: gitea.TypePullRequestMerged, Severity: event.SeverityInfo},
		{Type: gitea.TypePullRequestReopened, Severity: event.SeverityInfo},
		{Type: grafana.TypeAlertFiring, Severity: event.SeverityWarning},
		{Type: grafana.TypeAlertResolved, Severity: event.SeverityInfo},
		{Type: uptimekuma.TypeMonitorWentDown, Severity: event.SeverityCritical},
		{Type: uptimekuma.TypeMonitorRecovered, Severity: event.SeverityInfo},
		{Type: uptimekuma.TypeMonitorEnteredMaintenance, Severity: event.SeverityWarning},
		{Type: uptimekuma.TypeMonitorLeftMaintenance, Severity: event.SeverityInfo},
	}
}
