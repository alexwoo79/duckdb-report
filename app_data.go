package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/database"
	"github.com/alexwoo79/duckdb-report/internal/model"
)

// LoadSQLCompletions returns the DuckDB catalog used by the SQL editor. Legacy
// sample tables are omitted for a migrated non-default workspace that carries
// the monthly-sales example marker. The lookup has a 30-second timeout.
func (a *App) LoadSQLCompletions() (model.SQLCompletionCatalog, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return model.SQLCompletionCatalog{}, a.initErr
	}
	ctx, cancel := context.WithTimeout(a.operationContext(), 30*time.Second)
	defer cancel()
	catalog, err := a.database.SQLCompletions(ctx)
	if err != nil {
		return model.SQLCompletionCatalog{}, err
	}
	if !a.hideLegacySampleTables() {
		return catalog, nil
	}
	filtered := make([]model.SQLCompletionTable, 0, len(catalog.Tables))
	for _, table := range catalog.Tables {
		if isLegacySampleTable(table.Catalog, table.Schema, table.Name) {
			continue
		}
		filtered = append(filtered, table)
	}
	catalog.Tables = filtered
	return catalog, nil
}

// ListSheets returns the sorted worksheet names in an Excel workbook. Non-Excel
// paths return an empty result without error.
func (a *App) ListSheets(path string) ([]string, error) {
	extension := strings.ToLower(filepath.Ext(path))
	if extension != ".xlsx" && extension != ".xlsm" {
		return nil, nil
	}
	return database.SortedSheets(path)
}

// ImportData imports a file or database source into the workspace database and
// persists its source metadata. SQL and file path handling are delegated to
// the database service.
func (a *App) ImportData(request model.ImportRequest) (model.ImportResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return model.ImportResult{}, a.initErr
	}
	result, err := a.database.Import(a.operationContext(), request)
	if err != nil {
		return model.ImportResult{}, err
	}
	if err := a.store.SaveSource(result.Source); err != nil {
		return model.ImportResult{}, err
	}
	return result, nil
}

// LoadDataCatalog returns the databases, tables, and persisted sources visible
// in the active workspace.
func (a *App) LoadDataCatalog() (model.DataCatalog, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return model.DataCatalog{}, a.initErr
	}
	return a.dataCatalogLocked()
}

// DeleteSource removes a source from the DuckDB session and from persisted
// workspace metadata, then returns the refreshed data catalog.
func (a *App) DeleteSource(source model.Source) (model.DataCatalog, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return model.DataCatalog{}, a.initErr
	}
	if err := a.database.DeleteSource(a.operationContext(), source); err != nil {
		return model.DataCatalog{}, err
	}
	if err := a.store.RemoveSource(source); err != nil {
		return model.DataCatalog{}, err
	}
	return a.dataCatalogLocked()
}

// ResetUserData drops user-created tables and views from the workspace
// database, detaches attached DuckDB sources, clears source metadata, and
// returns the refreshed data catalog.
func (a *App) ResetUserData() (model.DataCatalog, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return model.DataCatalog{}, a.initErr
	}
	sources, err := a.store.LoadSources()
	if err != nil {
		return model.DataCatalog{}, err
	}
	if err := a.database.ResetUserData(a.operationContext(), sources); err != nil {
		return model.DataCatalog{}, err
	}
	if err := a.store.ClearSources(); err != nil {
		return model.DataCatalog{}, err
	}
	return a.dataCatalogLocked()
}

// RunSQL executes a SQL script against the active workspace database and
// returns at most limit rows. Relative file paths are resolved from basePath,
// or from the workspace root when basePath is empty. The operation has a
// three-minute timeout.
func (a *App) RunSQL(query string, limit int, basePath string) (model.QueryResult, error) {
	return a.runSQL(query, limit, basePath, nil)
}

// RunSQLWithParams executes SQL with string values bound to DuckDB named
// parameters. Relative file paths and row limits follow the same rules as
// RunSQL, and the operation has a three-minute timeout.
func (a *App) RunSQLWithParams(
	query string,
	limit int,
	basePath string,
	params map[string]string,
) (model.QueryResult, error) {
	values := make(map[string]any, len(params))
	for key, value := range params {
		values[key] = value
	}
	return a.runSQL(query, limit, basePath, values)
}

func (a *App) runSQL(
	query string,
	limit int,
	basePath string,
	params map[string]any,
) (model.QueryResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return model.QueryResult{}, a.initErr
	}
	baseDir := a.store.Root
	if strings.TrimSpace(basePath) != "" {
		resolved, err := a.store.ResolveExisting(basePath)
		if err != nil {
			return model.QueryResult{}, err
		}
		baseDir = filepath.Dir(resolved)
	}
	expanded, err := database.ExpandScript(query, baseDir)
	if err != nil {
		return model.QueryResult{}, err
	}
	ctx, cancel := context.WithTimeout(a.operationContext(), 3*time.Minute)
	defer cancel()
	return a.database.QueryWithNamed(ctx, expanded, limit, params)
}

