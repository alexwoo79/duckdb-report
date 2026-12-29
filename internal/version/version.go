// Package version exposes the application version shared by the desktop app
// and the CLI.
package version

import (
	"runtime/debug"
	"strings"
)

// Current is the application version shown in the desktop settings UI.
const Current = "3.1.2"

// Channel is injected at release build time. Local development, snapshot, and
// workflow_dispatch builds keep the non-official default.
var Channel = "dev"

// BuildTime is injected by local Make targets as YYYYMMDD-HHMMSS.
// It remains empty for builds without a local build timestamp.
var BuildTime = ""

// IsOfficialRelease reports whether this binary was produced by the tagged
// release pipeline.
func IsOfficialRelease() bool {
	return strings.EqualFold(strings.TrimSpace(Channel), "official")
}

// BuildLabel returns identifying VCS and local build-time information for
// non-official builds. Official releases intentionally return an empty label.
func BuildLabel() string {
	if IsOfficialRelease() {
		return ""
	}
	info, ok := debug.ReadBuildInfo()
	return buildLabel(info, ok, BuildTime)
}

func buildLabel(info *debug.BuildInfo, ok bool, buildTime string) string {
	label := "dev"
	if ok && info != nil {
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
		if revision != "" {
			if len(revision) > 7 {
				revision = revision[:7]
			}
			if modified {
				revision += "-dirty"
			}
			label = revision
		}
	}
	if stamp := strings.TrimSpace(buildTime); stamp != "" {
		label += "-" + stamp
	}
	return label
}
