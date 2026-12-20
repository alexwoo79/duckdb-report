// Package template resolves {{ variable }} placeholders for workflow, report,
// and query templates.
package template

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var variablePattern = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_.-]+)\s*\}\}`)

// ErrVariableMissing is returned when one or more placeholders have no supplied
// value.
var ErrVariableMissing = errors.New("template variable is missing")

// Resolve replaces every {{ name }} placeholder in input with params[name].
// Placeholders may contain letters, digits, underscores, dots, and hyphens.
// Missing placeholders are reported together in sorted order in an error
// wrapping [ErrVariableMissing]; an empty string supplied as a value is valid.
func Resolve(input string, params map[string]string) (string, error) {
	var missing []string
	result := variablePattern.ReplaceAllStringFunc(input, func(match string) string {
		parts := variablePattern.FindStringSubmatch(match)
		if len(parts) != 2 {
			return match
		}
		value, ok := params[parts[1]]
		if !ok {
			missing = append(missing, parts[1])
			return match
		}
		return value
	})
	if len(missing) > 0 {
		sort.Strings(missing)
		return "", fmt.Errorf("%w: %s", ErrVariableMissing, strings.Join(missing, ", "))
	}
	return result, nil
}
