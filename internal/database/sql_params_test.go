package database

import (
	"context"
	"fmt"
	"reflect"
	"testing"
)

func TestExtractSQLParametersIgnoresLiteralsAndComments(t *testing.T) {
	query := `
		-- $ignored_in_comment
		WITH params AS (
			SELECT $contract::VARCHAR AS contract,
			       $min_amount::DECIMAL(18, 2) AS min_amount,
			       '$ignored_in_string' AS literal,
			       $$ $ignored_in_dollar_quote $$ AS dollar_literal
		)
		/* $ignored_in_block_comment */
		SELECT * FROM params WHERE $contract = $contract
	`
	got, err := ExtractSQLParameters(query)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"contract", "min_amount"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExtractSQLParameters() = %#v, want %#v", got, want)
	}
}

func TestExtractSQLParametersRejectsUnclosedLiteral(t *testing.T) {
	if _, err := ExtractSQLParameters("SELECT 'unterminated"); err == nil {
		t.Fatal("expected unterminated string to fail")
	}
}

func TestValidateReadOnlySQL(t *testing.T) {
	tests := []struct {
		name    string
		query   string
		wantErr bool
	}{
		{
			name:  "select",
			query: "SELECT $contract AS contract;",
		},
		{
			name: "with union",
			query: `
				WITH params AS (SELECT $contract::VARCHAR AS target_contract)
				SELECT name, replace(name, 'x', 'y') FROM contracts WHERE id = $contract
				UNION ALL SELECT 'other', ''
			`,
		},
		{
			name:    "multiple statements",
			query:   "SELECT 1; DELETE FROM contracts",
			wantErr: true,
		},
		{
			name:    "with delete",
			query:   "WITH target AS (SELECT 1) DELETE FROM contracts",
			wantErr: true,
		},
		{
			name:    "create",
			query:   "CREATE TABLE copied AS SELECT 1",
			wantErr: true,
		},
		{
			name:    "pragma",
			query:   "PRAGMA show_tables",
			wantErr: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateReadOnlySQL(test.query)
			if test.wantErr && err == nil {
				t.Fatal("expected read-only validation error")
			}
			if !test.wantErr && err != nil {
				t.Fatalf("unexpected validation error: %v", err)
			}
		})
	}
}

func TestQueryWithNamedParameters(t *testing.T) {
	service, err := Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	result, err := service.QueryWithNamed(
		context.Background(),
		`SELECT $contract::VARCHAR AS contract, $amount::INTEGER + 1 AS next_amount`,
		10,
		map[string]any{"contract": "CRCCRE-001", "amount": 4},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Rows) != 1 || len(result.Rows[0]) != 2 ||
		fmt.Sprint(result.Rows[0][0]) != "CRCCRE-001" || fmt.Sprint(result.Rows[0][1]) != "5" {
		t.Fatalf("query result = %#v", result.Rows)
	}
}
