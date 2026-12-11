package database

import (
	"context"
	"path/filepath"
	"testing"
)

func TestSQLParserSuggestions(t *testing.T) {
	t.Parallel()
	service, err := Open(context.Background(), filepath.Join(t.TempDir(), "autocomplete.duckdb"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := service.Close(); closeErr != nil {
			t.Errorf("Close() error = %v", closeErr)
		}
	})

	if _, err := service.Query(context.Background(), `
		CREATE TABLE grades(student_id INTEGER, grade INTEGER);
	`, 1); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		query    string
		want     string
		wantKind string
	}{
		{
			name:     "column",
			query:    "SELECT g",
			want:     "grade",
			wantKind: "column",
		},
		{
			name:     "table",
			query:    "SELECT g",
			want:     "grades",
			wantKind: "table",
		},
		{
			name:     "keyword",
			query:    "SEL",
			want:     "SELECT",
			wantKind: "keyword",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			suggestions, err := service.SQLParserSuggestions(context.Background(), tt.query)
			if err != nil {
				t.Fatal(err)
			}
			for _, suggestion := range suggestions {
				if trimCompletionText(suggestion.Suggestion) == tt.want &&
					suggestion.Kind == tt.wantKind {
					return
				}
			}
			t.Fatalf(
				"SQLParserSuggestions(%q) did not include %q (%s): %#v",
				tt.query,
				tt.want,
				tt.wantKind,
				suggestions,
			)
		})
	}
}

func TestSQLParserSuggestionsSkipsEmptyAndOversizedQueries(t *testing.T) {
	t.Parallel()
	service, err := Open(context.Background(), filepath.Join(t.TempDir(), "autocomplete-empty.duckdb"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := service.Close(); closeErr != nil {
			t.Errorf("Close() error = %v", closeErr)
		}
	})

	tests := []struct {
		name  string
		query string
	}{
		{name: "empty", query: ""},
		{name: "whitespace", query: " \n\t "},
		{name: "oversized", query: string(make([]byte, maxSQLParserCompletionChars+1))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			suggestions, err := service.SQLParserSuggestions(context.Background(), tt.query)
			if err != nil {
				t.Fatal(err)
			}
			if len(suggestions) != 0 {
				t.Fatalf("suggestions = %#v, want empty", suggestions)
			}
		})
	}
}

func TestSQLParserSuggestionsSkipsWhileDatabaseIsBusy(t *testing.T) {
	t.Parallel()
	service, err := Open(context.Background(), filepath.Join(t.TempDir(), "autocomplete-busy.duckdb"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := service.Close(); closeErr != nil {
			t.Errorf("Close() error = %v", closeErr)
		}
	})

	service.mu.Lock()
	defer service.mu.Unlock()
	suggestions, err := service.SQLParserSuggestions(context.Background(), "SEL")
	if err != nil {
		t.Fatal(err)
	}
	if len(suggestions) != 0 {
		t.Fatalf("suggestions while busy = %#v, want empty", suggestions)
	}
}

func trimCompletionText(value string) string {
	for len(value) > 0 && (value[len(value)-1] == ' ' || value[len(value)-1] == '\t') {
		value = value[:len(value)-1]
	}
	return value
}
