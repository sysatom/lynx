package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/connector/gitea"
	"github.com/sysatom/lynx/pkg/connector/grafana"
	"github.com/sysatom/lynx/pkg/connector/uptimekuma"
)

func TestValidHMAC(t *testing.T) {
	body := []byte(`{"ok":true}`)
	mac := hmac.New(sha256.New, []byte("s3cret"))
	_, _ = mac.Write(body)
	sum := hex.EncodeToString(mac.Sum(nil))

	headers := map[string]string{"X-Hub-Signature-256": "sha256=" + sum}
	get := func(k string) string { return headers[k] }
	require.True(t, ValidHMAC("s3cret", body, get))
	require.False(t, ValidHMAC("wrong", body, get))
	require.False(t, ValidHMAC("s3cret", []byte("other"), get))
	require.False(t, ValidHMAC("", body, get))

	headers = map[string]string{"X-Gitea-Signature": sum}
	require.True(t, ValidHMAC("s3cret", body, get))
	require.True(t, HasSignatureHeader(get))
	require.False(t, HasSignatureHeader(func(string) string { return "" }))
}

func TestLookupPath(t *testing.T) {
	root := map[string]any{
		"alerts": []any{
			map[string]any{"labels": map[string]any{"alertname": "DiskFull"}},
		},
	}
	require.Equal(t, "DiskFull", LookupString(root, "alerts.0.labels.alertname"))
	_, ok := LookupPath(root, "alerts.9.name")
	require.False(t, ok)
}

func TestMap_Alertmanager_OneEventPerAlert(t *testing.T) {
	body := []byte(`{
		"alerts": [
			{"status":"firing","fingerprint":"fp1","labels":{"alertname":"DiskFull","severity":"critical"},"annotations":{"summary":"disk is full"},"startsAt":"2026-12-04T08:00:00Z"},
			{"status":"resolved","fingerprint":"fp2","labels":{"alertname":"Ping"}}
		]
	}`)
	items, err := Map(Request{Preset: "alertmanager", Body: body}, MapOptions{})
	require.NoError(t, err)
	require.Len(t, items, 2)
	require.Equal(t, "alertmanager", items[0].Source)
	require.Equal(t, TypeAlertmanagerCritical, items[0].Type)
	require.Equal(t, "fp1", items[0].ExternalID)
	require.Equal(t, "disk is full", items[0].Title)
	require.NotNil(t, items[0].OccurredAt)
	require.Equal(t, TypeAlertmanagerResolved, items[1].Type)
	require.Equal(t, "fp2", items[1].ExternalID)
}

func TestMap_Alertmanager_EmptyAlerts(t *testing.T) {
	items, err := Map(Request{Preset: "alertmanager", Body: []byte(`{"alerts":[]}`)}, MapOptions{})
	require.NoError(t, err)
	require.Empty(t, items)
}

func TestMap_Grafana_UsesConnectorTypes(t *testing.T) {
	body := []byte(`{"alerts":[{"status":"firing","fingerprint":"g1","labels":{"alertname":"CPU"}}]}`)
	items, err := Map(Request{Preset: "grafana", Body: body}, MapOptions{})
	require.NoError(t, err)
	require.Equal(t, "grafana", items[0].Source)
	require.Equal(t, grafana.TypeAlertFiring, items[0].Type)
}

func TestMap_Gitea_IssueOpened(t *testing.T) {
	body := []byte(`{"action":"opened","repository":{"full_name":"o/r"},"issue":{"number":7,"title":"Bug"}}`)
	items, err := Map(Request{
		Preset: "forgejo",
		Body:   body,
		Headers: func(k string) string {
			if k == "X-Gitea-Event" {
				return "issues"
			}
			return ""
		},
	}, MapOptions{})
	require.NoError(t, err)
	require.Equal(t, "gitea", items[0].Source)
	require.Equal(t, gitea.TypeIssueCreated, items[0].Type)
	require.Contains(t, items[0].ExternalID, "o/r#issue-7")
	require.Contains(t, items[0].Title, "Bug")
}

func TestMap_UptimeKuma_Down(t *testing.T) {
	body := []byte(`{"msg":"http is down","monitor":{"id":3,"name":"http"},"heartbeat":{"status":0,"time":"2026-12-04 08:00:00"}}`)
	items, err := Map(Request{Preset: "kuma", Body: body}, MapOptions{})
	require.NoError(t, err)
	require.Equal(t, "uptimekuma", items[0].Source)
	require.Equal(t, uptimekuma.TypeMonitorWentDown, items[0].Type)
	require.Equal(t, "http is down", items[0].Title)
}

func TestMap_Generic_QueryAndPath(t *testing.T) {
	body := []byte(`{"host":"nas-01","level":"crit","text":"SMART failed","id":"s-9"}`)
	items, err := Map(Request{
		Preset: "generic",
		Body:   body,
		Query: func(k string) string {
			return map[string]string{
				"source":           "truenas",
				"severity_path":    "level",
				"title_path":       "text",
				"external_id_path": "id",
			}[k]
		},
	}, MapOptions{})
	require.NoError(t, err)
	require.Equal(t, "truenas", items[0].Source)
	require.Equal(t, "truenas.event.critical", items[0].Type)
	require.Equal(t, "SMART failed", items[0].Title)
	require.Equal(t, "s-9", items[0].ExternalID)
}

func TestMap_Generic_NativeEventsBatch(t *testing.T) {
	body := []byte(`{"events":[{"source":"demo","external_id":"1","type":"demo.ping","title":"hi","payload":{"ok":true}}]}`)
	items, err := Map(Request{Preset: "generic", Body: body}, MapOptions{})
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, "demo", items[0].Source)
	require.Equal(t, "demo.ping", items[0].Type)
	require.Equal(t, "1", items[0].ExternalID)
}

func TestNormalizePreset(t *testing.T) {
	require.Equal(t, PresetGitea, NormalizePreset("Forgejo"))
	require.Equal(t, PresetAlertmanager, NormalizePreset("prometheus"))
	require.True(t, KnownPreset("alertmanager"))
	require.False(t, KnownPreset("slack"))
}
