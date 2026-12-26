package querypage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/alexwoo79/duckdb-report/internal/database"
	"github.com/alexwoo79/duckdb-report/internal/model"
)

const (
	// DefaultOptionLimit bounds automatically loaded select options.
	DefaultOptionLimit = 500
	maxOptionLimit     = 5000
)

// ValidateOptionColumn checks that value is a safe dotted column reference
// with a table relation, such as contracts.status or main.contracts.status.
func ValidateOptionColumn(value string) error {
	_, err := parseOptionColumn(value)
	return err
}

// LoadDistinctColumnValues returns sorted, distinct non-empty values from a
// workspace database column. At most limit values are returned.
func LoadDistinctColumnValues(
	ctx context.Context,
	db *database.Service,
	column string,
	limit int,
) ([]string, error) {
	if db == nil {
		return nil, errors.New("数据库服务不可用")
	}
	limit = normalizeOptionLimit(limit)
	query, err := buildDistinctColumnQuery(column, limit+1)
	if err != nil {
		return nil, err
	}
	result, err := db.Query(ctx, query, limit+1)
	if err != nil {
		return nil, fmt.Errorf("读取来源列 %s 的去重值: %w", column, err)
	}
	return extractDistinctValues(result, limit), nil
}

// LoadDistinctColumnValuesFromSnapshot returns sorted, distinct non-empty
// values from a read-only DuckDB snapshot and its attached catalogs.
func LoadDistinctColumnValuesFromSnapshot(
	ctx context.Context,
	path string,
	column string,
	limit int,
	attachments []database.ReadOnlyAttachment,
) ([]string, error) {
	limit = normalizeOptionLimit(limit)
	query, err := buildDistinctColumnQuery(column, limit+1)
	if err != nil {
		return nil, err
	}
	result, err := database.QueryReadOnlyFileWithAttachments(
		ctx,
		path,
		query,
		limit+1,
		nil,
		attachments,
	)
	if err != nil {
		return nil, fmt.Errorf("从分享快照读取来源列 %s 的去重值: %w", column, err)
	}
	return extractDistinctValues(result, limit), nil
}

func normalizeOptionLimit(limit int) int {
	if limit <= 0 {
		return DefaultOptionLimit
	}
	if limit > maxOptionLimit {
		return maxOptionLimit
	}
	return limit
}

func buildDistinctColumnQuery(column string, fetchLimit int) (string, error) {
	parts, err := parseOptionColumn(column)
	if err != nil {
		return "", err
	}
	relationParts := make([]string, 0, len(parts)-1)
	for _, part := range parts[:len(parts)-1] {
		relationParts = append(relationParts, quoteSQLIdentifier(part))
	}
	columnExpression := "source." + quoteSQLIdentifier(parts[len(parts)-1])
	return fmt.Sprintf(
		`SELECT DISTINCT CAST(%s AS VARCHAR) AS value
FROM %s AS source
WHERE %s IS NOT NULL
  AND TRIM(CAST(%s AS VARCHAR)) <> ''
ORDER BY value
LIMIT %d`,
		columnExpression,
		strings.Join(relationParts, "."),
		columnExpression,
		columnExpression,
		fetchLimit,
	), nil
}

func extractDistinctValues(result model.QueryResult, limit int) []string {
	values := make([]string, 0, min(len(result.Rows), limit))
	seen := make(map[string]struct{}, len(result.Rows))
	for _, row := range result.Rows {
		if len(row) == 0 || row[0] == nil {
			continue
		}
		value := strings.TrimSpace(fmt.Sprint(row[0]))
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		if len(values) >= limit {
			break
		}
		seen[value] = struct{}{}
		values = append(values, value)
	}
	return values
}

func parseOptionColumn(value string) ([]string, error) {
	input := strings.TrimSpace(value)
	if input == "" {
		return nil, errors.New("来源列不能为空")
	}
	parts := make([]string, 0, 4)
	index := 0
	for index < len(input) {
		index = skipOptionColumnSpaces(input, index)
		if index >= len(input) {
			break
		}
		var part string
		var err error
		if input[index] == '"' {
			part, index, err = readQuotedIdentifier(input, index)
		} else {
			part, index, err = readUnquotedIdentifier(input, index)
		}
		if err != nil {
			return nil, optionColumnFormatError(input)
		}
		parts = append(parts, part)
		index = skipOptionColumnSpaces(input, index)
		if index >= len(input) {
			break
		}
		if input[index] != '.' {
			return nil, optionColumnFormatError(input)
		}
		index++
		if index >= len(input) {
			return nil, optionColumnFormatError(input)
		}
	}
	if len(parts) < 2 || len(parts) > 4 {
		return nil, optionColumnFormatError(input)
	}
	return parts, nil
}

func optionColumnFormatError(value string) error {
	return fmt.Errorf(
		"来源列 %q 格式无效，请使用表.列、模式.表.列或数据库.模式.表.列",
		value,
	)
}

func skipOptionColumnSpaces(input string, index int) int {
	for index < len(input) {
		r, size := utf8.DecodeRuneInString(input[index:])
		if !unicode.IsSpace(r) {
			break
		}
		index += size
	}
	return index
}

func readQuotedIdentifier(input string, index int) (string, int, error) {
	index++
	var builder strings.Builder
	for index < len(input) {
		character, size := utf8.DecodeRuneInString(input[index:])
		if character == utf8.RuneError && size == 1 {
			return "", index, errors.New("invalid identifier encoding")
		}
		if character == '"' {
			if index+1 < len(input) && input[index+1] == '"' {
				builder.WriteByte('"')
				index += 2
				continue
			}
			if builder.Len() == 0 {
				return "", index, errors.New("empty quoted identifier")
			}
			return builder.String(), index + 1, nil
		}
		builder.WriteRune(character)
		index += size
	}
	return "", index, errors.New("unterminated quoted identifier")
}

func readUnquotedIdentifier(input string, index int) (string, int, error) {
	start := index
	for index < len(input) {
		character, size := utf8.DecodeRuneInString(input[index:])
		if character == '.' || unicode.IsSpace(character) {
			break
		}
		if !isOptionColumnIdentifierRune(character, index == start) {
			return "", index, errors.New("invalid identifier character")
		}
		index += size
	}
	if index == start {
		return "", index, errors.New("empty identifier")
	}
	return input[start:index], index, nil
}

func isOptionColumnIdentifierRune(character rune, first bool) bool {
	if character == '_' || unicode.IsLetter(character) {
		return true
	}
	return !first && unicode.IsDigit(character)
}

func quoteSQLIdentifier(value string) string {
	return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
}
