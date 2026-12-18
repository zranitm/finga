package dependencies

import "runtime/debug"

// version is the build's, set at link time: -ldflags "-X finga/internal/dependencies.version=...".
var version = "dev"

// buildVersion is the version the service reports: the linked one, else the commit a plain go build recorded.
var buildVersion = func() string {
	info, _ := debug.ReadBuildInfo()
	return versionOf(version, info)
}()

// versionOf is linked unless it is dev and info names the commit, which it shortens as git describe does, -dirty if modified.
func versionOf(linked string, info *debug.BuildInfo) string {
	if linked != "dev" || info == nil {
		return linked
	}
	var commit string
	dirty := false
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			commit = s.Value[:min(len(s.Value), shortCommit)]
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	switch {
	case commit == "":
		return linked
	case dirty:
		return commit + "-dirty"
	default:
		return commit
	}
}

// shortCommit is how much of a commit names it, as the Makefile's git describe --abbrev gives it.
const shortCommit = 12
