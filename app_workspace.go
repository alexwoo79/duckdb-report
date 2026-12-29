package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// PickDataFile opens the native file picker for supported data files and
// returns the selected path, or an empty string when the dialog is canceled.
func (a *App) PickDataFile() (string, error) {
	if a.initErr != nil {
		return "", a.initErr
	}
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "选择 CSV、Excel、Parquet 或 DuckDB 文件",
		Filters: []runtime.FileFilter{
			{DisplayName: "数据文件", Pattern: "*.csv;*.xlsx;*.xlsm;*.json;*.parquet;*.duckdb;*.db"},
			{DisplayName: "所有文件", Pattern: "*.*"},
		},
	})
}

// PickSQLFile opens the native SQL file picker. Paths inside the active
// workspace are returned relative to the workspace root when possible.
func (a *App) PickSQLFile() (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return "", a.initErr
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "选择 SQL 文件",
		DefaultDirectory: a.store.SQL,
		Filters: []runtime.FileFilter{
			{DisplayName: "SQL 文件", Pattern: "*.sql"},
		},
	})
	if err != nil {
		return "", fmt.Errorf("choose sql file: %w", err)
	}
	if path == "" {
		return "", nil
	}
	relative, err := filepath.Rel(a.store.Root, path)
	if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(relative), nil
	}
	return path, nil
}

// PickWorkspaceDirectory opens the native directory picker for choosing a
// workspace root.
func (a *App) PickWorkspaceDirectory() (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return "", a.initErr
	}
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:                "选择 DuckDB Report Studio 工作区",
		DefaultDirectory:     a.store.Root,
		CanCreateDirectories: true,
	})
}

// OpenWorkspace opens the active workspace directory with the operating
// system's file manager.
func (a *App) OpenWorkspace() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return a.initErr
	}
	return openWithSystem(a.store.Root)
}

// ExportWorkspaceDuckDB prompts for a destination and writes a consistent
// snapshot of the active workspace database. The active database cannot be
// overwritten, and the copy has a 10-minute timeout.
func (a *App) ExportWorkspaceDuckDB() (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return "", a.initErr
	}
	destination, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "导出工作空间 DuckDB",
		DefaultFilename: "duckdb-report-workspace-" + time.Now().Format("20060102-150405") + ".duckdb",
		Filters: []runtime.FileFilter{
			{DisplayName: "DuckDB 数据库", Pattern: "*.duckdb"},
		},
	})
	if err != nil {
		return "", fmt.Errorf("choose duckdb export destination: %w", err)
	}
	if destination == "" {
		return "", nil
	}
	if !strings.HasSuffix(strings.ToLower(destination), ".duckdb") {
		destination += ".duckdb"
	}
	if sameFilePath(destination, a.store.Database) {
		return "", errors.New("cannot overwrite the active workspace database")
	}
	temporary := filepath.Join(
		filepath.Dir(destination),
		"."+filepath.Base(destination)+".tmp-"+time.Now().Format("20060102150405.000000000"),
	)
	if err := os.Remove(temporary); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("clear temporary duckdb export: %w", err)
	}
	ctx, cancel := context.WithTimeout(a.operationContext(), 10*time.Minute)
	defer cancel()
	if err := a.database.Snapshot(ctx, temporary); err != nil {
		return "", fmt.Errorf("export workspace duckdb: %w", err)
	}
	if err := replaceFile(temporary, destination); err != nil {
		_ = os.Remove(temporary)
		return "", err
	}
	return destination, nil
}

