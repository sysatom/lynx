package partials

import (
	"strings"

	"github.com/sysatom/lynx/pkg/event"
)

// iconBrandColors are catalog-tile colors for Apps cards. Event-list
// source icons stay monochrome ink via SourceIconMaskStyle.
//
// Simple Icons 16.39.0 hex values are used for marks already taken
// from that set. Other entries use a published product color behind
// Lynx's existing monochrome silhouette — not a substitute official
// logo. Near-black brands are flagged so the tile stays readable in
// both themes.
var iconBrandColors = map[string]string{
	"docker":       "#6172FF", // Simple Icons 16.39.0
	"drone":        "#212121", // Simple Icons 16.39.0
	"duplicati":    "#1E3A8A", // Simple Icons 16.39.0
	"fireflyiii":   "#CD5029", // Simple Icons 16.39.0
	"gitea":        "#609926", // Simple Icons 16.39.0
	"github":       "#181717", // Simple Icons 16.39.0
	"grafana":      "#F46800", // Simple Icons 16.39.0
	"karakeep":     "#000000", // Simple Icons 16.39.0
	"n8n":          "#FF91AC", // Simple Icons 16.39.0
	"prometheus":   "#E6522C", // Simple Icons 16.39.0
	"transmission": "#D70008", // Simple Icons 16.39.0
	"trello":       "#0052CC", // Simple Icons 16.39.0
	"trilium":      "#000000", // Simple Icons 16.39.0
	"uptimekuma":   "#5CDD8B", // Simple Icons 16.39.0
	"nut":          "#B45309", // Amber power field; custom battery mark
	"navidrome":    "#0084FF", // Navidrome published brand blue; custom note mark
	"komga":        "#1976D2", // Komga site/product blue; custom book mark
	"miniflux":     "#33995E", // Miniflux product green; custom RSS mark
	"memos":        "#0F766E", // Memos product teal; custom note mark
	"smart":        "#334155", // Slate disk field; custom platter mark
	"shiori":       "#B42318", // Shiori bookmark red; custom ribbon mark
	"slack":        "#4A154B", // Simple Icons 16.39.0
	"systemd":      "#3D5A80", // Steel service field; custom unit mark
	"kanboard":     "#1D4F91", // Kanboard product blue; custom board mark
	"nocodb":       "#2491FA", // NocoDB product blue; custom grid mark
	"wakapi":       "#2A9D8F", // Wakapi product teal; custom heartbeat mark
	"netalertx":    "#C2410C", // NetAlertX product amber; custom signal mark
	"metube":       "#1D4ED8", // Distinctive blue field; not a YouTube mark
	"flowbot":      "#5B4B8A", // Flowbot purple field behind the custom hub mark
	"demo":         "#15665F", // Lynx light-theme accent
}

// SourceIconTileStyle is the inline CSS custom property for an Apps
// catalog icon tile. Empty when the source has no catalog brand color.
func SourceIconTileStyle(source string) string {
	color := IconBrandColor(source)
	if color == "" {
		return ""
	}
	return "--source-brand:" + color
}

// IconBrandColor returns the Apps catalog brand hex for a source, or
// empty when the source should keep the default tile.
func IconBrandColor(source string) string {
	return iconBrandColors[strings.ToLower(strings.TrimSpace(source))]
}

// IconBrandIsDark reports whether the catalog brand is near-black and
// should use the theme ink treatment instead of the raw hex glyph.
func IconBrandIsDark(source string) bool {
	color := IconBrandColor(source)
	if len(color) != 7 || color[0] != '#' {
		return false
	}
	r, okR := parseHexByte(color[1:3])
	g, okG := parseHexByte(color[3:5])
	b, okB := parseHexByte(color[5:7])
	if !okR || !okG || !okB {
		return false
	}
	// Relative luminance; near-black marks disappear on a dark tile.
	return (0.2126*float64(r)+0.7152*float64(g)+0.0722*float64(b))/255 < 0.18
}

func parseHexByte(s string) (int, bool) {
	if len(s) != 2 {
		return 0, false
	}
	n := 0
	for i := range 2 {
		c := s[i]
		var v int
		switch {
		case c >= '0' && c <= '9':
			v = int(c - '0')
		case c >= 'a' && c <= 'f':
			v = int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			v = int(c-'A') + 10
		default:
			return 0, false
		}
		n = n*16 + v
	}
	return n, true
}

// AppIconTileClass is the Apps catalog icon tile class list.
func AppIconTileClass(source string) string {
	if IconBrandIsDark(source) {
		return "app-card-icon-tile is-dark-brand"
	}
	return "app-card-icon-tile"
}

// SourceIconMaskStyle is the inline CSS that paints the monochrome
// source SVG via mask-image. The path always comes from IconAssetPath,
// so it stays inside /static/img/sources/.
func SourceIconMaskStyle(source string) string {
	return "--source-icon:url(" + event.IconAssetPath(source) + ")"
}

// SourceDisplayName is the visible source label. An empty source shows
// the fallback icon name so the graphic is never the only cue.
func SourceDisplayName(source string) string {
	if strings.TrimSpace(source) != "" {
		return source
	}
	return event.IconForSource(source)
}
