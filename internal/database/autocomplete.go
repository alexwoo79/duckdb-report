package database

import (
	"context"
	"fmt"
	"strings"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

const (
	maxSQLParserCompletionChars = 100_000
	maxSQLParserSuggestions     = 120
)

// SQLParserSuggestions returns PEG parser suggestions for a query prefix. The
// caller keeps the existing semantic completer as the primary source and uses
// these suggestions only as a fallback.
func (s *Service) SQLParserSuggestions(
	ctx context.Context,
	query string,
) ([]model.SQLParserSuggestion, error) {
	if len(query) > maxSQLParserCompletionChars || strings.TrimSpace(query) == "" {
		return []model.SQLParserSuggestion{}, nil
	}

	// Autocomplete is optional and should never queue behind a long-running
	// query or hold up the UI while the single DuckDB connection is busy.
	if !s.mu.TryLock() {
		return []model.SQLParserSuggestion{}, nil
	}
	defer s.mu.Unlock()

	rows, err := s.db.QueryContext(ctx, `
		SELECT
			suggestion,
			suggestion_start,
			suggestion_type,
			suggestion_score,
			COALESCE(extra_char, '')
		FROM sql_auto_complete(?)
		LIMIT ?
	`, query, maxSQLParserSuggestions)
	if err != nil {
		return nil, fmt.Errorf("query sql parser suggestions: %w", err)
	}
	defer rows.Close()

	suggestions := make([]model.SQLParserSuggestion, 0, maxSQLParserSuggestions)
	for rows.Next() {
		var suggestion model.SQLParserSuggestion
		if err := rows.Scan(
			&suggestion.Suggestion,
			&suggestion.Start,
			&suggestion.Kind,
			&suggestion.Score,
			&suggestion.ExtraChar,
		); err != nil {
			return nil, fmt.Errorf("scan sql parser suggestion: %w", err)
		}
		if strings.TrimSpace(suggestion.Suggestion) == "" {
			continue
		}
		suggestions = append(suggestions, suggestion)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate sql parser suggestions: %w", err)
	}
	return suggestions, nil
}
