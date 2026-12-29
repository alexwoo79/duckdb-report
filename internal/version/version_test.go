package version

import (
	"runtime/debug"
	"strings"
	"testing"
)

func TestBuildLabel(t *testing.T) {
	tests := []struct {
		name   string
		info   *debug.BuildInfo
		ok     bool
		time   string
		expect string
	}{
		{
			name:   "missing build info",
			expect: "dev",
		},
		{
			name:   "missing build info with local build time",
			time:   "20261229-085530",
			expect: "dev-20261229-085530",
		},
		{
			name:   "missing revision",
			info:   &debug.BuildInfo{},
			ok:     true,
			expect: "dev",
		},
		{
			name: "short clean revision",
			info: &debug.BuildInfo{Settings: []debug.BuildSetting{
				{Key: "vcs.revision", Value: "abcdef0123456789"},
				{Key: "vcs.modified", Value: "false"},
			}},
			ok:     true,
			time:   "20261229-085530",
			expect: "abcdef0-20261229-085530",
		},
		{
			name: "dirty working tree",
			info: &debug.BuildInfo{Settings: []debug.BuildSetting{
				{Key: "vcs.revision", Value: "1234567890"},
				{Key: "vcs.modified", Value: "true"},
			}},
			ok:     true,
			time:   "20261229-085530",
			expect: "1234567-dirty-20261229-085530",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := buildLabel(test.info, test.ok, test.time); got != test.expect {
				t.Fatalf("buildLabel() = %q, want %q", got, test.expect)
			}
		})
	}
}

func TestBuildLabel_OfficialRelease(t *testing.T) {
	previous := Channel
	previousTime := BuildTime
	t.Cleanup(func() {
		Channel = previous
		BuildTime = previousTime
	})

	Channel = "dev"
	BuildTime = "20261229-085530"
	if label := BuildLabel(); !strings.Contains(label, BuildTime) {
		t.Fatalf("non-official build label = %q, want local build time", label)
	}
	Channel = "official"
	if label := BuildLabel(); label != "" {
		t.Fatalf("official build label = %q, want empty", label)
	}
}
