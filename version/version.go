// Package version provides build-time version and buildstamp information.
package version

// Buildstamp is the UTC build time injected by the compiler, for example:
//
//	-ldflags "-X github.com/sysatom/lynx/version.Buildstamp=`date -u '+%Y-%m-%dT%H:%M:%SZ'`"
var Buildstamp = "undef"

// Buildtags is the release identity injected by the compiler, for example:
//
//	-ldflags "-X github.com/sysatom/lynx/version.Buildtags=`git describe --tags --always`"
//
// The source default is the declared product version used by plain
// `go build` / `go run` when no ldflags are set.
var Buildtags = "v0.0.0"
