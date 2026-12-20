package workspace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewWritesCurrentFormatMetadata(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store, err := New(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if store.FormatVersion != CurrentFormatVersion {
		t.Fatalf("FormatVersion = %d, want %d", store.FormatVersion, CurrentFormatVersion)
	}
	metadata := readTestFormatMetadata(t, store.FormatFile)
	if metadata.FormatVersion != CurrentFormatVersion {
		t.Fatalf("persisted FormatVersion = %d, want %d", metadata.FormatVersion, CurrentFormatVersion)
	}
	if metadata.UpdatedAt == "" {
		t.Fatal("persisted UpdatedAt is empty")
	}
	for _, directory := range []string{store.Data, store.SQL, store.Templates, store.Workflows, store.Runs} {
		if info, statErr := os.Stat(directory); statErr != nil || !info.IsDir() {
			t.Fatalf("standard workspace directory %q was not created: %v", directory, statErr)
		}
	}
}

func TestOpenMigratesLegacyWorkspaceWithoutMetadata(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	userFile := filepath.Join(root, "notes.txt")
	if err := os.WriteFile(userFile, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}

	store, err := Open(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if store.FormatVersion != CurrentFormatVersion {
		t.Fatalf("FormatVersion = %d, want %d", store.FormatVersion, CurrentFormatVersion)
	}
	if _, err := os.Stat(store.FormatFile); err != nil {
		t.Fatalf("format metadata was not written: %v", err)
	}
	data, err := os.ReadFile(userFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "keep me" {
		t.Fatalf("legacy user file changed to %q", data)
	}
}

func TestOpenRejectsNewerWorkspaceFormat(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	formatPath := filepath.Join(root, "workspace.format.json")
	data, err := json.Marshal(formatMetadata{
		FormatVersion: CurrentFormatVersion + 1,
		UpdatedAt:     "2026-12-20T00:00:00Z",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(formatPath, data, 0o644); err != nil {
		t.Fatal(err)
	}

	_, err = Open(root, nil)
	if err == nil {
		t.Fatal("expected newer workspace format to fail")
	}
	if !strings.Contains(err.Error(), "newer than supported") {
		t.Fatalf("Open() error = %v", err)
	}
}

func TestOpenAcceptsCurrentWorkspaceFormat(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if _, err := New(root, nil); err != nil {
		t.Fatal(err)
	}
	store, err := Open(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if store.FormatVersion != CurrentFormatVersion {
		t.Fatalf("FormatVersion = %d, want %d", store.FormatVersion, CurrentFormatVersion)
	}
}

func readTestFormatMetadata(t *testing.T, path string) formatMetadata {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var metadata formatMetadata
	if err := json.Unmarshal(data, &metadata); err != nil {
		t.Fatal(err)
	}
	return metadata
}
