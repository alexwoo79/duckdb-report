package share

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

func TestDatasetQuerySupportsFilterLogic(t *testing.T) {
	fixture := newShareFixture(t)
	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name: "筛选关系测试",
		Datasets: []model.ShareDatasetSelection{{
			Schema: "main",
			Name:   "orders",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name          string
		logic         string
		search        string
		filters       []queryFilter
		wantTotal     int64
		wantCustomers []string
	}{
		{
			name:   "default and",
			search: "",
			filters: []queryFilter{
				{Column: "status", Operator: "eq", Value: "paid"},
				{Column: "amount", Operator: "gte", Value: "100"},
			},
			wantTotal:     2,
			wantCustomers: []string{"Alice", "Carol"},
		},
		{
			name:  "or",
			logic: "OR",
			filters: []queryFilter{
				{Column: "status", Operator: "eq", Value: "pending"},
				{Column: "amount", Operator: "gte", Value: "100"},
			},
			wantTotal:     3,
			wantCustomers: []string{"Alice", "Bob", "Carol"},
		},
		{
			name:   "or keeps search group separate",
			logic:  "or",
			search: "ali",
			filters: []queryFilter{
				{Column: "status", Operator: "eq", Value: "pending"},
				{Column: "amount", Operator: "gte", Value: "100"},
			},
			wantTotal:     1,
			wantCustomers: []string{"Alice"},
		},
		{
			name: "mixed connectors keep and precedence",
			filters: []queryFilter{
				{Column: "status", Operator: "eq", Value: "pending"},
				{Column: "amount", Operator: "gte", Value: "100", Connector: "or"},
				{Column: "customer", Operator: "contains", Value: "ali", Connector: "and"},
			},
			wantTotal:     2,
			wantCustomers: []string{"Alice", "Bob"},
		},
		{
			name: "not contains",
			filters: []queryFilter{
				{Column: "customer", Operator: "not_contains", Value: "li"},
			},
			wantTotal:     2,
			wantCustomers: []string{"Bob", "Carol"},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			result, err := fixture.manager.queryDataset(
				context.Background(),
				saved.ID,
				saved.Datasets[0].ID,
				queryRequest{
					Page:        1,
					PageSize:    50,
					Search:      test.search,
					Sort:        []querySort{{Column: "id", Direction: "asc"}},
					Filters:     test.filters,
					FilterLogic: test.logic,
				},
			)
			if err != nil {
				t.Fatal(err)
			}
			if result.Total != test.wantTotal {
				t.Fatalf("total = %d, want %d", result.Total, test.wantTotal)
			}
			customers := make([]string, 0, len(result.Rows))
			for _, row := range result.Rows {
				customers = append(customers, fmt.Sprint(row[1]))
			}
			if fmt.Sprint(customers) != fmt.Sprint(test.wantCustomers) {
				t.Fatalf("customers = %v, want %v", customers, test.wantCustomers)
			}
		})
	}

	if _, err := fixture.manager.queryDataset(
		context.Background(),
		saved.ID,
		saved.Datasets[0].ID,
		queryRequest{FilterLogic: "xor"},
	); !errors.Is(err, errInvalidQuery) {
		t.Fatalf("invalid filter logic error = %v, want invalid query", err)
	}
	if _, err := fixture.manager.queryDataset(
		context.Background(),
		saved.ID,
		saved.Datasets[0].ID,
		queryRequest{Filters: []queryFilter{
			{Column: "status", Operator: "eq", Value: "pending"},
			{
				Column:    "amount",
				Operator:  "gte",
				Value:     "100",
				Connector: "xor",
			},
		}},
	); !errors.Is(err, errInvalidQuery) {
		t.Fatalf("invalid filter connector error = %v, want invalid query", err)
	}
}

func TestDatasetExportSupportsORFilterLogic(t *testing.T) {
	fixture := newShareFixture(t)
	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name: "筛选导出测试",
		Datasets: []model.ShareDatasetSelection{{
			Schema: "main",
			Name:   "orders",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var customers []string
	err = fixture.manager.streamDatasetExport(
		context.Background(),
		saved.ID,
		saved.Datasets[0].ID,
		exportRequest{
			Columns:     []string{"customer"},
			Sort:        []querySort{{Column: "id", Direction: "asc"}},
			FilterLogic: "or",
			Filters: []queryFilter{
				{Column: "status", Operator: "eq", Value: "pending"},
				{Column: "amount", Operator: "gte", Value: "100"},
			},
		},
		func(_ exportSelection, rows *sql.Rows) error {
			for rows.Next() {
				var customer string
				if err := rows.Scan(&customer); err != nil {
					return err
				}
				customers = append(customers, customer)
			}
			return rows.Err()
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(customers) != "[Alice Bob Carol]" {
		t.Fatalf("exported customers = %v", customers)
	}

	customers = nil
	err = fixture.manager.streamDatasetExport(
		context.Background(),
		saved.ID,
		saved.Datasets[0].ID,
		exportRequest{
			Columns: []string{"customer"},
			Sort:    []querySort{{Column: "id", Direction: "asc"}},
			Filters: []queryFilter{
				{Column: "status", Operator: "eq", Value: "pending"},
				{Column: "amount", Operator: "gte", Value: "100", Connector: "or"},
				{Column: "customer", Operator: "contains", Value: "ali", Connector: "and"},
			},
		},
		func(_ exportSelection, rows *sql.Rows) error {
			for rows.Next() {
				var customer string
				if err := rows.Scan(&customer); err != nil {
					return err
				}
				customers = append(customers, customer)
			}
			return rows.Err()
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(customers) != "[Alice Bob]" {
		t.Fatalf("mixed-connector exported customers = %v", customers)
	}

	customers = nil
	err = fixture.manager.streamDatasetExport(
		context.Background(),
		saved.ID,
		saved.Datasets[0].ID,
		exportRequest{
			Columns: []string{"customer"},
			Sort:    []querySort{{Column: "id", Direction: "asc"}},
			Filters: []queryFilter{
				{Column: "customer", Operator: "not_contains", Value: "li"},
			},
		},
		func(_ exportSelection, rows *sql.Rows) error {
			for rows.Next() {
				var customer string
				if err := rows.Scan(&customer); err != nil {
					return err
				}
				customers = append(customers, customer)
			}
			return rows.Err()
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(customers) != "[Bob Carol]" {
		t.Fatalf("not-contains exported customers = %v", customers)
	}
}
