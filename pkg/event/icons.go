package event

import "strings"

// Display icons for well-known ingest sources (connector and exporter
// names). Icons are not stored on RawEvent or Event rows; the panel and
// API resolve them from Event.Source via IconForSource.
const (
	IconDefault      = "event"
	IconDemo         = "demo"
	IconDocker       = "docker"
	IconDrone        = "drone"
	IconFireflyIII   = "fireflyiii"
	IconGitea        = "gitea"
	IconGitHub       = "github"
	IconKanboard     = "kanboard"
	IconKarakeep     = "karakeep"
	IconMemos        = "memos"
	IconMiniflux     = "miniflux"
	IconNetAlertX    = "netalertx"
	IconNocoDB       = "nocodb"
	IconShiori       = "shiori"
	IconTransmission = "transmission"
	IconTrilium      = "trilium"
	IconUptimeKuma   = "uptimekuma"
	IconWakapi       = "wakapi"
)

// sourceIcons maps a RawEvent/Event source to its display icon.
var sourceIcons = map[string]string{
	"demo":         IconDemo,
	"docker":       IconDocker,
	"drone":        IconDrone,
	"fireflyiii":   IconFireflyIII,
	"gitea":        IconGitea,
	"github":       IconGitHub,
	"kanboard":     IconKanboard,
	"karakeep":     IconKarakeep,
	"memos":        IconMemos,
	"miniflux":     IconMiniflux,
	"netalertx":    IconNetAlertX,
	"nocodb":       IconNocoDB,
	"shiori":       IconShiori,
	"transmission": IconTransmission,
	"trilium":      IconTrilium,
	"uptimekuma":   IconUptimeKuma,
	"wakapi":       IconWakapi,
}

// IconForSource returns the display icon for a source. Known connector
// and exporter names use the constants above. An unknown non-empty
// source is returned as-is so a custom exporter still has a label.
// An empty source falls back to IconDefault.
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
