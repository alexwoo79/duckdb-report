// Package settings persists user preferences such as the display name, active
// workspace, and interface font size in the application configuration
// directory.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

const fileName = "settings.json"

const (
	defaultUIFontSize = 13
	minUIFontSize     = 11
	maxUIFontSize     = 17
)

// Store reads and writes application settings at a fixed JSON file path.
type Store struct {
	// Path is the JSON file used to persist application settings.
	Path string
	// DefaultWorkspace is used when the saved workspace is empty.
	DefaultWorkspace string
}

// New creates a settings store rooted at configRoot and supplies the workspace
// to use when no saved workspace is available.
func New(configRoot, defaultWorkspace string) *Store {
	return &Store{
		Path:             filepath.Join(configRoot, fileName),
		DefaultWorkspace: defaultWorkspace,
	}
}

// Load reads application settings from disk. When the settings file does not
// exist, Load returns defaults without creating the file. Empty fields and an
// out-of-range font size are normalized before returning.
func (s *Store) Load() (model.AppSettings, error) {
	data, err := os.ReadFile(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return model.AppSettings{
			DisplayName: "DuckDB Report Studio",
			Workspace:   s.DefaultWorkspace,
			UIFontSize:  defaultUIFontSize,
		}, nil
	}
	if err != nil {
		return model.AppSettings{}, fmt.Errorf("read settings: %w", err)
	}
	var value model.AppSettings
	if err := json.Unmarshal(data, &value); err != nil {
		return model.AppSettings{}, fmt.Errorf("decode settings: %w", err)
	}
	if strings.TrimSpace(value.DisplayName) == "" {
		value.DisplayName = "DuckDB Report Studio"
	}
	if strings.TrimSpace(value.Workspace) == "" {
		value.Workspace = s.DefaultWorkspace
	}
	value.UIFontSize = normalizeUIFontSize(value.UIFontSize)
	return value, nil
}

// Save validates and writes application settings atomically. It creates the
// workspace and configuration directories as needed and normalizes the UI font
// size to the supported range.
func (s *Store) Save(value model.AppSettings) error {
	value.DisplayName = strings.TrimSpace(value.DisplayName)
	value.Workspace = strings.TrimSpace(value.Workspace)
	if value.DisplayName == "" {
		return errors.New("application display name is empty")
	}
	if len([]rune(value.DisplayName)) > 80 {
		return errors.New("application display name is longer than 80 characters")
	}
	if value.Workspace == "" {
		return errors.New("workspace path is empty")
	}
	value.UIFontSize = normalizeUIFontSize(value.UIFontSize)
	absolute, err := filepath.Abs(value.Workspace)
	if err != nil {
		return fmt.Errorf("resolve workspace path: %w", err)
	}
	value.Workspace = absolute
	if err := os.MkdirAll(absolute, 0o755); err != nil {
		return fmt.Errorf("create workspace directory: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return fmt.Errorf("create settings directory: %w", err)
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}
	temporary := s.Path + ".tmp"
	if err := os.WriteFile(temporary, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write temporary settings: %w", err)
	}
	if err := os.Rename(temporary, s.Path); err != nil {
		return fmt.Errorf("replace settings: %w", err)
	}
	return nil
}

func normalizeUIFontSize(value int) int {
	if value == 0 {
		return defaultUIFontSize
	}
	if value < minUIFontSize {
		return minUIFontSize
	}
	if value > maxUIFontSize {
		return maxUIFontSize
	}
	return value
}