// WriteTableRow inserts or updates a row through the table editor API. The
// operation has a 30-second timeout.
func (a *App) WriteTableRow(
	request model.TableWriteRequest,
) (model.TableWriteResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return model.TableWriteResult{}, a.initErr
	}
	ctx, cancel := context.WithTimeout(a.operationContext(), 30*time.Second)
	defer cancel()
	return a.database.WriteTableRow(ctx, request)
}

// LoadTableEditorInfo returns columns, keys, and values needed by the table
// editor for the selected table. The lookup has a 30-second timeout.
func (a *App) LoadTableEditorInfo(
	table model.TableRef,
) (model.TableEditorInfo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return model.TableEditorInfo{}, a.initErr
	}
	ctx, cancel := context.WithTimeout(a.operationContext(), 30*time.Second)
	defer cancel()
	return a.database.LoadTableEditorInfo(ctx, table)
}

// LoadERDiagramInfo loads the optional ER_DIAGRAM workflow manifest for the
// catalog and schema selected by scope. The lookup has a 30-second timeout.
func (a *App) LoadERDiagramInfo(
	scope model.TableRef,
) (model.ERDiagramInfo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return model.ERDiagramInfo{}, a.initErr
	}
	ctx, cancel := context.WithTimeout(a.operationContext(), 30*time.Second)
	defer cancel()
	return a.database.LoadERDiagramInfo(ctx, scope)
}

// PreviewTableStructure validates and previews a table-structure change
// without applying it. The preview has a 30-second timeout.
func (a *App) PreviewTableStructure(
	request model.TableStructureRequest,
) (model.TableStructurePreview, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return model.TableStructurePreview{}, a.initErr
	}
	ctx, cancel := context.WithTimeout(a.operationContext(), 30*time.Second)
	defer cancel()
	return a.database.PreviewTableStructure(ctx, request)
}

// AlterTableStructure applies a previously described table-structure change to
// the workspace database. Schema changes have a three-minute timeout.
func (a *App) AlterTableStructure(
	request model.TableStructureRequest,
) (model.TableStructureResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return model.TableStructureResult{}, a.initErr
	}
	ctx, cancel := context.WithTimeout(a.operationContext(), 3*time.Minute)
	defer cancel()
	return a.database.AlterTableStructure(ctx, request)
}

func (a *App) dataCatalogLocked() (model.DataCatalog, error) {
	databases, err := a.database.ListDatabases(a.operationContext())
	if err != nil {
		return model.DataCatalog{}, err
	}
	tables, err := a.database.ListTables(a.operationContext())
	if err != nil {
		return model.DataCatalog{}, err
	}
	if tables == nil {
		tables = []model.TableRef{}
	}
	tables = a.filterLegacySampleTables(tables)
	if databases == nil {
		databases = []model.DatabaseRef{}
	}
	sources, err := a.store.LoadSources()
	if err != nil {
		return model.DataCatalog{}, err
	}
	if sources == nil {
		sources = []model.Source{}
	}
	return model.DataCatalog{
		Databases: databases,
		Tables:    tables,
		Sources:   sources,
	}, nil
}

var legacySampleTableNames = map[string]struct{}{
	"sales":                 {},
	"customers":             {},
	"products":              {},
	"orders":                {},
	"order_items":           {},
	"order_detail":          {},
	"monthly_summary":       {},
	"monthly_kpi_summary":   {},
	"sales_summary":         {},
	"kpi_summary":           {},
	"region_category_pivot": {},
	"validation_results":    {},
	"monthly_trend":         {},
	"product_ranking":       {},
}

func (a *App) filterLegacySampleTables(tables []model.TableRef) []model.TableRef {
	if !a.hideLegacySampleTables() {
		return tables
	}
	filtered := make([]model.TableRef, 0, len(tables))
	for _, table := range tables {
		if isLegacySampleTable(table.Catalog, table.Schema, table.Name) {
			continue
		}
		filtered = append(filtered, table)
	}
	return filtered
}

func (a *App) hideLegacySampleTables() bool {
	if a.seedData || a.store == nil {
		return false
	}
	_, err := os.Stat(filepath.Join(a.store.Root, ".monthly-sales-example-v1"))
	return err == nil
}

func isLegacySampleTable(catalog, schema, name string) bool {
	if catalog != "workspace" || schema != "main" {
		return false
	}
	_, ok := legacySampleTableNames[strings.ToLower(name)]
	return ok
}
