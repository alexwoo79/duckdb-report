package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"
)

// CurrentFormatVersion is the workspace format written by this release.
// Existing workspaces without metadata are treated as format version zero and
// migrated forward one version at a time.
const CurrentFormatVersion = 1

type formatMetadata struct {
	FormatVersion int    `json:"formatVersion"`
	UpdatedAt     string `json:"updatedAt"`
}

type formatMigration struct {
	target int
	apply  func(*Store) error
}

var formatMigrations = []formatMigration{
	{target: 1, apply: migrateToFormatV1},
}

func migrateWorkspaceFormat(store *Store) (int, error) {
	data, err := os.ReadFile(store.FormatFile)
	if errors.Is(err, os.ErrNotExist) {
		current := 0
		for _, migration := range formatMigrations {
			if migration.target <= current {
				continue
			}
			if migration.target != current+1 {
				return 0, fmt.Errorf(
					"workspace migration gap: cannot migrate from format %d to %d",
					current,
					migration.target,
				)
			}
			if err := migration.apply(store); err != nil {
				return 0, err
			}
			current = migration.target
		}
		if current != CurrentFormatVersion {
			return 0, fmt.Errorf(
				"workspace migration incomplete: at format %d, want %d",
				current,
				CurrentFormatVersion,
			)
		}
		if err := writeFormatMetadata(store); err != nil {
			return 0, err
		}
		return current, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read workspace format: %w", err)
	}

	var metadata formatMetadata
	if err := json.Unmarshal(data, &metadata); err != nil {
		return 0, fmt.Errorf("decode workspace format: %w", err)
	}
	if metadata.FormatVersion > CurrentFormatVersion {
		return 0, fmt.Errorf(
			"workspace format version %d is newer than supported version %d",
			metadata.FormatVersion,
			CurrentFormatVersion,
		)
	}
	if metadata.FormatVersion < 1 {
		return 0, fmt.Errorf("invalid workspace format version %d", metadata.FormatVersion)
	}

	current := metadata.FormatVersion
	changed := false
	for _, migration := range formatMigrations {
		if migration.target <= current {
			continue
		}
		if migration.target != current+1 {
			return 0, fmt.Errorf(
				"workspace migration gap: cannot migrate from format %d to %d",
				current,
				migration.target,
			)
		}
		if err := migration.apply(store); err != nil {
			return 0, err
		}
		current = migration.target
		changed = true
	}
	if changed {
		if err := writeFormatMetadata(store); err != nil {
			return 0, err
		}
	}
	return current, nil
}

func migrateToFormatV1(store *Store) error {
	// Format v1 introduces explicit version metadata. Existing workspace
	// layouts remain valid and continue to create optional directories lazily.
	_ = store
	return nil
}

func writeFormatMetadata(store *Store) error {
	metadata := formatMetadata{
		FormatVersion: CurrentFormatVersion,
		UpdatedAt:     time.Now().UTC().Format(time.RFC3339),
	}
	data, err := json.MarshalIndent(metadata, "", "  ")
	if err != nil {
		return fmt.Errorf("encode workspace format: %w", err)
	}
	temporary := store.FormatFile + ".tmp-" + time.Now().Format("20060102150405.000000000")
	if err := os.WriteFile(temporary, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write workspace format: %w", err)
	}
	if err := os.Rename(temporary, store.FormatFile); err != nil {
		if _, statErr := os.Stat(store.FormatFile); statErr == nil {
			_ = os.Remove(store.FormatFile)
			if retryErr := os.Rename(temporary, store.FormatFile); retryErr == nil {
				return nil
			}
		}
		_ = os.Remove(temporary)
		return fmt.Errorf("replace workspace format: %w", err)
	}
	return nil
}
