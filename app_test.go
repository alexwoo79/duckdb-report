package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexwoo79/duckdb-report/internal/database"
	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/alexwoo79/duckdb-report/internal/report"
	"github.com/alexwoo79/duckdb-report/internal/runner"
	"github.com/alexwoo79/duckdb-report/internal/settings"
	"github.com/alexwoo79/duckdb-report/internal/workflow"
	"github.com/alexwoo79/duckdb-report/internal/workspace"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func TestOutputPath(t *testing.T) {
	t.Parallel()
	runDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(runDir, "report.html"), []byte("report"), 0o644); err != nil {
		t.Fatal(err)
	}
	path, err := outputPath(runDir, "HTML")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != "report.html" {
		t.Fatalf("outputPath() = %q", path)
	}
	if _, err := outputPath(runDir, "pdf"); err == nil {
		t.Fatal("expected missing PDF output to fail")
	}
}

func TestCopyFile(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	source := filepath.Join(root, "source.pdf")
	destination := filepath.Join(root, "destination.pdf")
	if err := os.WriteFile(source, []byte("pdf-data"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(source, destination); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "pdf-data" {
		t.Fatalf("copied data = %q", data)
	}
}

func TestReplaceFile(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	destination := filepath.Join(root, "workspace.duckdb")
	temporary := filepath.Join(root, ".workspace.tmp")
	if err := os.WriteFile(destination, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(temporary, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := replaceFile(temporary, destination); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "new" {
		t.Fatalf("replaced data = %q", data)
	}
	if _, err := os.Stat(temporary); !os.IsNotExist(err) {
		t.Fatalf("temporary file still exists: %v", err)
	}
}

func TestSameFilePath(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "workspace.duckdb")
	if !sameFilePath(path, filepath.Join(root, ".", "workspace.duckdb")) {
		t.Fatal("expected equivalent paths to match")
	}
}

func TestListSQLCompletionFiles(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	files := []string{
		"data/sales.csv",
		"data/nested/report.parquet",
		"sql/query.sql",
		".hidden/secret.csv",
		"node_modules/ignored.csv",
	}
	for _, relative := range files {
		path := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("test"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	candidates, err := listSQLCompletionFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"data/",
		"data/nested/",
		"data/nested/report.parquet",
		"data/sales.csv",
		"sql/",
		"sql/query.sql",
	}
	if fmt.Sprint(candidates) != fmt.Sprint(want) {
		t.Fatalf("listSQLCompletionFiles() = %#v, want %#v", candidates, want)
	}
}

func newWorkspaceSwitchTestApp(t *testing.T, root string) *App {
	t.Helper()
	configRoot := t.TempDir()
	settingsStore := settings.New(configRoot, configRoot)
	if err := settingsStore.Save(model.AppSettings{
		DisplayName: "Switch Test",
		Workspace:   root,
		UIFontSize:  13,
	}); err != nil {
		t.Fatal(err)
	}
	configured, err := settingsStore.Load()
	if err != nil {
		t.Fatal(err)
	}
	store, err := workspace.New(root, os.DirFS("."))
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(t.Context(), store.Database)
	if err != nil {
		t.Fatal(err)
	}
	renderer := report.NewRenderer("", store, db)
	app := &App{
		store:            store,
		database:         db,
		renderer:         renderer,
		runner:           runner.New(store, db, renderer),
		settings:         settingsStore,
		config:           configured,
		defaultWorkspace: configRoot,
		exampleFS:        os.DirFS("."),
	}
	t.Cleanup(func() {
		if closeErr := app.database.Close(); closeErr != nil {
			t.Errorf("Close() error = %v", closeErr)
		}
	})
	return app
}

func TestSaveSQLAsCreatesMissingSQLDirectory(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	sqlDirectory := filepath.Join(root, "sql")
	app := &App{
		ctx: context.Background(),
		store: &workspace.Store{
			Root: root,
			SQL:  sqlDirectory,
		},
	}
	app.saveFileDialog = func(_ context.Context, options runtime.SaveDialogOptions) (string, error) {
		info, err := os.Stat(options.DefaultDirectory)
		if err != nil {
			t.Fatalf("default SQL directory was not created before save dialog: %v", err)
		}
		if !info.IsDir() {
			t.Fatalf("default SQL path is not a directory: %s", options.DefaultDirectory)
		}
		return filepath.Join(options.DefaultDirectory, options.DefaultFilename), nil
	}

	saved, err := app.SaveSQLAs("SELECT 1 AS value;\n")
	if err != nil {
		t.Fatalf("SaveSQLAs() error = %v", err)
	}
	if !strings.HasPrefix(saved.Path, "sql/") || filepath.Ext(saved.Path) != ".sql" {
		t.Fatalf("saved SQL path = %q, want a workspace SQL file", saved.Path)
	}
	content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(saved.Path)))
	if err != nil {
		t.Fatalf("read saved SQL file: %v", err)
	}
	if string(content) != "SELECT 1 AS value;\n" {
		t.Fatalf("saved SQL content = %q", content)
	}
}

func TestSaveShareQRCodeWritesPNG(t *testing.T) {
	t.Parallel()

	destination := filepath.Join(t.TempDir(), "custom-name")
	png := append(append([]byte{}, pngSignature...), []byte("qr-image")...)
	app := &App{ctx: context.Background()}
	app.saveFileDialog = func(
		_ context.Context,
		options runtime.SaveDialogOptions,
	) (string, error) {
		if options.Title != "保存分享二维码" {
			t.Fatalf("save dialog title = %q", options.Title)
		}
		if options.DefaultFilename != "张经理-分享二维码.png" {
			t.Fatalf("default filename = %q", options.DefaultFilename)
		}
		if len(options.Filters) != 1 ||
			options.Filters[0].DisplayName != "PNG 图片" ||
			options.Filters[0].Pattern != "*.png" {
			t.Fatalf("save dialog filters = %#v", options.Filters)
		}
		return destination, nil
	}

	saved, err := app.SaveShareQRCode(
		"张经理-分享二维码.png",
		base64.StdEncoding.EncodeToString(png),
	)
	if err != nil {
		t.Fatalf("SaveShareQRCode() error = %v", err)
	}
	if saved != destination+".png" {
		t.Fatalf("SaveShareQRCode() path = %q, want %q", saved, destination+".png")
	}
	content, err := os.ReadFile(saved)
	if err != nil {
		t.Fatalf("read saved QR code: %v", err)
	}
	if string(content) != string(png) {
		t.Fatalf("saved QR code bytes = %x, want %x", content, png)
	}
}

func TestSaveShareQRCodeCanceledDialogDoesNotWrite(t *testing.T) {
	t.Parallel()

	png := append(append([]byte{}, pngSignature...), []byte("qr-image")...)
	app := &App{ctx: context.Background()}
	app.saveFileDialog = func(
		context.Context,
		runtime.SaveDialogOptions,
	) (string, error) {
		return "", nil
	}

	saved, err := app.SaveShareQRCode(
		"张经理-分享二维码.png",
		base64.StdEncoding.EncodeToString(png),
	)
	if err != nil {
		t.Fatalf("SaveShareQRCode() error = %v", err)
	}
	if saved != "" {
		t.Fatalf("SaveShareQRCode() path = %q, want empty path", saved)
	}
}

func TestSaveShareQRCodeRejectsInvalidPNGBeforeDialog(t *testing.T) {
	t.Parallel()

	app := &App{ctx: context.Background()}
	app.saveFileDialog = func(
		context.Context,
		runtime.SaveDialogOptions,
	) (string, error) {
		t.Fatal("save dialog opened for invalid PNG data")
		return "", nil
	}

	if _, err := app.SaveShareQRCode(
		"share.png",
		base64.StdEncoding.EncodeToString([]byte("not a PNG")),
	); err == nil {
		t.Fatal("SaveShareQRCode() error = nil, want invalid PNG error")
	}
}

func TestParseShareQRCodeFilename(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input string
		want  string
	}{
		{input: "张经理-分享二维码.png", want: "张经理-分享二维码.png"},
		{input: `../张经理:销售.png`, want: "张经理_销售.png"},
		{input: "张经理-分享二维码", want: "张经理-分享二维码.png"},
		{input: "张经理-分享二维码.jpg", want: "张经理-分享二维码.png"},
		{input: "  ", want: "share-分享二维码.png"},
		{input: "...", want: "share-分享二维码.png"},
	}
	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			t.Parallel()
			if got := parseShareQRCodeFilename(test.input); got != test.want {
				t.Fatalf("parseShareQRCodeFilename(%q) = %q, want %q", test.input, got, test.want)
			}
		})
	}
}

