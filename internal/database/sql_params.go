package database

import (
	"errors"
	"fmt"
	"strings"
)

type sqlScanToken struct {
	text string
}

// ExtractSQLParameters returns distinct DuckDB named parameters in first-use order.
func ExtractSQLParameters(query string) ([]string, error) {
	tokens, err := scanSQLTokens(query)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{})
	result := make([]string, 0)
	for _, token := range tokens {
		if !strings.HasPrefix(token.text, "$") || len(token.text) < 2 {
			continue
		}
		name := token.text[1:]
		if !validSQLParameterName(name) {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		result = append(result, name)
	}
	return result, nil
}

// ValidateReadOnlySQL accepts one SELECT or WITH query and rejects write or
// administrative statements outside string literals and comments.
func ValidateReadOnlySQL(query string) error {
	tokens, err := scanSQLTokens(query)
	if err != nil {
		return err
	}
	statements := splitSQLStatements(tokens)
	if len(statements) != 1 {
		return errors.New("只允许执行一条只读查询")
	}
	statement := statements[0]
	if len(statement) == 0 || !isSQLWord(statement[0].text) {
		return errors.New("查询必须以 SELECT 或 WITH 开头")
	}
	first := strings.ToLower(statement[0].text)
	if first != "select" && first != "with" {
		return fmt.Errorf("不允许执行 %s 语句", strings.ToUpper(first))
	}
	writeKeywords := map[string]struct{}{
		"insert": {}, "update": {}, "delete": {}, "merge": {},
		"copy": {}, "create": {}, "alter": {}, "drop": {},
		"attach": {}, "detach": {}, "pragma": {},
		"export": {}, "import": {}, "into": {}, "truncate": {},
		"vacuum": {}, "checkpoint": {},
	}
	depth := 0
	for _, token := range statement[1:] {
		switch token.text {
		case "(":
			depth++
			continue
		case ")":
			if depth > 0 {
				depth--
			}
			continue
		}
		if depth != 0 || !isSQLWord(token.text) {
			continue
		}
		if _, forbidden := writeKeywords[strings.ToLower(token.text)]; forbidden {
			return fmt.Errorf("只读查询中不允许使用 %s", strings.ToUpper(token.text))
		}
	}
	return nil
}

func validSQLParameterName(value string) bool {
	if value == "" {
		return false
	}
	for index, character := range value {
		switch {
		case character >= 'a' && character <= 'z':
		case character >= 'A' && character <= 'Z':
		case character == '_':
		case character >= '0' && character <= '9' && index > 0:
		default:
			return false
		}
	}
	return true
}

func isSQLWord(value string) bool {
	if value == "" {
		return false
	}
	for index, character := range value {
		switch {
		case character >= 'a' && character <= 'z':
		case character >= 'A' && character <= 'Z':
		case character == '_':
		case character >= '0' && character <= '9' && index > 0:
		default:
			return false
		}
	}
	return true
}

func splitSQLStatements(tokens []sqlScanToken) [][]sqlScanToken {
	statements := make([][]sqlScanToken, 0, 1)
	current := make([]sqlScanToken, 0, len(tokens))
	for _, token := range tokens {
		if token.text == ";" {
			if len(current) > 0 {
				statements = append(statements, current)
				current = make([]sqlScanToken, 0)
			}
			continue
		}
		current = append(current, token)
	}
	if len(current) > 0 {
		statements = append(statements, current)
	}
	return statements
}

func scanSQLTokens(query string) ([]sqlScanToken, error) {
	tokens := make([]sqlScanToken, 0, len(query)/4)
	for index := 0; index < len(query); {
		character := query[index]
		switch {
		case character == '\'':
			next, err := skipQuotedSQL(query, index, '\'')
			if err != nil {
				return nil, err
			}
			index = next
		case character == '"':
			next, err := skipQuotedSQL(query, index, '"')
			if err != nil {
				return nil, err
			}
			index = next
		case character == '-' && index+1 < len(query) && query[index+1] == '-':
			index += 2
			for index < len(query) && query[index] != '\n' {
				index++
			}
		case character == '/' && index+1 < len(query) && query[index+1] == '*':
			next, err := skipBlockComment(query, index)
			if err != nil {
				return nil, err
			}
			index = next
		case character == '$':
			if delimiter := dollarQuoteDelimiter(query[index:]); delimiter != "" {
				next, err := skipDollarQuotedSQL(query, index, delimiter)
				if err != nil {
					return nil, err
				}
				index = next
				continue
			}
			next := index + 1
			if next < len(query) && isSQLIdentifierStart(query[next]) {
				next++
				for next < len(query) && isSQLIdentifierPart(query[next]) {
					next++
				}
				tokens = append(tokens, sqlScanToken{text: query[index:next]})
				index = next
				continue
			}
			index++
		case isSQLIdentifierStart(character):
			next := index + 1
			for next < len(query) && isSQLIdentifierPart(query[next]) {
				next++
			}
			tokens = append(tokens, sqlScanToken{text: query[index:next]})
			index = next
		case isSpace(character):
			index++
		default:
			tokens = append(tokens, sqlScanToken{text: query[index : index+1]})
			index++
		}
	}
	return tokens, nil
}

func skipQuotedSQL(query string, start int, quote byte) (int, error) {
	for index := start + 1; index < len(query); index++ {
		if query[index] != quote {
			continue
		}
		if index+1 < len(query) && query[index+1] == quote {
			index++
			continue
		}
		return index + 1, nil
	}
	return 0, errors.New("字符串或标识符引号未闭合")
}

func skipBlockComment(query string, start int) (int, error) {
	depth := 1
	for index := start + 2; index < len(query); {
		switch {
		case index+1 < len(query) && query[index] == '/' && query[index+1] == '*':
			depth++
			index += 2
		case index+1 < len(query) && query[index] == '*' && query[index+1] == '/':
			depth--
			index += 2
			if depth == 0 {
				return index, nil
			}
		default:
			index++
		}
	}
	return 0, errors.New("块注释未闭合")
}

func dollarQuoteDelimiter(value string) string {
	if len(value) < 2 || value[0] != '$' {
		return ""
	}
	if value[1] == '$' {
		return "$$"
	}
	if !isSQLIdentifierStart(value[1]) {
		return ""
	}
	for index := 2; index < len(value); index++ {
		if value[index] == '$' {
			return value[:index+1]
		}
		if !isSQLIdentifierPart(value[index]) {
			return ""
		}
	}
	return ""
}

func skipDollarQuotedSQL(query string, start int, delimiter string) (int, error) {
	contentStart := start + len(delimiter)
	end := strings.Index(query[contentStart:], delimiter)
	if end < 0 {
		return 0, errors.New("美元引号字符串未闭合")
	}
	return contentStart + end + len(delimiter), nil
}

func isSQLIdentifierStart(character byte) bool {
	return character == '_' ||
		(character >= 'a' && character <= 'z') ||
		(character >= 'A' && character <= 'Z')
}

func isSQLIdentifierPart(character byte) bool {
	return isSQLIdentifierStart(character) ||
		(character >= '0' && character <= '9')
}

func isSpace(character byte) bool {
	return character == ' ' || character == '\t' || character == '\r' || character == '\n'
}
