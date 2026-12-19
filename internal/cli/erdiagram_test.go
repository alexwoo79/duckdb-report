package cli

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexwoo79/duckdb-report/internal/database"
	"github.com/alexwoo79/duckdb-report/internal/workspace"
	"golang.org/x/image/font/gofont/goregular"
)

func TestERDiagramCommandExportsSVGAndPNG(t *testing.T) {
	root := t.TempDir()
	store, err := workspace.Open(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(context.Background(), store.Database)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Query(context.Background(), `
		CREATE TABLE customers(
			id BIGINT PRIMARY KEY,
			name VARCHAR
		);
		CREATE TABLE orders(
			id BIGINT PRIMARY KEY,
			customer_id BIGINT REFERENCES customers(id),
			total DECIMAL(18,2)
		);
		INSERT INTO customers VALUES (1, 'Alice');
		INSERT INTO orders VALUES (10, 1, 99.50);
	`, 1); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	var svgResult erDiagramExportResult
	runCLIJSON(t, []string{
		"--workspace", root,
		"er-diagram",
		"--format", "svg",
		"--output", "exports/orders.svg",
		"--table", "orders",
		"--json",
	}, &svgResult)
	if svgResult.Format != "svg" ||
		svgResult.View != "fields" ||
		svgResult.Theme != "dark" ||
		svgResult.Tables != 2 ||
		svgResult.Relations != 1 ||
		svgResult.Output != "exports/orders.svg" ||
		svgResult.Bytes == 0 {
		t.Fatalf("svg result = %#v", svgResult)
	}
	svgData, err := os.ReadFile(filepath.Join(root, "exports", "orders.svg"))
	if err != nil {
		t.Fatal(err)
	}
	svgText := string(svgData)
	for _, expected := range []string{
		"<svg",
		"customers",
		"orders",
		"customer_id",
		"customer_id · N:0..1",
	} {
		if !strings.Contains(svgText, expected) {
			t.Fatalf("SVG missing %q\n%s", expected, svgText)
		}
	}

	fontPath := filepath.Join(root, "test-font.ttf")
	if err := os.WriteFile(fontPath, goregular.TTF, 0o644); err != nil {
		t.Fatal(err)
	}
	var pngResult erDiagramExportResult
	runCLIJSON(t, []string{
		"--workspace", root,
		"er-diagram",
		"--format", "png",
		"--output", "exports/orders.png",
		"--table", "orders",
		"--theme", "light",
		"--scale", "1",
		"--font", fontPath,
		"--json",
	}, &pngResult)
	if pngResult.Format != "png" ||
		pngResult.View != "fields" ||
		pngResult.Theme != "light" ||
		pngResult.Tables != 2 ||
		pngResult.Relations != 1 ||
		pngResult.Bytes == 0 {
		t.Fatalf("png result = %#v", pngResult)
	}
	pngData, err := os.ReadFile(filepath.Join(root, "exports", "orders.png"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pngData[:8], []byte{137, 80, 78, 71, 13, 10, 26, 10}) {
		t.Fatalf("PNG signature = %v", pngData[:8])
	}
	config, err := png.DecodeConfig(bytes.NewReader(pngData))
	if err != nil {
		t.Fatal(err)
	}
	if config.Width <= 0 || config.Height <= 0 {
		t.Fatalf("PNG dimensions = %dx%d", config.Width, config.Height)
	}
}

func TestValidateERDiagramOutputFlag(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		output  string
		format  string
		wantErr bool
	}{
		{
			name:   "empty uses default",
			output: "",
			format: "svg",
		},
		{
			name:   "matching extension",
			output: "exports/graph.png",
			format: "png",
		},
		{
			name:    "mismatched extension",
			output:  "exports/graph.png",
			format:  "svg",
			wantErr: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			err := validateERDiagramOutputFlag(test.output, test.format)
			if test.wantErr && err == nil {
				t.Fatalf("validateERDiagramOutputFlag() error = nil")
			}
			if !test.wantErr && err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestERDiagramCommandPrefersManifest(t *testing.T) {
	root := t.TempDir()
	store, err := workspace.Open(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(context.Background(), store.Database)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Query(context.Background(), `
		CREATE TABLE source_table(id BIGINT PRIMARY KEY, name VARCHAR);
		CREATE TABLE target_table(id BIGINT PRIMARY KEY, source_id BIGINT);
		CREATE TABLE "ER_DIAGRAM"(
			sort_order INTEGER,
			relation_name VARCHAR,
			relation_label VARCHAR,
			cardinality VARCHAR,
			source_catalog VARCHAR,
			source_schema VARCHAR,
			source_table VARCHAR,
			source_columns VARCHAR,
			target_catalog VARCHAR,
			target_schema VARCHAR,
			target_table VARCHAR,
			target_columns VARCHAR,
			notes VARCHAR
		);
		INSERT INTO "ER_DIAGRAM" VALUES (
			1,
			'manifest relation · 06',
			'manifest label',
			'N:1',
			current_database(),
			current_schema(),
			'source_table',
			'["id"]',
			current_database(),
			current_schema(),
			'target_table',
			'["source_id"]',
			'from manifest'
		);
	`, 1); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	var result erDiagramExportResult
	runCLIJSON(t, []string{
		"--workspace", root,
		"er-diagram",
		"--format", "svg",
		"--output", "exports/manifest.svg",
		"--view", "workflow",
		"--json",
	}, &result)
	if result.View != "workflow" ||
		result.Tables != 2 ||
		result.Relations != 1 {
		t.Fatalf("manifest export result = %#v", result)
	}
	data, err := os.ReadFile(filepath.Join(root, "exports", "manifest.svg"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "manifest relation · 06") {
		t.Fatalf("SVG did not use ER_DIAGRAM manifest:\n%s", data)
	}
	if !strings.Contains(string(data), "manifest label · N:1") {
		t.Fatalf("SVG did not use optional relation metadata:\n%s", data)
	}
	if strings.Contains(string(data), "source_id") {
		t.Fatalf("workflow SVG should stay at table level:\n%s", data)
	}
}

func TestERDiagramCommandKeepsFieldAndWorkflowViewsSeparate(
	t *testing.T,
) {
	root := t.TempDir()
	store, err := workspace.Open(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(context.Background(), store.Database)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Query(context.Background(), `
		CREATE TABLE customers(
			id BIGINT PRIMARY KEY,
			name VARCHAR
		);
		CREATE TABLE orders(
			id BIGINT PRIMARY KEY,
			customer_id BIGINT REFERENCES customers(id),
			total DECIMAL(18,2)
		);
		CREATE TABLE "ER_DIAGRAM"(
			sort_order INTEGER,
			relation_name VARCHAR,
			source_catalog VARCHAR,
			source_schema VARCHAR,
			source_table VARCHAR,
			source_columns VARCHAR,
			target_catalog VARCHAR,
			target_schema VARCHAR,
			target_table VARCHAR,
			target_columns VARCHAR
		);
		INSERT INTO "ER_DIAGRAM" VALUES (
			1,
			'批次加载',
			current_database(),
			current_schema(),
			'customers',
			'["id"]',
			current_database(),
			current_schema(),
			'orders',
			'["customer_id"]'
		);
	`, 1); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	var fieldsResult erDiagramExportResult
	runCLIJSON(t, []string{
		"--workspace", root,
		"er-diagram",
		"--format", "svg",
		"--output", "exports/fields.svg",
		"--json",
	}, &fieldsResult)
	if fieldsResult.View != "fields" ||
		fieldsResult.Relations != 1 {
		t.Fatalf("fields result = %#v", fieldsResult)
	}
	fieldsData, err := os.ReadFile(filepath.Join(root, "exports", "fields.svg"))
	if err != nil {
		t.Fatal(err)
	}
	fieldsSVG := string(fieldsData)
	if !strings.Contains(fieldsSVG, "customer_id") ||
		strings.Contains(fieldsSVG, "批次加载") ||
		strings.Contains(fieldsSVG, `<g id="er-group-`) {
		t.Fatalf("fields SVG mixed workflow data:\n%s", fieldsSVG)
	}

	var workflowResult erDiagramExportResult
	runCLIJSON(t, []string{
		"--workspace", root,
		"er-diagram",
		"--format", "svg",
		"--view", "workflow",
		"--json",
	}, &workflowResult)
	if workflowResult.View != "workflow" ||
		workflowResult.Relations != 1 ||
		workflowResult.Output != "exports/er-diagram-workflow.svg" {
		t.Fatalf("workflow result = %#v", workflowResult)
	}
	workflowData, err := os.ReadFile(
		filepath.Join(root, "exports", "er-diagram-workflow.svg"),
	)
	if err != nil {
		t.Fatal(err)
	}
	workflowSVG := string(workflowData)
	if !strings.Contains(workflowSVG, "批次加载") ||
		!strings.Contains(workflowSVG, "Data Workflow") ||
		strings.Contains(workflowSVG, "customer_id") ||
		!strings.Contains(workflowSVG, `<g id="er-group-`) {
		t.Fatalf("workflow SVG mixed field data:\n%s", workflowSVG)
	}
}
