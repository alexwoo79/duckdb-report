package main

import (
	"bytes"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	projectModule             = "github.com/alexwoo79/duckdb-report"
	maxProductionGoFileLines  = 1400
	appArchitectureSourceRoot = "."
)

func TestArchitecturePackageBoundaries(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	allowedDatabaseImports := map[string]bool{
		projectModule + "/internal/model": true,
	}
	forbiddenWorkspaceImports := map[string]bool{
		projectModule + "/internal/database": true,
		projectModule + "/internal/report":   true,
		projectModule + "/internal/runner":   true,
		projectModule + "/internal/share":    true,
		projectModule + "/internal/cli":      true,
		projectModule + "/internal/preview":  true,
	}
	allowedCLIImports := map[string]bool{
		projectModule + "/internal/cli": true,
	}

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path == root {
				return nil
			}
			switch entry.Name() {
			case ".git", "build", "docs", "example", "frontend", "skill", "testdata":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			importPath := strings.Trim(spec.Path.Value, `"`)
			if relative != "main.go" &&
				relative != "doc.go" &&
				!strings.HasPrefix(relative, "app") &&
				!strings.HasPrefix(relative, "sql_completion.go") &&
				!strings.HasPrefix(relative, "updater.go") &&
				strings.Contains(importPath, "github.com/wailsapp/") {
				t.Errorf("%s imports Wails framework inside a domain package: %s", relative, importPath)
			}
			if strings.HasPrefix(relative, "cmd/duckdb-report-cli/") {
				if strings.HasPrefix(importPath, projectModule+"/") && !allowedCLIImports[importPath] {
					t.Errorf("%s has unexpected internal import %s", relative, importPath)
				}
				continue
			}
			if !strings.HasPrefix(relative, "internal/") {
				continue
			}
			if importPath == projectModule {
				t.Errorf("%s must not import the root application package", relative)
			}
			switch {
			case strings.HasPrefix(relative, "internal/model/"):
				if strings.HasPrefix(importPath, projectModule+"/") {
					t.Errorf("%s must remain a leaf package, imports %s", relative, importPath)
				}
			case strings.HasPrefix(relative, "internal/database/"):
				if strings.HasPrefix(importPath, projectModule+"/") && !allowedDatabaseImports[importPath] {
					t.Errorf("%s has forbidden internal import %s", relative, importPath)
				}
			case strings.HasPrefix(relative, "internal/workspace/"):
				if forbiddenWorkspaceImports[importPath] {
					t.Errorf("%s has forbidden upward import %s", relative, importPath)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestArchitectureNoOversizedProductionGoFiles(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path == root {
				return nil
			}
			switch entry.Name() {
			case ".git", "build", "docs", "example", "frontend", "skill", "testdata":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		lines := countLines(data)
		if lines > maxProductionGoFileLines {
			relative, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return relErr
			}
			t.Errorf(
				"%s has %d lines; split production Go files above %d lines by capability",
				filepath.ToSlash(relative),
				lines,
				maxProductionGoFileLines,
			)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func projectRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(appArchitectureSourceRoot)
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func countLines(data []byte) int {
	if len(data) == 0 {
		return 0
	}
	lines := bytes.Count(data, []byte{'\n'})
	if data[len(data)-1] != '\n' {
		lines++
	}
	return lines
}
