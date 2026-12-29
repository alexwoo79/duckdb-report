package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/database"
	"github.com/alexwoo79/duckdb-report/internal/executil"
	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/alexwoo79/duckdb-report/internal/power"
	"github.com/alexwoo79/duckdb-report/internal/preview"
	"github.com/alexwoo79/duckdb-report/internal/report"
	"github.com/alexwoo79/duckdb-report/internal/runner"
	"github.com/alexwoo79/duckdb-report/internal/settings"
	"github.com/alexwoo79/duckdb-report/internal/share"
	"github.com/alexwoo79/duckdb-report/internal/update"
	appversion "github.com/alexwoo79/duckdb-report/internal/version"
	"github.com/alexwoo79/duckdb-report/internal/workspace"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App coordinates the desktop application's workspace, DuckDB service, report
// renderer, workflow runner, share manager, settings, and updater. Its exported
// methods are bound to the Wails frontend; short workspace and database
// operations are serialized through mu, while long-running render and workflow
// operations use workspaceLifecycleMu so they do not block unrelated UI calls.
type App struct {
	ctx                  context.Context
	store                *workspace.Store
	database             *database.Service
	renderer             reportService
	runner               workflowService
	shares               *share.Manager
	settings             *settings.Store
	config               model.AppSettings
	defaultWorkspace     string
	workspaceOverride    bool
	exampleFS            fs.FS
	quarto               string
	seedData             bool
	initErr              error
	updater              *update.Checker
	updates              updateState
	mu                   sync.Mutex
	workspaceLifecycleMu sync.RWMutex
	longOperationMu      sync.Mutex
	watchMu              sync.Mutex
	fileWatcher          *workspace.FileWatcher
	saveFileDialog       func(context.Context, runtime.SaveDialogOptions) (string, error)
}

type reportService interface {
	Environments(ctx context.Context) model.Environment
	Render(ctx context.Context, request model.RenderRequest) (model.RenderResult, error)
}

type workflowService interface {
	Run(
		ctx context.Context,
		request model.WorkflowRequest,
		emit runner.EventSink,
	) (model.WorkflowResult, error)
}

// NewApp loads persisted settings, opens the configured workspace and DuckDB
// database, and constructs the desktop services used by App. Initialization
// failures are retained and returned by exported methods so the frontend can
// report them after startup.
func NewApp(exampleFS fs.FS) *App {
	app := &App{
		updater: newUpdateChecker(),
	}
	report.EnsureRuntimePath()
	configDir, err := os.UserConfigDir()
	if err != nil {
		app.initErr = fmt.Errorf("find application data directory: %w", err)
		return app
	}
	configRoot := filepath.Join(configDir, "duckdb_report")
	settingsStore := settings.New(configRoot, configRoot)
	savedSettings, err := settingsStore.Load()
	if err != nil {
		app.initErr = err
		return app
	}
	root := savedSettings.Workspace
	override := strings.TrimSpace(os.Getenv("DUCKDB_REPORT_HOME"))
	if override != "" {
		root = override
	}
	if root == "" {
		root = configRoot
	}
	seedData := sameFilePath(root, configRoot)
	var store *workspace.Store
	if seedData {
		store, err = workspace.New(root, exampleFS)
	} else {
		store, err = workspace.Open(root, exampleFS)
	}
	if err != nil {
		app.initErr = err
		return app
	}
	db, err := database.OpenWithBaseDir(context.Background(), store.Database, store.Root)
	if err != nil {
		app.initErr = err
		return app
	}
	quarto, _ := exec.LookPath("quarto")
	renderer := report.NewRenderer(quarto, store, db)
	shares := share.New(store, db)
	shares.SetPowerAssertion(power.New())
	app.store = store
	app.database = db
	app.renderer = renderer
	app.runner = runner.New(store, db, renderer)
	app.shares = shares
	app.settings = settingsStore
	app.config = savedSettings
	app.defaultWorkspace = configRoot
	app.workspaceOverride = override != ""
	app.exampleFS = exampleFS
	app.quarto = quarto
	app.seedData = seedData
	return app
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	if a.initErr != nil {
		return
	}
	sources, err := a.store.LoadSources()
	if err != nil {
		a.initErr = err
		return
	}
	if err := a.database.Reattach(ctx, sources); err != nil {
		a.initErr = err
		return
	}
	if a.seedData {
		if err := a.ensureDemoData(ctx); err != nil {
			a.initErr = err
			return
		}
		if err := a.ensureExampleData(ctx); err != nil {
			a.initErr = err
		}
	}
	a.bindShareEvents()
	a.shares.StartAutoResume(ctx)
	a.startWorkspaceFileWatcher()
}

