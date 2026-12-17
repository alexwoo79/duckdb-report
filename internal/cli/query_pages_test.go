package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/alexwoo79/duckdb-report/internal/workspace"
)

func TestQueryPageCommands(t *testing.T) {
	root := t.TempDir()
	store, err := workspace.Open(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveQueryPages([]model.QueryPage{
		{
			ID:      "page-sales",
			Name:    "Sales",
			SQL:     "SELECT $amount::INTEGER AS amount",
			MaxRows: 50,
			Parameters: []model.QueryPageParameter{
				{
					Key:          "amount",
					Label:        "Amount",
					Type:         model.QueryParamNumber,
					Required:     true,
					DefaultValue: "7",
				},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	var summaries []queryPageSummary
	runCLIJSON(t, []string{
		"--workspace", root,
		"query-page", "list",
		"--json",
	}, &summaries)
	if len(summaries) != 1 || summaries[0].ID != "page-sales" {
		t.Fatalf("query page list = %#v", summaries)
	}

	var page model.QueryPage
	runCLIJSON(t, []string{
		"--workspace", root,
		"query-page", "show", "page-sales",
		"--json",
	}, &page)
	if page.Name != "Sales" {
		t.Fatalf("query page = %#v", page)
	}

	var result model.QueryPageRunResult
	runCLIJSON(t, []string{
		"--workspace", root,
		"query-page", "run", "page-sales",
		"--param", "amount=12",
		"--json",
	}, &result)
	if got := fmt.Sprint(result.Rows[0][0]); got != "12" {
		t.Fatalf("query page amount = %q, want 12", got)
	}
}

func runCLIJSON(t *testing.T, args []string, target any) {
	t.Helper()
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	root := newRootCommand(nil)
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs(args)
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("ExecuteContext() error = %v, stderr = %s", err, stderr.String())
	}
	if err := json.Unmarshal(stdout.Bytes(), target); err != nil {
		t.Fatalf("decode command output: %v\n%s", err, stdout.String())
	}
}
