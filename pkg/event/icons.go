package event

import "strings"

// Display icons for well-known ingest sources (connector and exporter
// names). Icons are not stored on RawEvent or Event rows; the panel and
// API resolve them from Event.Source via IconForSource. Each key names a
// monochrome SVG served at /static/img/sources/<key>.svg (see IconAssetPath).
const (
	IconDefault      = "event"
	IconDemo         = "demo"
	IconDocker       = "docker"
	IconDrone        = "drone"
	IconDuplicati    = "duplicati"
	IconFireflyIII   = "fireflyiii"
	IconFlowbot      = "flowbot"
	IconGitea        = "gitea"
	IconGitHub       = "github"
	IconGrafana      = "grafana"
	IconKanboard     = "kanboard"
	IconKarakeep     = "karakeep"
	IconKomga        = "komga"
	IconMemos        = "memos"
	IconMeTube       = "metube"
	IconMiniflux     = "miniflux"
	IconN8n          = "n8n"
	IconNavidrome    = "navidrome"
	IconNetAlertX    = "netalertx"
	IconNocoDB       = "nocodb"
	IconPrometheus   = "prometheus"
	IconNUT          = "nut"
	IconSlack        = "slack"
	IconSMART        = "smart"
	IconShiori       = "shiori"
	IconSystemd      = "systemd"
	IconTransmission = "transmission"
	IconTrello       = "trello"
	IconTrilium      = "trilium"
	IconUptimeKuma   = "uptimekuma"
	IconWakapi       = "wakapi"
)

// sourceIcons maps a RawEvent/Event source to its display icon.
var sourceIcons = map[string]string{
	"demo":         IconDemo,
	"docker":       IconDocker,
	"drone":        IconDrone,
	"duplicati":    IconDuplicati,
	"fireflyiii":   IconFireflyIII,
	"flowbot":      IconFlowbot,
	"gitea":        IconGitea,
	"github":       IconGitHub,
	"grafana":      IconGrafana,
	"kanboard":     IconKanboard,
	"karakeep":     IconKarakeep,
	"komga":        IconKomga,
	"memos":        IconMemos,
	"metube":       IconMeTube,
	"miniflux":     IconMiniflux,
	"n8n":          IconN8n,
	"nut":          IconNUT,
	"navidrome":    IconNavidrome,
	"netalertx":    IconNetAlertX,
	"nocodb":       IconNocoDB,
	"prometheus":   IconPrometheus,
	"shiori":       IconShiori,
	"slack":        IconSlack,
	"smart":        IconSMART,
	"systemd":      IconSystemd,
	"transmission": IconTransmission,
	"trello":       IconTrello,
	"trilium":      IconTrilium,
	"uptimekuma":   IconUptimeKuma,
	"wakapi":       IconWakapi,
}

// IconForSource returns the display icon key for a source. Known
// connector and exporter names use the constants above; each key
// points at /static/img/sources/<key>.svg. An unknown non-empty
// source is returned as-is so a custom exporter still has a label
// (the panel then uses the default event mark). An empty source
// falls back to IconDefault.
func IconForSource(source string) string {
	source = strings.ToLower(strings.TrimSpace(source))
	if source == "" {
		return IconDefault
	}
	if icon, ok := sourceIcons[source]; ok {
		return icon
	}
	return source
}

const iconAssetPrefix = "/static/img/sources/"

// IconAssetPath returns the static URL of the monochrome SVG for a
// source. Known keys map to their own file; unknown sources use the
// default event mark so the panel always has a real graphic.
func IconAssetPath(source string) string {
	icon := IconForSource(source)
	if _, ok := sourceIcons[icon]; !ok {
		icon = IconDefault
	}
	return iconAssetPrefix + icon + ".svg"
}