func (a *App) shutdown(context.Context) {
	a.stopWorkspaceFileWatcher()
	if a.shares != nil {
		a.shares.SetStateListener(nil)
		a.shares.Close()
	}
	if a.database != nil {
		_ = a.database.Close()
	}
}

func (a *App) startWorkspaceFileWatcher() {
	if a.ctx == nil || a.store == nil {
		return
	}
	a.stopWorkspaceFileWatcher()
	watcher, err := workspace.NewFileWatcher(a.store.Root, a.store.SQL, a.store.Templates, a.store.Runs)
	if err != nil {
		slog.Warn("start workspace file watcher", "error", err)
		return
	}
	a.watchMu.Lock()
	a.fileWatcher = watcher
	a.watchMu.Unlock()
	ctx := a.ctx
	go func() {
		for event := range watcher.Events() {
			runtime.EventsEmit(ctx, "workspace:fileChanged", event)
		}
	}()
}

func (a *App) stopWorkspaceFileWatcher() {
	a.watchMu.Lock()
	watcher := a.fileWatcher
	a.fileWatcher = nil
	a.watchMu.Unlock()
	if watcher != nil {
		if err := watcher.Close(); err != nil {
			slog.Warn("stop workspace file watcher", "error", err)
		}
	}
}

// Bootstrap returns the initial workspace snapshot needed by the frontend:
// workflow, SQL and template files, saved workflows, databases, tables,
// sources, runs, query pages, runtime environment, and settings. It returns any
// retained initialization error.
func (a *App) Bootstrap() (model.Bootstrap, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return model.Bootstrap{}, a.initErr
	}
	current, err := a.store.LoadWorkflow()
	if err != nil {
		return model.Bootstrap{}, err
	}
	sqlFiles, err := a.store.ListSQL()
	if err != nil {
		return model.Bootstrap{}, err
	}
	templates, err := a.store.ListTemplates()
	if err != nil {
		return model.Bootstrap{}, err
	}
	workflows, err := a.store.ListWorkflows()
	if err != nil {
		return model.Bootstrap{}, err
	}
	databases, err := a.database.ListDatabases(a.operationContext())
	if err != nil {
		return model.Bootstrap{}, err
	}
	tables, err := a.database.ListTables(a.operationContext())
	if err != nil {
		return model.Bootstrap{}, err
	}
	sources, err := a.store.LoadSources()
	if err != nil {
		return model.Bootstrap{}, err
	}
	runs, err := a.store.ListRuns()
	if err != nil {
		return model.Bootstrap{}, err
	}
	queryPages, err := a.store.LoadQueryPages()
	if err != nil {
		return model.Bootstrap{}, err
	}
	if tables == nil {
		tables = []model.TableRef{}
	}
	tables = a.filterLegacySampleTables(tables)
	if sqlFiles == nil {
		sqlFiles = []model.FileRef{}
	}
	if templates == nil {
		templates = []model.FileRef{}
	}
	if workflows == nil {
		workflows = []model.FileRef{}
	}
	if databases == nil {
		databases = []model.DatabaseRef{}
	}
	if sources == nil {
		sources = []model.Source{}
	}
	if runs == nil {
		runs = []model.RunInfo{}
	}
	if queryPages == nil {
		queryPages = []model.QueryPage{}
	}
	return model.Bootstrap{
		Workspace:   a.store.Root,
		Database:    a.store.Database,
		Workflow:    current,
		SQLFiles:    sqlFiles,
		Templates:   templates,
		Workflows:   workflows,
		Databases:   databases,
		Tables:      tables,
		Sources:     sources,
		Runs:        runs,
		QueryPages:  queryPages,
		Environment: a.renderer.Environments(a.operationContext()),
		Settings:    a.settingsInfoLocked(),
	}, nil
}

// ListRuns returns the report runs recorded in the active workspace.
func (a *App) ListRuns() ([]model.RunInfo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return nil, a.initErr
	}
	runs, err := a.store.ListRuns()
	if err != nil {
		return nil, err
	}
	if runs == nil {
		runs = []model.RunInfo{}
	}
	return runs, nil
}

func (a *App) displayName() string {
	if strings.TrimSpace(a.config.DisplayName) == "" {
		return "DuckDB Report Studio"
	}
	return a.config.DisplayName
}

