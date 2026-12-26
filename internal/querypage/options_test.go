package querypage

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/alexwoo79/duckdb-report/internal/database"
	"github.com/alexwoo79/duckdb-report/internal/workspace"
)

func TestValidateOptionColumn(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		column  string
		wantErr bool
	}{
		{
			name:   "table and column",
			column: "contracts.status",
		},
		{
			name:   "schema table and column",
			column: "main.contracts.status",
		},
		{
			name:   "catalog schema table and column",
			column: "workspace.main.contracts.status",
		},
		{
			name:   "quoted identifiers",
			column: `"销售库"."main"."合同 表"."业务类型"`,
		},
		{
			name:    "column without table",
			column:  "status",
			wantErr: true,
		},
		{
			name:    "sql injection suffix",
			column:  "contracts.status; DROP TABLE contracts",
			wantErr: true,
		},
		{
			name:    "spaces inside unquoted identifier",
			column:  "contract status.contracts.status",
			wantErr: true,
		},
		{
			name:    "empty segment",
			column:  "contracts..status",
			wantErr: true,
		},
		{
			name:    "too many parts",
			column:  "one.two.three.four.five",
			wantErr: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			err := ValidateOptionColumn(test.column)
			if test.wantErr && err == nil {
				t.Fatalf("ValidateOptionColumn(%q) = nil, want error", test.column)
			}
			if !test.wantErr && err != nil {
				t.Fatalf("ValidateOptionColumn(%q) error = %v", test.column, err)
			}
		})
	}
}

func TestLoadDistinctColumnValues(t *testing.T) {
	t.Parallel()
	store, err := workspace.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.OpenWithBaseDir(
		context.Background(),
		store.Database,
		store.Root,
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close database: %v", err)
		}
	})
	if _, err := db.Query(context.Background(), `
		CREATE TABLE contracts (
			id INTEGER,
			"业务类型" VARCHAR
		);
		INSERT INTO contracts VALUES
			(1, '施工'),
			(2, '监理'),
			(3, '施工'),
			(4, NULL),
			(5, ''),
			(6, '   '),
			(7, '设计');
	`, 20); err != nil {
		t.Fatal(err)
	}

	got, err := LoadDistinctColumnValues(
		context.Background(),
		db,
		`main.contracts."业务类型"`,
		DefaultOptionLimit,
	)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"施工", "监理", "设计"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadDistinctColumnValues() = %#v, want %#v", got, want)
	}
}

func TestLoadDistinctColumnValuesRejectsUnsafeColumn(t *testing.T) {
	t.Parallel()
	store, err := workspace.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.OpenWithBaseDir(
		context.Background(),
		store.Database,
		store.Root,
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close database: %v", err)
		}
	})
	_, err = LoadDistinctColumnValues(
		context.Background(),
		db,
		"contracts.status; DROP TABLE contracts",
		DefaultOptionLimit,
	)
	if err == nil || !strings.Contains(err.Error(), "来源列") {
		t.Fatalf("LoadDistinctColumnValues() error = %v, want source column error", err)
	}
}
