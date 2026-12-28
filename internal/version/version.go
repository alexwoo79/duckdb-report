// Package version exposes the application version shared by the desktop app
// and the CLI.
package version

import (
	"runtime/debug"
	"strings"
)

// Current is the application version shown in the desktop settings UI.
const Current = "3.1.1"

// Channel is injected at release build time. Local development, snapshot, and
// workflow_dispatch builds keep the non-official default.
var Channel = "dev"

// IsOfficialRelease reports whether this binary was produced by the tagged
// release pipeline.
func IsOfficialRelease() bool {
	return strings.EqualFold(strings.TrimSpace(Channel), "official")
}

// BuildLabel returns identifying VCS information for non-official builds.
// Official releases intentionally return an empty label.
func BuildLabel() string {
	if IsOfficialRelease() {
		return ""
	}
	info, ok := debug.ReadBuildInfo()
	return buildLabel(info, ok)
}

func buildLabel(info *debug.BuildInfo, ok bool) string {
	if !ok || info == nil {
		return "dev"
	}
	revision := ""
	modified := false
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = strings.TrimSpace(setting.Value)
		case "vcs.modified":
			modified = strings.EqualFold(strings.TrimSpace(setting.Value), "true")
		}
	}
	if revision == "" {
		return "dev"
	}
	if len(revision) > 7 {
		revision = revision[:7]
	}
	if modified {
		revision += "-dirty"
	}
	return revision
}
