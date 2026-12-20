package database

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const maxScriptDepth = 24

// ExpandScript inlines .read directives in script recursively. Relative include
// paths are resolved from baseDir and then from each included file's directory.
// It returns an error for missing includes, cycles, excessive depth, empty
// paths, or scan failures.
func ExpandScript(script, baseDir string) (string, error) {
	visited := make(map[string]struct{})
	return expandScript(script, baseDir, visited, 0)
}

func expandScript(script, baseDir string, visited map[string]struct{}, depth int) (string, error) {
	if depth > maxScriptDepth {
		return "", fmt.Errorf("sql include depth exceeds %d", maxScriptDepth)
	}
	var builder strings.Builder
	scanner := bufio.NewScanner(strings.NewReader(script))
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, ".read ") {
			builder.WriteString(line)
			builder.WriteByte('\n')
			continue
		}
		includeValue := strings.TrimSpace(strings.TrimPrefix(trimmed, ".read "))
		includeValue = strings.Trim(includeValue, `"'`)
		if includeValue == "" {
			return "", fmt.Errorf("expand sql line %d: empty .read path", lineNumber)
		}
		if !filepath.IsAbs(includeValue) {
			includeValue = filepath.Join(baseDir, includeValue)
		}
		includeValue = filepath.Clean(includeValue)
		if _, exists := visited[includeValue]; exists {
			return "", fmt.Errorf("expand sql line %d: cyclic .read for %q", lineNumber, includeValue)
		}
		visited[includeValue] = struct{}{}
		included, err := os.ReadFile(includeValue)
		if err != nil {
			return "", fmt.Errorf("expand sql line %d: read %q: %w", lineNumber, includeValue, err)
		}
		expanded, err := expandScript(string(included), filepath.Dir(includeValue), visited, depth+1)
		delete(visited, includeValue)
		if err != nil {
			return "", err
		}
		builder.WriteString(expanded)
		if !strings.HasSuffix(expanded, "\n") {
			builder.WriteByte('\n')
		}
	}
	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("scan sql script: %w", err)
	}
	return builder.String(), nil
}
