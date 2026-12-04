// Package version reports the version of the running Lynx build.
package version

import (
	"runtime/debug"
	"strings"
)

// Version is the release version (for example "v0.2.0") injected at build
// time with -ldflags "-X github.com/sysatom/lynx/pkg/version.Version=v0.2.0".
// It stays empty in ordinary development builds.
var Version string

// String returns the version to show operators. A release build reports
// its injected Version; any other build reports "dev" plus the short VCS
// revision stamped into the binary by the Go toolchain, so a homelab
// install can always be matched back to a commit.
func String() string {
	if v := strings.TrimSpace(Version); v != "" && v != "dev" {
		return v
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "dev"
	}
	rev := buildSetting(info, "vcs.revision")
	if rev == "" {
		return "dev"
	}
	if len(rev) > 12 {
		rev = rev[:12]
	}
	if buildSetting(info, "vcs.modified") == "true" {
		return "dev+" + rev + "-dirty"
	}
	return "dev+" + rev
}

func buildSetting(info *debug.BuildInfo, key string) string {
	for _, s := range info.Settings {
		if s.Key == key {
			return s.Value
		}
	}
	return ""
}