// SaveSettings validates and persists application settings. When the workspace
// changes, SaveSettings prepares the new workspace before switching services so
// a failed setup leaves the current workspace active. Switching is rejected
// when DUCKDB_REPORT_HOME controls the workspace.
func (a *App) SaveSettings(value model.AppSettings) (model.SettingsInfo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return model.SettingsInfo{}, a.initErr
	}
	if a.settings == nil {
		return model.SettingsInfo{}, errors.New("settings store is not available")
	}
	workspacePath := strings.TrimSpace(value.Workspace)
	if workspacePath == "" {
		return model.SettingsInfo{}, errors.New("workspace path is empty")
	}
	workspaceRoot, err := filepath.Abs(workspacePath)
	if err != nil {
		return model.SettingsInfo{}, fmt.Errorf("resolve workspace path: %w", err)
	}
	value.Workspace = workspaceRoot
	switchWorkspace := !sameFilePath(workspaceRoot, a.store.Root)
	if switchWorkspace && a.workspaceOverride {
		return model.SettingsInfo{}, errors.New("workspace is controlled by DUCKDB_REPORT_HOME")
	}

	var candidate *appWorkspaceRuntime
	nextSeedData := a.seedData
	if switchWorkspace {
		seedData := sameFilePath(workspaceRoot, a.defaultWorkspace)
		ctx, cancel := context.WithTimeout(a.operationContext(), 5*time.Minute)
		prepared, prepareErr := openWorkspaceRuntime(ctx, workspaceRoot, a.exampleFS, a.quarto, seedData)
		cancel()
		if prepareErr != nil {
			return model.SettingsInfo{}, fmt.Errorf("switch workspace: %w", prepareErr)
		}
		value.Workspace = prepared.store.Root
		candidate = &prepared
		nextSeedData = seedData
	}

	if err := a.settings.Save(value); err != nil {
		if candidate != nil {
			if closeErr := candidate.database.Close(); closeErr != nil {
				return model.SettingsInfo{}, errors.Join(
					err,
					fmt.Errorf("close candidate workspace database: %w", closeErr),
				)
			}
		}
		return model.SettingsInfo{}, err
	}
	normalized, err := a.settings.Load()
	if err != nil {
		if candidate != nil {
			if closeErr := candidate.database.Close(); closeErr != nil {
				return model.SettingsInfo{}, errors.Join(
					err,
					fmt.Errorf("close candidate workspace database: %w", closeErr),
				)
			}
		}
		return model.SettingsInfo{}, err
	}

	if candidate != nil {
		a.workspaceLifecycleMu.Lock()
		defer a.workspaceLifecycleMu.Unlock()
	}
	previousDatabase := a.database
	if candidate != nil {
		if a.shares != nil {
			a.shares.SetStateListener(nil)
			a.shares.Close()
		}
		a.shares = newShareManager(candidate.store, candidate.database)
		if a.ctx != nil {
			a.bindShareEvents()
			a.shares.StartAutoResume(a.ctx)
			runtime.EventsEmit(a.ctx, "share:stateChanged", a.shares.State())
		}
		a.store = candidate.store
		a.database = candidate.database
		a.renderer = candidate.renderer
		a.runner = candidate.runner
		a.seedData = nextSeedData
		a.stopWorkspaceFileWatcher()
		a.startWorkspaceFileWatcher()
	}
	a.config = normalized
	if a.ctx != nil {
		runtime.WindowSetTitle(a.ctx, a.displayName())
	}
	if candidate != nil && previousDatabase != nil {
		if err := previousDatabase.Close(); err != nil {
			slog.Warn("close previous workspace database", "error", err)
		}
	}
	return a.settingsInfoLocked(), nil
}

// ReadText reads a text file through the active workspace store. Paths are
// resolved within the workspace root.
func (a *App) ReadText(path string) (model.FileContent, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return model.FileContent{}, a.initErr
	}
	return a.store.ReadText(path)
}

// SaveText writes text through the active workspace store and returns the saved
// file content metadata. Paths are resolved within the workspace root.
func (a *App) SaveText(path, content string) (model.FileContent, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return model.FileContent{}, a.initErr
	}
	return a.store.WriteText(path, content)
}

type workspaceTextFormat struct {
	extension   string
	title       string
	prefix      string
	displayName string
}

// SaveSQLAs prompts for a destination inside the active workspace and saves a
// new or copied SQL file. It returns an empty result when the dialog is
// canceled and rejects destinations outside the workspace.
func (a *App) SaveSQLAs(content string) (model.FileContent, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return model.FileContent{}, a.initErr
	}
	return a.saveWorkspaceTextAs(content, workspaceTextFormat{
		extension:   ".sql",
		title:       "新建或另存 SQL 文件",
		prefix:      "query-",
		displayName: "SQL 文件",
	}, a.store.SQL)
}

// SaveQMDAs prompts for a destination inside the active workspace and saves a
// new or copied Quarto QMD template. It returns an empty result when the dialog
// is canceled and rejects destinations outside the workspace.
func (a *App) SaveQMDAs(content string) (model.FileContent, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return model.FileContent{}, a.initErr
	}
	return a.saveWorkspaceTextAs(content, workspaceTextFormat{
		extension:   ".qmd",
		title:       "新建或另存 QMD 文件",
		prefix:      "report-",
		displayName: "Quarto QMD 文件",
	}, a.store.Templates)
}

func (a *App) saveWorkspaceTextAs(
	content string,
	format workspaceTextFormat,
	defaultDirectory string,
) (model.FileContent, error) {
	kind := strings.ToUpper(strings.TrimPrefix(format.extension, "."))
	if err := os.MkdirAll(defaultDirectory, 0o755); err != nil {
		return model.FileContent{}, fmt.Errorf("create %s directory: %w", kind, err)
	}
	options := runtime.SaveDialogOptions{
		Title:            format.title,
		DefaultDirectory: defaultDirectory,
		DefaultFilename:  format.prefix + time.Now().Format("20060102-150405") + format.extension,
		Filters: []runtime.FileFilter{
			{DisplayName: format.displayName, Pattern: "*" + format.extension},
		},
	}
	saveFileDialog := a.saveFileDialog
	if saveFileDialog == nil {
		saveFileDialog = runtime.SaveFileDialog
	}
	path, err := saveFileDialog(a.ctx, options)
	if err != nil {
		return model.FileContent{}, fmt.Errorf("choose %s destination: %w", kind, err)
	}
	if path == "" {
		return model.FileContent{}, nil
	}
	if !strings.HasSuffix(strings.ToLower(path), format.extension) {
		path += format.extension
	}
	relative, err := filepath.Rel(a.store.Root, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return model.FileContent{}, fmt.Errorf("%s 文件必须保存在当前工作区内", kind)
	}
	return a.store.WriteText(filepath.ToSlash(relative), content)
}
