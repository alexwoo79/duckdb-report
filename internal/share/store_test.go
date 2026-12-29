package share

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadStateMigratesKeepAwakePreference(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		version     int
		keepAwake   bool
		wantEnabled bool
	}{
		{
			name:        "legacy state enables keep awake",
			version:     1,
			keepAwake:   false,
			wantEnabled: true,
		},
		{
			name:        "current state preserves disabled preference",
			version:     stateVersion,
			keepAwake:   false,
			wantEnabled: false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			shareRoot := filepath.Join(t.TempDir(), "shares")
			if err := os.MkdirAll(shareRoot, 0o700); err != nil {
				t.Fatal(err)
			}
			state := fmt.Sprintf(
				`{"version":%d,"settings":{"port":41735,"keepAwake":%t},"shares":[]}`,
				test.version,
				test.keepAwake,
			)
			if err := os.WriteFile(
				filepath.Join(shareRoot, "shares.json"),
				[]byte(state),
				0o600,
			); err != nil {
				t.Fatal(err)
			}
			manager := &Manager{
				shareRoot: shareRoot,
				shares:    make(map[string]*persistedShare),
			}
			if err := manager.loadStateLocked(); err != nil {
				t.Fatalf("loadStateLocked() error = %v", err)
			}
			if manager.settings.KeepAwake != test.wantEnabled {
				t.Fatalf(
					"KeepAwake = %v, want %v",
					manager.settings.KeepAwake,
					test.wantEnabled,
				)
			}
		})
	}
}