func TestLoadDataCatalog(t *testing.T) {
	t.Parallel()
	app := newWorkspaceSwitchTestApp(t, t.TempDir())

	catalog, err := app.LoadDataCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if catalog.Databases == nil || catalog.Tables == nil || catalog.Sources == nil {
		t.Fatalf("LoadDataCatalog() returned nil collections: %#v", catalog)
	}
}

func TestWriteTableRow(t *testing.T) {
	t.Parallel()
	app := newWorkspaceSwitchTestApp(t, t.TempDir())
	if _, err := app.database.Query(t.Context(), `
		CREATE TABLE form_contacts(
			id BIGINT,
			name VARCHAR,
			active BOOLEAN DEFAULT true
		);
	`, 1); err != nil {
		t.Fatal(err)
	}
	catalog, err := app.LoadSQLCompletions()
	if err != nil {
		t.Fatal(err)
	}
	var table *model.SQLCompletionTable
	for i := range catalog.Tables {
		if catalog.Tables[i].Name == "form_contacts" {
			table = &catalog.Tables[i]
			break
		}
	}
	if table == nil {
		t.Fatalf("form_contacts table not found: %#v", catalog.Tables)
	}
	editor, err := app.LoadTableEditorInfo(model.TableRef{
		Catalog: table.Catalog,
		Schema:  table.Schema,
		Name:    table.Name,
		Type:    table.Type,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !editor.Writable ||
		editor.KeyType != "" ||
		len(editor.Columns) != 3 {
		t.Fatalf("table editor info = %#v", editor)
	}
	preview, err := app.PreviewTableStructure(model.TableStructureRequest{
		Operation:  model.TableStructureAddColumn,
		Table:      editor.Table,
		Column:     "note",
		ColumnType: "VARCHAR",
	})
	if err != nil {
		t.Fatal(err)
	}
	if preview.SQL == "" {
		t.Fatal("structure preview SQL is empty")
	}
	if _, err := app.AlterTableStructure(model.TableStructureRequest{
		Operation:  model.TableStructureAddColumn,
		Table:      editor.Table,
		Column:     "note",
		ColumnType: "VARCHAR",
	}); err != nil {
		t.Fatal(err)
	}

	result, err := app.WriteTableRow(model.TableWriteRequest{
		Operation: model.TableWriteInsert,
		Table: model.TableRef{
			Catalog: table.Catalog,
			Schema:  table.Schema,
			Name:    table.Name,
			Type:    table.Type,
		},
		Values: []model.TableValue{
			{Column: "id", Value: "7"},
			{Column: "name", Value: "Ada"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.RowsAffected != 1 {
		t.Fatalf("RowsAffected = %d, want 1", result.RowsAffected)
	}
	query, err := app.RunSQL(
		`SELECT id, name, active FROM form_contacts`,
		10,
		"",
	)
	if err != nil {
		t.Fatal(err)
	}
	if query.RowCount != 1 || fmt.Sprint(query.Rows[0][2]) != "true" {
		t.Fatalf("written row = %#v", query.Rows)
	}
}

func TestSaveSettingsSwitchesWorkspace(t *testing.T) {
	t.Parallel()
	oldRoot := t.TempDir()
	newRoot := filepath.Join(t.TempDir(), "next")
	app := newWorkspaceSwitchTestApp(t, oldRoot)
	previousDB := app.database

	info, err := app.SaveSettings(model.AppSettings{
		DisplayName: "Switch Test",
		Workspace:   newRoot,
		UIFontSize:  13,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !sameFilePath(app.store.Root, newRoot) {
		t.Fatalf("active workspace = %q, want %q", app.store.Root, newRoot)
	}
	if !sameFilePath(app.database.Path(), filepath.Join(newRoot, "workspace.duckdb")) {
		t.Fatalf("active database = %q", app.database.Path())
	}
	if !sameFilePath(info.CurrentWorkspace, newRoot) {
		t.Fatalf("settings current workspace = %q, want %q", info.CurrentWorkspace, newRoot)
	}
	for _, name := range []string{"data", "sql", "templates", "workflows", "runs"} {
		if _, err := os.Stat(filepath.Join(newRoot, name)); !os.IsNotExist(err) {
			t.Fatalf("custom workspace scaffold %q was created: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(newRoot, "workflows", "current.json")); !os.IsNotExist(err) {
		t.Fatalf("custom workspace workflow was created: %v", err)
	}
	bootstrap, err := app.Bootstrap()
	if err != nil {
		t.Fatal(err)
	}
	if bootstrap.SQLFiles == nil ||
		bootstrap.Templates == nil ||
		bootstrap.Workflows == nil ||
		bootstrap.Databases == nil ||
		bootstrap.Tables == nil ||
		bootstrap.Sources == nil ||
		bootstrap.Runs == nil ||
		bootstrap.QueryPages == nil {
		t.Fatalf("empty workspace collections must be non-nil: %#v", bootstrap)
	}
	if _, err := app.database.Query(t.Context(), "SELECT 1", 1); err != nil {
		t.Fatalf("query switched workspace: %v", err)
	}
	if _, err := previousDB.Query(t.Context(), "SELECT 1", 1); err == nil {
		t.Fatal("previous workspace database remained open")
	}
}

func TestSaveSettingsRebindsShareManagerToNewWorkspace(t *testing.T) {
	t.Parallel()
	oldRoot := t.TempDir()
	newRoot := filepath.Join(t.TempDir(), "next")

	targetStore, err := workspace.New(newRoot, os.DirFS("."))
	if err != nil {
		t.Fatal(err)
	}
	targetDB, err := database.OpenWithBaseDir(
		t.Context(),
		targetStore.Database,
		targetStore.Root,
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := targetDB.Query(
		t.Context(),
		"CREATE TABLE orders_after_switch AS SELECT 1 AS id",
		1,
	); err != nil {
		_ = targetDB.Close()
		t.Fatal(err)
	}
	if err := targetDB.Close(); err != nil {
		t.Fatal(err)
	}

	app := newWorkspaceSwitchTestApp(t, oldRoot)
	app.shares = newShareManager(app.store, app.database)

	if _, err := app.SaveSettings(model.AppSettings{
		DisplayName: "Switch Test",
		Workspace:   newRoot,
		UIFontSize:  13,
	}); err != nil {
		t.Fatal(err)
	}
	info, err := app.InspectWorkspaceShareSource()
	if err != nil {
		t.Fatalf("InspectWorkspaceShareSource() after workspace switch: %v", err)
	}
	found := false
	for _, dataset := range info.Datasets {
		if dataset.Name == "orders_after_switch" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("share source after workspace switch = %#v", info.Datasets)
	}
}

func TestSaveSettingsKeepsWorkspaceWhenSwitchFails(t *testing.T) {
	t.Parallel()
	oldRoot := t.TempDir()
	app := newWorkspaceSwitchTestApp(t, oldRoot)
	blocker := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blocker, []byte("blocked"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := app.SaveSettings(model.AppSettings{
		DisplayName: "Switch Test",
		Workspace:   filepath.Join(blocker, "workspace"),
		UIFontSize:  13,
	})
	if err == nil {
		t.Fatal("expected workspace switch to fail")
	}
	if !sameFilePath(app.store.Root, oldRoot) {
		t.Fatalf("active workspace changed after failure: %q", app.store.Root)
	}
	if _, err := app.database.Query(t.Context(), "SELECT 1", 1); err != nil {
		t.Fatalf("query previous workspace after failure: %v", err)
	}
	configured, err := app.settings.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !sameFilePath(configured.Workspace, oldRoot) {
		t.Fatalf("saved workspace = %q, want %q", configured.Workspace, oldRoot)
	}
}

func TestSaveSettingsDoesNotSeedExistingWorkspace(t *testing.T) {
	t.Parallel()
	oldRoot := t.TempDir()
	targetRoot := filepath.Join(t.TempDir(), "contract-workspace")
	target, err := workspace.Open(targetRoot, os.DirFS("."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := target.WriteText("sql/contract.sql", "SELECT 1"); err != nil {
		t.Fatal(err)
	}
	if _, err := target.WriteText("templates/contract.qmd", "# Contract"); err != nil {
		t.Fatal(err)
	}
	app := newWorkspaceSwitchTestApp(t, oldRoot)

	if _, err := app.SaveSettings(model.AppSettings{
		DisplayName: "Switch Test",
		Workspace:   targetRoot,
		UIFontSize:  13,
	}); err != nil {
		t.Fatal(err)
	}
	result, err := app.Bootstrap()
	if err != nil {
		t.Fatal(err)
	}
	if !sameFilePath(result.Workspace, targetRoot) {
		t.Fatalf("workspace = %q, want %q", result.Workspace, targetRoot)
	}
	if len(result.SQLFiles) != 1 || result.SQLFiles[0].Path != "sql/contract.sql" {
		t.Fatalf("SQL files = %#v", result.SQLFiles)
	}
	if len(result.Templates) != 1 || result.Templates[0].Path != "templates/contract.qmd" {
		t.Fatalf("templates = %#v", result.Templates)
	}
	if len(result.Tables) != 0 {
		t.Fatalf("starter tables were imported into existing workspace: %#v", result.Tables)
	}
}

func TestFilterLegacySampleTables(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".monthly-sales-example-v1"), []byte("completed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app := &App{
		store: &workspace.Store{Root: root},
	}
	tables := []model.TableRef{
		{Catalog: "workspace", Schema: "main", Name: "customers"},
		{Catalog: "workspace", Schema: "main", Name: "contract_source"},
		{Catalog: "external", Schema: "main", Name: "sales"},
	}
	filtered := app.filterLegacySampleTables(tables)
	if len(filtered) != 2 {
		t.Fatalf("filtered tables = %#v", filtered)
	}
	if filtered[0].Name != "contract_source" || filtered[1].Catalog != "external" {
		t.Fatalf("filtered tables = %#v", filtered)
	}
}

func TestBundledExampleSQLIsSelfContained(t *testing.T) {
	t.Parallel()
	paths, err := filepath.Glob(filepath.Join("example", "sql", "*.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no bundled example SQL files found")
	}
	for _, path := range paths {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(content), "{{") {
			t.Errorf("%s still requires an external preset parameter", path)
		}
	}
}

func TestBundledRExampleUsesPortableGraphicsDevice(t *testing.T) {
	t.Parallel()
	content, err := os.ReadFile(filepath.Join("example", "reports", "monthly_sales_r.qmd"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "dev: ragg_png") {
		t.Fatal("R example must use ragg_png to avoid X11 and cairo runtime dependencies")
	}
}

func TestBundledExampleQMDHasNoTemplateParameters(t *testing.T) {
	t.Parallel()
	paths, err := filepath.Glob(filepath.Join("example", "reports", "*.qmd"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no bundled example QMD files found")
	}
	for _, path := range paths {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(content), "{{") {
			t.Errorf("%s still requires a runtime template parameter", path)
		}
	}
}

func TestExampleWorkflowsAreValid(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"monthly_sales_python.json", "monthly_sales_r.json"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			data, err := os.ReadFile(filepath.Join("example", "workflows", name))
			if err != nil {
				t.Fatal(err)
			}
			var value model.Workflow
			if err := json.Unmarshal(data, &value); err != nil {
				t.Fatal(err)
			}
			if err := workflow.Validate(value); err != nil {
				t.Fatal(err)
			}
			if len(value.Steps) != 10 {
				t.Fatalf("steps = %d, want 10", len(value.Steps))
			}
			if fmt.Sprint(value.Presets[0].Params["path"]) == "" {
				t.Fatal("source preset path is empty")
			}
		})
	}
}

func TestEnsureExampleDataCreatesAnalysisTables(t *testing.T) {
	t.Parallel()
	store, err := workspace.New(t.TempDir(), os.DirFS("."))
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(context.Background(), store.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := db.Close(); closeErr != nil {
			t.Errorf("Close() error = %v", closeErr)
		}
	})
	app := &App{store: store, database: db}
	if err := app.ensureExampleData(context.Background()); err != nil {
		t.Fatal(err)
	}
	tables, err := db.ListTables(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	found := make(map[string]bool)
	for _, table := range tables {
		found[table.Name] = true
	}
	for _, expected := range []string{"customers", "orders", "order_detail", "sales_summary", "region_category_pivot"} {
		if !found[expected] {
			t.Fatalf("missing example table %q in %#v", expected, found)
		}
	}
	if _, err := db.Query(context.Background(), "CREATE OR REPLACE TABLE kpi_summary AS SELECT 1 AS orders", 1); err != nil {
		t.Fatal(err)
	}
	if err := app.ensureExampleData(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Query(context.Background(), "SELECT customers FROM kpi_summary LIMIT 1", 1); err != nil {
		t.Fatalf("stale example marker was not repaired: %v", err)
	}
}

func TestEnsureDemoDataSanitizesLegacyOwnerNames(t *testing.T) {
	t.Parallel()
	store, err := workspace.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(context.Background(), store.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := db.Close(); closeErr != nil {
			t.Errorf("Close() error = %v", closeErr)
		}
	})
	if _, err := db.Query(context.Background(), `
		CREATE TABLE sales(owner VARCHAR);
		INSERT INTO sales VALUES ('Legacy Owner');
	`, 1); err != nil {
		t.Fatal(err)
	}
	samplePath := filepath.Join(store.Data, "sales.csv")
	if err := store.SaveSource(model.Source{Kind: "csv", Path: samplePath, Table: "sales"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.Root, ".demo-sales-owners-v1"), []byte("reimport-pending\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app := &App{store: store, database: db}
	if err := app.ensureDemoData(context.Background()); err != nil {
		t.Fatal(err)
	}
	result, err := db.Query(context.Background(), "SELECT owner FROM sales", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Rows) == 0 || fmt.Sprint(result.Rows[0][0]) != "Demo Rep A" {
		t.Fatalf("sanitized owner = %#v", result.Rows)
	}
}

func TestParseERDiagramExportFilename(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		input       string
		wantName    string
		wantExt     string
		wantDisplay string
		wantErr     bool
	}{
		{
			name:        "svg file",
			input:       "er-diagram-orders.svg",
			wantName:    "er-diagram-orders.svg",
			wantExt:     ".svg",
			wantDisplay: "SVG 矢量图",
		},
		{
			name:        "png file with uppercase extension",
			input:       "ER-Diagram.PNG",
			wantName:    "ER-Diagram.png",
			wantExt:     ".png",
			wantDisplay: "PNG 高清图片",
		},
		{
			name:        "missing extension defaults to svg",
			input:       "er-diagram",
			wantName:    "er-diagram.svg",
			wantExt:     ".svg",
			wantDisplay: "SVG 矢量图",
		},
		{
			name:        "strips directories and invalid characters",
			input:       "../unsafe/图:表?.png",
			wantName:    "图_表_.png",
			wantExt:     ".png",
			wantDisplay: "PNG 高清图片",
		},
		{
			name:        "blank defaults to svg",
			input:       "   ",
			wantName:    "er-diagram.svg",
			wantExt:     ".svg",
			wantDisplay: "SVG 矢量图",
		},
		{
			name:    "rejects unsupported extension",
			input:   "er-diagram.exe",
			wantErr: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			name, format, err := parseERDiagramExportFilename(test.input)
			if test.wantErr {
				if err == nil {
					t.Fatalf("parseERDiagramExportFilename(%q) error = nil", test.input)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if name != test.wantName ||
				format.extension != test.wantExt ||
				format.displayName != test.wantDisplay {
				t.Fatalf(
					"parseERDiagramExportFilename(%q) = %q, %#v",
					test.input,
					name,
					format,
				)
			}
		})
	}
}

func TestDecodeERDiagramExport(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		payload string
		want    string
		wantErr bool
	}{
		{
			name:    "valid base64",
			payload: "  aGVsbG8=  ",
			want:    "hello",
		},
		{
			name:    "empty",
			payload: "  ",
			wantErr: true,
		},
		{
			name:    "invalid base64",
			payload: "not-base64",
			wantErr: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			data, err := decodeERDiagramExport(test.payload)
			if test.wantErr {
				if err == nil {
					t.Fatalf("decodeERDiagramExport(%q) error = nil", test.payload)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != test.want {
				t.Fatalf("decodeERDiagramExport(%q) = %q", test.payload, data)
			}
		})
	}
}
