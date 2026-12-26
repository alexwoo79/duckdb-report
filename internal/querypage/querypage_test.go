package querypage

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/alexwoo79/duckdb-report/internal/database"
	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/alexwoo79/duckdb-report/internal/workspace"
)

func TestRunUsesDefaultsAndOverrides(t *testing.T) {
	t.Parallel()
	store, err := workspace.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	page := model.QueryPage{
		ID:      "sales",
		Name:    "Sales",
		SQL:     "SELECT $amount::DOUBLE * 2 AS total, $region AS region",
		MaxRows: 25,
		Parameters: []model.QueryPageParameter{
			{
				Key:          "amount",
				Label:        "Amount",
				Type:         model.QueryParamNumber,
				Required:     true,
				DefaultValue: "21",
			},
			{
				Key:          "region",
				Label:        "Region",
				Type:         model.QueryParamSelect,
				Required:     true,
				DefaultValue: "华东",
				Options:      []string{"华东", "华南"},
			},
		},
	}
	if err := store.SaveQueryPages([]model.QueryPage{page}); err != nil {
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

	result, err := Run(
		context.Background(),
		store,
		db,
		model.QueryPageRunRequest{
			ID:     page.ID,
			Params: map[string]string{"amount": "50", "region": "华南"},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.QueryPageID != page.ID {
		t.Fatalf("query page ID = %q, want %q", result.QueryPageID, page.ID)
	}
	if got := fmt.Sprint(result.Rows[0][0]); got != "100" {
		t.Fatalf("total = %q, want 100", got)
	}
	if got := fmt.Sprint(result.Rows[0][1]); got != "华南" {
		t.Fatalf("region = %q, want 华南", got)
	}

	_, err = Run(
		context.Background(),
		store,
		db,
		model.QueryPageRunRequest{
			ID:     page.ID,
			Params: map[string]string{"region": "华北"},
		},
	)
	if err == nil || !strings.Contains(err.Error(), "下拉选项") {
		t.Fatalf("Run() error = %v, want invalid select option", err)
	}
}

func TestRunRequiresMissingParameter(t *testing.T) {
	t.Parallel()
	store, err := workspace.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveQueryPages([]model.QueryPage{
		{
			ID:   "missing",
			Name: "Missing parameter",
			SQL:  "SELECT $region AS region",
			Parameters: []model.QueryPageParameter{
				{
					Key:      "region",
					Label:    "地区",
					Type:     model.QueryParamText,
					Required: true,
				},
			},
		},
	}); err != nil {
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

	_, err = Run(
		context.Background(),
		store,
		db,
		model.QueryPageRunRequest{ID: "missing"},
	)
	if err == nil || !strings.Contains(err.Error(), "缺少必填参数") {
		t.Fatalf("Run() error = %v, want missing parameter", err)
	}
}

func TestRunLoadsDistinctSelectOptions(t *testing.T) {
	t.Parallel()
	store, err := workspace.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	page := model.QueryPage{
		ID:   "contract-status",
		Name: "Contract status",
		SQL:  "SELECT $business_type::VARCHAR AS selected",
		Parameters: []model.QueryPageParameter{
			{
				Key:          "business_type",
				Label:        "业务类型",
				Type:         model.QueryParamSelect,
				Required:     true,
				DefaultValue: "施工",
				OptionSource: model.QueryParamOptionDistinct,
				OptionColumn: "contracts.business_type",
			},
		},
	}
	if err := store.SaveQueryPages([]model.QueryPage{page}); err != nil {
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
			business_type VARCHAR
		);
		INSERT INTO contracts VALUES
			(1, '施工'),
			(2, '监理'),
			(3, '施工');
	`, 20); err != nil {
		t.Fatal(err)
	}

	result, err := Run(
		context.Background(),
		store,
		db,
		model.QueryPageRunRequest{ID: page.ID},
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(result.Rows[0][0]); got != "施工" {
		t.Fatalf("default distinct option = %q, want 施工", got)
	}

	result, err = Run(
		context.Background(),
		store,
		db,
		model.QueryPageRunRequest{
			ID:     page.ID,
			Params: map[string]string{"business_type": "监理"},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(result.Rows[0][0]); got != "监理" {
		t.Fatalf("selected distinct option = %q, want 监理", got)
	}

	_, err = Run(
		context.Background(),
		store,
		db,
		model.QueryPageRunRequest{
			ID:     page.ID,
			Params: map[string]string{"business_type": "设计"},
		},
	)
	if err == nil || !strings.Contains(err.Error(), "下拉选项") {
		t.Fatalf("Run() error = %v, want invalid distinct option", err)
	}
}
