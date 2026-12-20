package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

const maxSQLCompletionFiles = 2_000

var sqlCompletionFileExtensions = map[string]bool{
	".csv":     true,
	".db":      true,
	".duckdb":  true,
	".json":    true,
	".jsonl":   true,
	".ndjson":  true,
	".parquet": true,
	".sql":     true,
	".tsv":     true,
	".xlsm":    true,
	".xlsx":    true,
}

// SQLParserCompletions returns lightweight parser suggestions for a query
// prefix. It is intended as a fallback for the semantic completer and has a
// three-second timeout. The application lock is released before DuckDB parses
// the request so autocomplete does not block long-running workspace actions.
func (a *App) SQLParserCompletions(query string) ([]model.SQLParserSuggestion, error) {
	a.mu.Lock()
	if a.initErr != nil {
		err := a.initErr
		a.mu.Unlock()
		return nil, err
	}
	db := a.database
	if db == nil {
		a.mu.Unlock()
		return nil, errors.New("database service is unavailable")
	}
	ctx, cancel := context.WithTimeout(a.operationContext(), 3*time.Second)
	a.mu.Unlock()
	defer cancel()
	return db.SQLParserSuggestions(ctx, query)
}

// ListSQLCompletionFiles returns slash-separated workspace-relative paths for
// directories and file types supported by SQL completion. Hidden directories
// and common build directories are skipped, symlinks are ignored, and the
// result is capped at 2,000 entries.
func (a *App) ListSQLCompletionFiles() ([]string, error) {
	a.mu.Lock()
	if a.initErr != nil {
		err := a.initErr
		a.mu.Unlock()
		return nil, err
	}
	if a.store == nil {
		a.mu.Unlock()
		return nil, errors.New("workspace store is unavailable")
	}
	root := a.store.Root
	a.mu.Unlock()
	return listSQLCompletionFiles(root)
}

func listSQLCompletionFiles(root string) ([]string, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("workspace root is empty")
	}
	files := []string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, fs.ErrPermission) {
				return nil
			}
			return walkErr
		}
		if path == root {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return fmt.Errorf("resolve completion path %q: %w", path, err)
		}
		relative = filepath.ToSlash(relative)
		if hasHiddenCompletionSegment(relative) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			if skipSQLCompletionDir(entry.Name()) {
				return filepath.SkipDir
			}
			files = append(files, relative+"/")
		} else {
			if entry.Type()&os.ModeSymlink != 0 {
				return nil
			}
			extension := strings.ToLower(filepath.Ext(entry.Name()))
			if !sqlCompletionFileExtensions[extension] {
				return nil
			}
			files = append(files, relative)
		}
		if len(files) >= maxSQLCompletionFiles {
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list sql completion files: %w", err)
	}
	sort.Strings(files)
	return files, nil
}

func hasHiddenCompletionSegment(path string) bool {
	for _, segment := range strings.Split(path, "/") {
		if strings.HasPrefix(segment, ".") {
			return true
		}
	}
	return false
}

func skipSQLCompletionDir(name string) bool {
	switch strings.ToLower(name) {
	case ".git", ".svn", "build", "dist", "node_modules":
		return true
	default:
		return false
	}
}
