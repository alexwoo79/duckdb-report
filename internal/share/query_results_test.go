package share

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

func TestSharedQueryResultUsesServerSideFilters(t *testing.T) {
	fixture := newShareFixture(t)
	if err := fixture.store.SaveQueryPages([]model.QueryPage{{
		ID:      "qry_orders",
		Name:    "订单明细",
		SQL:     `SELECT id, customer, amount, status FROM orders ORDER BY id`,
		MaxRows: 20,
	}}); err != nil {
		t.Fatal(err)
	}
	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name:     "筛选验证",
		QueryIDs: []string{"qry_orders"},
	})
	if err != nil {
		t.Fatal(err)
	}
	initial, err := fixture.manager.runSharedQuery(
		context.Background(),
		saved.ID,
		"qry_orders",
		shareQueryRequest{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if initial.ResultID == "" || initial.Total != 4 || initial.RowCount != 4 ||
		len(initial.Rows) != 4 {
		t.Fatalf("initial shared query response = %#v", initial)
	}
	if len(initial.ColumnMetadata) != 4 ||
		initial.ColumnMetadata[0].Name != "id" ||
		!numericType(initial.ColumnMetadata[2].Type) {
		t.Fatalf("shared query metadata = %#v", initial.ColumnMetadata)
	}

	identity := accessIdentity{ShareID: saved.ID}
	filtered, err := fixture.manager.querySharedResult(
		context.Background(),
		identity,
		initial.ResultID,
		queryRequest{
			Page:     1,
			PageSize: 1,
			Filters: []queryFilter{
				{Column: "status", Operator: "eq", Value: "paid"},
				{Column: "amount", Operator: "gte", Value: "100"},
			},
			Sort: []querySort{{Column: "amount", Direction: "desc"}},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if filtered.Total != 2 || len(filtered.Rows) != 1 ||
		fmt.Sprint(filtered.Rows[0][1]) != "Carol" {
		t.Fatalf("filtered shared query page = %#v", filtered)
	}
	amountSummary := filtered.Summary[2]
	if fmt.Sprint(amountSummary.Sum) != "425.5" ||
		amountSummary.NumericCount != 2 {
		t.Fatalf("filtered amount summary = %#v", amountSummary)
	}
	var exported []string
	if err := fixture.manager.streamQueryResultExport(
		context.Background(),
		identity,
		initial.ResultID,
		exportRequest{
			Filters: []queryFilter{
				{Column: "status", Operator: "eq", Value: "paid"},
			},
			Sort:    []querySort{{Column: "amount", Direction: "desc"}},
			Columns: []string{"customer"},
		},
		func(selection exportSelection, rows *sql.Rows) error {
			if len(selection.columns) != 1 ||
				selection.columns[0].Name != "customer" {
				return fmt.Errorf("export columns = %#v", selection.columns)
			}
			for rows.Next() {
				var customer string
				if err := rows.Scan(&customer); err != nil {
					return err
				}
				exported = append(exported, customer)
			}
			return rows.Err()
		},
	); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(exported) != "[Carol Alice Alicia]" {
		t.Fatalf("filtered query export = %#v", exported)
	}

	originalOrder, err := fixture.manager.querySharedResult(
		context.Background(),
		identity,
		initial.ResultID,
		queryRequest{Page: 1, PageSize: 10},
	)
	if err != nil {
		t.Fatal(err)
	}
	for index, row := range originalOrder.Rows {
		if fmt.Sprint(row[0]) != fmt.Sprint(index+1) {
			t.Fatalf("original result order changed: %#v", originalOrder.Rows)
		}
	}

	if _, err := fixture.manager.querySharedResult(
		context.Background(),
		identity,
		initial.ResultID,
		queryRequest{
			Filters: []queryFilter{
				{Column: "amount", Operator: "gt", Value: "not-a-number"},
			},
		},
	); !errors.Is(err, errInvalidQuery) {
		t.Fatalf("invalid numeric filter error = %v, want invalid query", err)
	}
	if _, err := fixture.manager.querySharedResult(
		context.Background(),
		accessIdentity{ShareID: saved.ID, GrantID: "another-grant"},
		initial.ResultID,
		queryRequest{},
	); !errors.Is(err, errQueryResultNotFound) {
		t.Fatalf("cross-grant result lookup error = %v", err)
	}
}

func TestSharedQueryResultReturnsOnlyMaterializedRows(t *testing.T) {
	fixture := newShareFixture(t)
	if err := fixture.store.SaveQueryPages([]model.QueryPage{{
		ID:      "qry_limited",
		Name:    "限制行数",
		SQL:     `SELECT id, customer, status FROM orders ORDER BY id`,
		MaxRows: 2,
	}}); err != nil {
		t.Fatal(err)
	}
	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name:     "截断结果",
		QueryIDs: []string{"qry_limited"},
	})
	if err != nil {
		t.Fatal(err)
	}
	initial, err := fixture.manager.runSharedQuery(
		context.Background(),
		saved.ID,
		"qry_limited",
		shareQueryRequest{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if !initial.Truncated || initial.Total != 2 || initial.RowCount != 2 {
		t.Fatalf("truncated shared query = %#v", initial)
	}
	filtered, err := fixture.manager.querySharedResult(
		context.Background(),
		accessIdentity{ShareID: saved.ID},
		initial.ResultID,
		queryRequest{
			Filters: []queryFilter{
				{Column: "customer", Operator: "eq", Value: "Carol"},
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if filtered.Total != 0 {
		t.Fatalf("filter unexpectedly found rows beyond materialized limit: %#v", filtered)
	}
}
