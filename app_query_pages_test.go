package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

func TestQueryPageInlineRunAndDelete(t *testing.T) {
	t.Parallel()
	app := newWorkspaceSwitchTestApp(t, t.TempDir())
	if _, err := app.database.Query(t.Context(), `
		CREATE TABLE contracts(id VARCHAR, name VARCHAR);
		INSERT INTO contracts VALUES ('A-1', 'Alpha'), ('B-2', 'Beta');
	`, 10); err != nil {
		t.Fatal(err)
	}

	saved, err := app.SaveQueryPage(model.QueryPage{
		Name: "合同穿透",
		SQL: `
			WITH params AS (SELECT $contract_id::VARCHAR AS contract_id)
			SELECT c.name AS name
			FROM contracts c
			CROSS JOIN params p
			WHERE c.id = p.contract_id
		`,
		Parameters: []model.QueryPageParameter{
			{
				Key:      "contract_id",
				Label:    "合同编号",
				Type:     model.QueryParamText,
				Required: true,
			},
		},
		MaxRows: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID == "" || len(saved.Parameters) != 1 || saved.Parameters[0].Label != "合同编号" {
		t.Fatalf("saved query page = %#v", saved)
	}

	result, err := app.RunQueryPage(model.QueryPageRunRequest{
		ID:     saved.ID,
		Params: map[string]string{"contract_id": "A-1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.RowCount != 1 || fmt.Sprint(result.Rows[0][0]) != "Alpha" {
		t.Fatalf("query page result = %#v", result)
	}
	if _, err := app.RunQueryPage(model.QueryPageRunRequest{
		ID:     saved.ID,
		Params: map[string]string{},
	}); err == nil {
		t.Fatal("missing required parameter must fail")
	}
	bootstrap, err := app.Bootstrap()
	if err != nil {
		t.Fatal(err)
	}
	if len(bootstrap.QueryPages) != 1 || bootstrap.QueryPages[0].ID != saved.ID {
		t.Fatalf("bootstrap query pages = %#v", bootstrap.QueryPages)
	}
	if err := app.DeleteQueryPage(saved.ID); err != nil {
		t.Fatal(err)
	}
	bootstrap, err = app.Bootstrap()
	if err != nil {
		t.Fatal(err)
	}
	if len(bootstrap.QueryPages) != 0 {
		t.Fatalf("deleted query page remained: %#v", bootstrap.QueryPages)
	}
}

func TestQueryPageReadsSQLFileOnEveryRun(t *testing.T) {
	t.Parallel()
	app := newWorkspaceSwitchTestApp(t, t.TempDir())
	if _, err := app.database.Query(
		t.Context(),
		`CREATE TABLE contracts(id VARCHAR, name VARCHAR); INSERT INTO contracts VALUES ('A-1', 'Alpha');`,
		10,
	); err != nil {
		t.Fatal(err)
	}
	sqlDir := filepath.Join(app.store.Root, "sql")
	if err := os.MkdirAll(sqlDir, 0o755); err != nil {
		t.Fatal(err)
	}
	sqlFile := filepath.Join(sqlDir, "contract.sql")
	if err := os.WriteFile(
		sqlFile,
		[]byte("SELECT name FROM contracts WHERE id = $contract_id"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	saved, err := app.SaveQueryPage(model.QueryPage{
		Name:    "文件查询",
		SQLFile: "sql/contract.sql",
		SQL:     "THIS INLINE SQL MUST NOT RUN",
		Parameters: []model.QueryPageParameter{
			{Key: "contract_id", Label: "合同编号", Type: model.QueryParamText, Required: true},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := app.RunQueryPage(model.QueryPageRunRequest{
		ID:     saved.ID,
		Params: map[string]string{"contract_id": "A-1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(result.Rows[0][0]) != "Alpha" {
		t.Fatalf("file query result = %#v", result.Rows)
	}

	if err := os.WriteFile(
		sqlFile,
		[]byte("SELECT upper(name) AS name FROM contracts WHERE id = $contract_id"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	result, err = app.RunQueryPage(model.QueryPageRunRequest{
		ID:     saved.ID,
		Params: map[string]string{"contract_id": "A-1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(result.Rows[0][0]) != "ALPHA" {
		t.Fatalf("updated file query result = %#v", result.Rows)
	}
}

func TestRunSQLWithNamedParameters(t *testing.T) {
	t.Parallel()
	app := newWorkspaceSwitchTestApp(t, t.TempDir())
	result, err := app.RunSQLWithParams(
		`SELECT $contract::VARCHAR AS contract`,
		10,
		"",
		map[string]string{"contract": "CRCCRE-001"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.RowCount != 1 || fmt.Sprint(result.Rows[0][0]) != "CRCCRE-001" {
		t.Fatalf("parameterized SQL result = %#v", result)
	}
}

func TestQueryPageRejectsWriteStatements(t *testing.T) {
	t.Parallel()
	app := newWorkspaceSwitchTestApp(t, t.TempDir())
	if _, err := app.SaveQueryPage(model.QueryPage{
		Name: "写入",
		SQL:  "DELETE FROM contracts",
	}); err == nil {
		t.Fatal("write statement must be rejected")
	}
}
