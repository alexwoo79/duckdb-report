package version

import (
	"runtime/debug"
	"testing"
)

func TestBuildLabel(t *testing.T) {
	tests := []struct {
		name   string
		info   *debug.BuildInfo
		ok     bool
		expect string
	}{
		{
			name:   "missing build info",
			expect: "dev",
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
			expect: "abcdef0",
		},
		{
			name: "dirty working tree",
			info: &debug.BuildInfo{Settings: []debug.BuildSetting{
				{Key: "vcs.revision", Value: "1234567890"},
				{Key: "vcs.modified", Value: "true"},
			}},
			ok:     true,
			expect: "1234567-dirty",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := buildLabel(test.info, test.ok); got != test.expect {
				t.Fatalf("buildLabel() = %q, want %q", got, test.expect)
			}
		})
	}
}

func TestBuildLabel_OfficialRelease(t *testing.T) {
	previous := Channel
	t.Cleanup(func() { Channel = previous })

	Channel = "dev"
	if label := BuildLabel(); label == "" {
		t.Fatal("non-official build must expose a build label")
	}
	Channel = "official"
	if label := BuildLabel(); label != "" {
		t.Fatalf("official build label = %q, want empty", label)
	}
}