// beginLongOperation captures workspace-bound services under mu, then releases
// mu before waiting on the long-operation mutex or running the task. The
// lifecycle read lock keeps the captured database and renderer alive while
// SaveSettings waits for a workspace switch. Lock order is always mu, then
// workspaceLifecycleMu; long operations never reacquire mu while holding the
// lifecycle lock.
func (a *App) beginLongOperation(
	timeout time.Duration,
	prepare func() error,
) (context.Context, func(), error) {
	a.mu.Lock()
	if a.initErr != nil {
		err := a.initErr
		a.mu.Unlock()
		return nil, nil, err
	}
	if prepare != nil {
		if err := prepare(); err != nil {
			a.mu.Unlock()
			return nil, nil, err
		}
	}
	a.workspaceLifecycleMu.RLock()
	baseContext := a.operationContext()
	a.mu.Unlock()

	a.longOperationMu.Lock()
	ctx, cancel := context.WithTimeout(baseContext, timeout)
	return ctx, func() {
		cancel()
		a.longOperationMu.Unlock()
		a.workspaceLifecycleMu.RUnlock()
	}, nil
}

func (a *App) previewHandler() *preview.Handler {
	return preview.NewHandler(func() *workspace.Store {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.store
	})
}

func (a *App) operationContext() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

type appWorkspaceRuntime struct {
	store    *workspace.Store
	database *database.Service
	renderer reportService
	runner   workflowService
}

func openWorkspaceRuntime(
	ctx context.Context,
	root string,
	exampleFS fs.FS,
	quarto string,
	seedData bool,
) (result appWorkspaceRuntime, err error) {
	var store *workspace.Store
	if seedData {
		store, err = workspace.New(root, exampleFS)
	} else {
		store, err = workspace.Open(root, exampleFS)
	}
	if err != nil {
		return appWorkspaceRuntime{}, err
	}
	db, err := database.OpenWithBaseDir(ctx, store.Database, store.Root)
	if err != nil {
		return appWorkspaceRuntime{}, err
	}
	defer func() {
		if err == nil || db == nil {
			return
		}
		if closeErr := db.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close workspace database after setup failure: %w", closeErr))
		}
	}()

	sources, err := store.LoadSources()
	if err != nil {
		return appWorkspaceRuntime{}, err
	}
	if err = db.Reattach(ctx, sources); err != nil {
		return appWorkspaceRuntime{}, err
	}
	if seedData {
		if err = ensureDemoData(ctx, store, db); err != nil {
			return appWorkspaceRuntime{}, err
		}
		if err = ensureExampleData(ctx, store, db); err != nil {
			return appWorkspaceRuntime{}, err
		}
	}

	renderer := report.NewRenderer(quarto, store, db)
	return appWorkspaceRuntime{
		store:    store,
		database: db,
		renderer: renderer,
		runner:   runner.New(store, db, renderer),
	}, nil
}

func (a *App) ensureDemoData(ctx context.Context) error {
	return ensureDemoData(ctx, a.store, a.database)
}

func ensureDemoData(ctx context.Context, store *workspace.Store, db *database.Service) error {
	tables, err := db.ListTables(ctx)
	if err != nil {
		return err
	}
	samplePath := filepath.Join(store.Data, "sales.csv")
	migrationMarker := filepath.Join(store.Root, ".demo-sales-owners-v1")
	tableExists := false
	for _, table := range tables {
		if table.Catalog == "workspace" && table.Schema == "main" && table.Name == "sales" {
			tableExists = true
			break
		}
	}
	if tableExists {
		if isDemoSalesSource(store, samplePath) {
			if _, err := os.Stat(migrationMarker); err == nil {
				imported, importErr := db.Import(ctx, model.ImportRequest{
					Path: samplePath, Table: "sales",
				})
				if importErr != nil {
					return fmt.Errorf("refresh sanitized starter sales data: %w", importErr)
				}
				if saveErr := store.SaveSource(imported.Source); saveErr != nil {
					return saveErr
				}
				if removeErr := os.Remove(migrationMarker); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
					return fmt.Errorf("finish demo sales owner migration: %w", removeErr)
				}
			}
		}
		return nil
	}
	if _, err := os.Stat(samplePath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("inspect starter sales data: %w", err)
	}
	imported, err := db.Import(ctx, model.ImportRequest{
		Path: samplePath, Table: "sales",
	})
	if err != nil {
		return fmt.Errorf("import starter sales data: %w", err)
	}
	if err := store.SaveSource(imported.Source); err != nil {
		return err
	}
	if err := os.Remove(migrationMarker); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("finish demo sales owner migration: %w", err)
	}
	return nil
}

func isDemoSalesSource(store *workspace.Store, samplePath string) bool {
	sources, err := store.LoadSources()
	if err != nil {
		return false
	}
	for _, source := range sources {
		if source.Table == "sales" && sameFilePath(source.Path, samplePath) {
			return true
		}
	}
	return false
}

