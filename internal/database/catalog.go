package database

import (
	"context"
	"fmt"
	"sort"

	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/xuri/excelize/v2"
)

// ListTables returns user-visible tables and views, excluding DuckDB system
// schemas, ordered by catalog, schema, and table name.
func (s *Service) ListTables(ctx context.Context) ([]model.TableRef, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.QueryContext(ctx, `
		SELECT table_catalog, table_schema, table_name, table_type
		FROM information_schema.tables
		WHERE table_schema NOT IN ('information_schema', 'pg_catalog')
		ORDER BY table_catalog, table_schema, table_name
	`)
	if err != nil {
		return nil, fmt.Errorf("list duckdb tables: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var result []model.TableRef
	for rows.Next() {
		var table model.TableRef
		if err := rows.Scan(&table.Catalog, &table.Schema, &table.Name, &table.Type); err != nil {
			return nil, fmt.Errorf("scan duckdb table: %w", err)
		}
		result = append(result, table)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate duckdb tables: %w", err)
	}
	return result, nil
}

// ListDatabases returns attached databases other than DuckDB's system and temp
// databases. The current database is ordered first, followed by name.
func (s *Service) ListDatabases(ctx context.Context) ([]model.DatabaseRef, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var currentDatabase string
	if err := s.db.QueryRowContext(ctx, "SELECT current_database()").Scan(&currentDatabase); err != nil {
		return nil, fmt.Errorf("read current database: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT
			database_name,
			COALESCE(path, ''),
			COALESCE(type, ''),
			COALESCE(readonly, false)
		FROM duckdb_databases()
		WHERE database_name NOT IN ('system', 'temp')
		ORDER BY database_name
	`)
	if err != nil {
		return nil, fmt.Errorf("list duckdb databases: %w", err)
	}
	defer func() { _ = rows.Close() }()

	result := []model.DatabaseRef{}
	for rows.Next() {
		var database model.DatabaseRef
		if err := rows.Scan(
			&database.Name,
			&database.Path,
			&database.Type,
			&database.ReadOnly,
		); err != nil {
			return nil, fmt.Errorf("scan duckdb database: %w", err)
		}
		database.IsCurrent = database.Name == currentDatabase
		result = append(result, database)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate duckdb databases: %w", err)
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].IsCurrent != result[j].IsCurrent {
			return result[i].IsCurrent
		}
		return result[i].Name < result[j].Name
	})
	return result, nil
}

// SQLCompletions builds a catalog of user table and view columns, types,
// nullability, defaults, functions, and keywords for SQL editor completion.
// Optional function and keyword lookup failures do not block table completion.
func (s *Service) SQLCompletions(ctx context.Context) (model.SQLCompletionCatalog, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.QueryContext(ctx, `
		SELECT
			c.table_catalog,
			c.table_schema,
			c.table_name,
			COALESCE(t.table_type, ''),
			c.column_name,
			COALESCE(c.data_type, ''),
			COALESCE(c.is_nullable = 'YES', false),
			COALESCE(c.column_default, '')
		FROM information_schema.columns c
		LEFT JOIN information_schema.tables t
			ON t.table_catalog = c.table_catalog
			AND t.table_schema = c.table_schema
			AND t.table_name = c.table_name
		WHERE c.table_schema NOT IN ('information_schema', 'pg_catalog')
		ORDER BY c.table_catalog, c.table_schema, c.table_name, c.ordinal_position
	`)
	if err != nil {
		return model.SQLCompletionCatalog{}, fmt.Errorf("list sql completion columns: %w", err)
	}
	defer func() { _ = rows.Close() }()

	catalog := model.SQLCompletionCatalog{Tables: []model.SQLCompletionTable{}}
	tableIndexes := make(map[string]int)
	for rows.Next() {
		var (
			tableCatalog string
			tableSchema  string
			tableName    string
			tableType    string
			columnName   string
			columnType   string
			nullable     bool
			defaultValue string
		)
		if err := rows.Scan(
			&tableCatalog,
			&tableSchema,
			&tableName,
			&tableType,
			&columnName,
			&columnType,
			&nullable,
			&defaultValue,
		); err != nil {
			return model.SQLCompletionCatalog{}, fmt.Errorf("scan sql completion column: %w", err)
		}
		key := tableCatalog + "\x00" + tableSchema + "\x00" + tableName
		tableIndex, exists := tableIndexes[key]
		if !exists {
			tableIndex = len(catalog.Tables)
			tableIndexes[key] = tableIndex
			catalog.Tables = append(catalog.Tables, model.SQLCompletionTable{
				Catalog: tableCatalog,
				Schema:  tableSchema,
				Name:    tableName,
				Type:    tableType,
				Columns: []model.ColumnRef{},
			})
		}
		catalog.Tables[tableIndex].Columns = append(
			catalog.Tables[tableIndex].Columns,
			model.ColumnRef{
				Name:         columnName,
				Type:         columnType,
				Nullable:     nullable,
				DefaultValue: defaultValue,
			},
		)
	}
	if err := rows.Err(); err != nil {
		return model.SQLCompletionCatalog{}, fmt.Errorf("iterate sql completion columns: %w", err)
	}
	if err := rows.Close(); err != nil {
		return model.SQLCompletionCatalog{}, fmt.Errorf("close sql completion columns: %w", err)
	}

	// Functions and keywords improve completion but must not break table completion.
	catalog.Functions = s.completionFunctionsLocked(ctx)
	catalog.Keywords = s.completionKeywordsLocked(ctx)
	return catalog, nil
}

func (s *Service) completionFunctionsLocked(ctx context.Context) []model.SQLCompletionFunction {
	functions := []model.SQLCompletionFunction{}
	rows, err := s.db.QueryContext(ctx, `
		SELECT
			function_name,
			any_value(function_type),
			COALESCE(max(description), ''),
			COALESCE(any_value(array_to_string(parameters, ', ')), ''),
			COALESCE(any_value(return_type), '')
		FROM duckdb_functions()
		WHERE regexp_matches(function_name, '^[a-z_][a-z0-9_]*$')
		GROUP BY function_name
		ORDER BY function_name
	`)
	if err != nil {
		return functions
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var name, kind, description, parameters, returnType string
		if err := rows.Scan(&name, &kind, &description, &parameters, &returnType); err != nil {
			return functions
		}
		signature := name + "(" + parameters + ")"
		if returnType != "" {
			signature += " → " + returnType
		}
		functions = append(functions, model.SQLCompletionFunction{
			Name:        name,
			Kind:        kind,
			Signature:   signature,
			Description: description,
		})
	}
	return functions
}

func (s *Service) completionKeywordsLocked(ctx context.Context) []string {
	keywords := []string{}
	rows, err := s.db.QueryContext(ctx, `SELECT keyword_name FROM duckdb_keywords() ORDER BY keyword_name`)
	if err != nil {
		return keywords
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var keyword string
		if err := rows.Scan(&keyword); err != nil {
			return keywords
		}
		keywords = append(keywords, keyword)
	}
	return keywords
}

// SortedSheets returns the worksheet names in an Excel workbook in lexical
// order. It returns an error if the workbook cannot be opened.
func SortedSheets(path string) ([]string, error) {
	workbook, err := excelize.OpenFile(path)
	if err != nil {
		return nil, fmt.Errorf("open excel workbook: %w", err)
	}
	defer func() { _ = workbook.Close() }()
	sheets := workbook.GetSheetList()
	sort.Strings(sheets)
	return sheets, nil
}