func (a *App) ensureExampleData(ctx context.Context) error {
	return ensureExampleData(ctx, a.store, a.database)
}

func ensureExampleData(ctx context.Context, store *workspace.Store, db *database.Service) error {
	marker := filepath.Join(store.Root, ".monthly-sales-example-v1")
	if _, err := os.Stat(marker); err == nil {
		if _, queryErr := db.Query(ctx, "SELECT customers FROM kpi_summary LIMIT 0", 1); queryErr == nil {
			return nil
		}
	}
	exampleRoot := filepath.Join(store.Root, "examples", "monthly_sales")
	dataFiles := []struct {
		name  string
		table string
	}{
		{name: "customers.csv", table: "customers"},
		{name: "products.csv", table: "products"},
		{name: "orders.csv", table: "orders"},
		{name: "order_items.csv", table: "order_items"},
	}
	for _, source := range dataFiles {
		path := filepath.Join(exampleRoot, "data", source.name)
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			return nil
		} else if err != nil {
			return fmt.Errorf("inspect example data: %w", err)
		}
	}
	for _, source := range dataFiles {
		path := filepath.Join(exampleRoot, "data", source.name)
		imported, err := db.Import(ctx, model.ImportRequest{
			Path: path, Kind: "csv", Table: source.table,
		})
		if err != nil {
			return fmt.Errorf("seed example table %s: %w", source.table, err)
		}
		if err := store.SaveSource(imported.Source); err != nil {
			return err
		}
	}
	replacements := strings.NewReplacer(
		"{{start_date}}", "2026-01-01",
		"{{end_date}}", "2026-12-31",
		"{{top_n}}", "8",
	)
	for _, name := range []string{"01_join.sql", "02_summary.sql", "03_pivot.sql", "04_validation.sql"} {
		path := filepath.Join(exampleRoot, "sql", name)
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read example SQL %s: %w", name, err)
		}
		query := replacements.Replace(string(data))
		if _, err := db.Query(ctx, query, 500); err != nil {
			return fmt.Errorf("execute example SQL %s: %w", name, err)
		}
	}
	if err := os.WriteFile(marker, []byte("completed\n"), 0o644); err != nil {
		return fmt.Errorf("write example initialization marker: %w", err)
	}
	return nil
}

func (a *App) settingsInfoLocked() model.SettingsInfo {
	settingsPath := ""
	if a.settings != nil {
		settingsPath = a.settings.Path
	}
	currentWorkspace := ""
	if a.store != nil {
		currentWorkspace = a.store.Root
	}
	return model.SettingsInfo{
		DisplayName:       a.displayName(),
		Version:           appversion.Current,
		Build:             appversion.BuildLabel(),
		Workspace:         a.config.Workspace,
		CurrentWorkspace:  currentWorkspace,
		DefaultWorkspace:  a.defaultWorkspace,
		SettingsPath:      settingsPath,
		WorkspaceOverride: a.workspaceOverride,
		UIFontSize:        a.config.UIFontSize,
	}
}

func openWithSystem(path string) error {
	var command *exec.Cmd
	switch goruntime.GOOS {
	case "darwin":
		command = executil.Command("open", path)
	case "windows":
		command = executil.Command("rundll32", "url.dll,FileProtocolHandler", path)
	default:
		command = executil.Command("xdg-open", path)
	}
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("open with system application: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func sameFilePath(left, right string) bool {
	leftAbsolute, leftErr := filepath.Abs(left)
	rightAbsolute, rightErr := filepath.Abs(right)
	if leftErr != nil || rightErr != nil {
		return filepath.Clean(left) == filepath.Clean(right)
	}
	return filepath.Clean(leftAbsolute) == filepath.Clean(rightAbsolute)
}

func replaceFile(temporary, destination string) error {
	backup := ""
	if _, err := os.Stat(destination); err == nil {
		backup = destination + ".previous-" + time.Now().Format("20060102150405")
		if err := os.Rename(destination, backup); err != nil {
			return fmt.Errorf("back up existing duckdb export: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect duckdb export destination: %w", err)
	}
	if err := os.Rename(temporary, destination); err != nil {
		if backup != "" {
			_ = os.Rename(backup, destination)
		}
		return fmt.Errorf("replace duckdb export: %w", err)
	}
	if backup != "" {
		if err := os.Remove(backup); err != nil {
			return fmt.Errorf("remove previous duckdb export: %w", err)
		}
	}
	return nil
}
