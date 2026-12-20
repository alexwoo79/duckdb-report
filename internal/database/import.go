package database

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/xuri/excelize/v2"
)

// Import loads a CSV, JSON, Parquet, Excel, or DuckDB source. File formats are
// materialized with CREATE OR REPLACE TABLE under the requested table name,
// while DuckDB files are attached as a catalog. When omitted, the source kind
// is inferred from the extension and the table or catalog name from the file.
// It returns the recorded source, current tables, and import log.
func (s *Service) Import(ctx context.Context, request model.ImportRequest) (model.ImportResult, error) {
	path, err := s.resolveFilePath(request.Path)
	if err != nil {
		return model.ImportResult{}, fmt.Errorf("resolve source path: %w", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return model.ImportResult{}, fmt.Errorf("open source file: %w", err)
	}
	if info.IsDir() {
		return model.ImportResult{}, errors.New("source path is a directory")
	}

	kind := strings.ToLower(strings.TrimSpace(request.Kind))
	if kind == "" {
		kind = strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	}
	table := strings.TrimSpace(request.Table)
	if table == "" {
		table = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	source := model.Source{Kind: kind, Path: path, Table: table, Sheet: request.Sheet}
	logEntries := make([]string, 0, 3)

	s.mu.Lock()
	switch kind {
	case "csv", "json", "parquet":
		query := fmt.Sprintf(
			"CREATE OR REPLACE TABLE %s AS SELECT * FROM %s(%s)",
			quoteIdentifier(table),
			readerForKind(kind),
			quoteLiteral(path),
		)
		if _, err := s.db.ExecContext(ctx, query); err != nil {
			s.mu.Unlock()
			return model.ImportResult{}, fmt.Errorf("import %s: %w", kind, err)
		}
		logEntries = append(logEntries, fmt.Sprintf("Imported %s as table %s", filepath.Base(path), table))
	case "xlsx", "xlsm":
		if err := s.importExcelLocked(ctx, path, table, request.Sheet); err != nil {
			s.mu.Unlock()
			return model.ImportResult{}, err
		}
		if source.Sheet == "" {
			source.Sheet = firstSheet(path)
		}
		logEntries = append(logEntries, fmt.Sprintf("Imported %s as table %s", filepath.Base(path), table))
	case "duckdb", "db":
		alias := table
		query := fmt.Sprintf("ATTACH IF NOT EXISTS %s AS %s", quoteLiteral(path), quoteIdentifier(alias))
		if _, err := s.db.ExecContext(ctx, query); err != nil {
			s.mu.Unlock()
			return model.ImportResult{}, fmt.Errorf("attach duckdb database: %w", err)
		}
		source.Kind = "duckdb"
		logEntries = append(logEntries, fmt.Sprintf("Attached %s as catalog %s", filepath.Base(path), alias))
	default:
		s.mu.Unlock()
		return model.ImportResult{}, fmt.Errorf("unsupported source type %q", kind)
	}
	s.mu.Unlock()

	tables, err := s.ListTables(ctx)
	if err != nil {
		return model.ImportResult{}, err
	}
	return model.ImportResult{Source: source, Tables: tables, Log: logEntries}, nil
}

func (s *Service) resolveFilePath(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", errors.New("file path is empty")
	}
	if s.baseDir != "" && !filepath.IsAbs(value) && !hasURIScheme(value) {
		value = filepath.Join(s.baseDir, filepath.FromSlash(value))
	}
	return filepath.Abs(value)
}

// DeleteSource detaches an attached DuckDB source or drops a table imported
// from a supported file format. Detaching a source that is already absent is
// treated as success.
func (s *Service) DeleteSource(ctx context.Context, source model.Source) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.deleteSourceLocked(ctx, source)
}

// ResetUserData drops every table and view in the current workspace database
// and detaches all DuckDB sources in sources. Dropping continues across
// remaining objects when individual statements fail, and all failures are
// returned together. It does not delete the underlying source files.
func (s *Service) ResetUserData(ctx context.Context, sources []model.Source) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var currentDatabase string
	if err := s.db.QueryRowContext(ctx, "SELECT current_database()").Scan(&currentDatabase); err != nil {
		return fmt.Errorf("read workspace database: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT table_schema, table_name, table_type
		FROM information_schema.tables
		WHERE table_catalog = ?
		  AND table_schema NOT IN ('information_schema', 'pg_catalog')
	`, currentDatabase)
	if err != nil {
		return fmt.Errorf("list workspace tables for reset: %w", err)
	}
	type tableDrop struct {
		schema string
		name   string
		kind   string
	}
	var tables []tableDrop
	for rows.Next() {
		var table tableDrop
		if err := rows.Scan(&table.schema, &table.name, &table.kind); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan workspace table for reset: %w", err)
		}
		tables = append(tables, table)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close workspace table list: %w", err)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate workspace tables for reset: %w", err)
	}
	sort.SliceStable(tables, func(i, j int) bool {
		return strings.EqualFold(tables[i].kind, "VIEW") && !strings.EqualFold(tables[j].kind, "VIEW")
	})
	var failures []error
	for _, table := range tables {
		kind := "TABLE"
		if strings.EqualFold(table.kind, "VIEW") {
			kind = "VIEW"
		}
		query := fmt.Sprintf(
			"DROP %s IF EXISTS %s.%s",
			kind,
			quoteIdentifier(table.schema),
			quoteIdentifier(table.name),
		)
		if _, err := s.db.ExecContext(ctx, query); err != nil {
			failures = append(failures, fmt.Errorf("drop %s.%s: %w", table.schema, table.name, err))
		}
	}
	for _, source := range sources {
		if source.Kind != "duckdb" {
			continue
		}
		if err := s.deleteSourceLocked(ctx, source); err != nil {
			failures = append(failures, err)
		}
	}
	if len(failures) > 0 {
		return fmt.Errorf("reset workspace data: %w", errors.Join(failures...))
	}
	return nil
}

func (s *Service) deleteSourceLocked(ctx context.Context, source model.Source) error {
	switch source.Kind {
	case "duckdb":
		_, err := s.db.ExecContext(ctx, "DETACH "+quoteIdentifier(source.Table))
		if err != nil && !strings.Contains(strings.ToLower(err.Error()), "not attached") {
			return fmt.Errorf("detach source %q: %w", source.Table, err)
		}
		return nil
	case "csv", "json", "parquet", "xlsx", "xlsm":
		_, err := s.db.ExecContext(ctx, "DROP TABLE IF EXISTS "+quoteIdentifier(source.Table))
		if err != nil {
			return fmt.Errorf("drop imported table %q: %w", source.Table, err)
		}
		return nil
	default:
		return fmt.Errorf("cannot delete unsupported source kind %q", source.Kind)
	}
}

// Reattach reconnects DuckDB sources in sources by attaching each saved path
// under its saved catalog name. Other source kinds are ignored, and the first
// attach error stops the operation.
func (s *Service) Reattach(ctx context.Context, sources []model.Source) error {
	for _, source := range sources {
		if source.Kind != "duckdb" {
			continue
		}
		s.mu.Lock()
		query := fmt.Sprintf(
			"ATTACH IF NOT EXISTS %s AS %s",
			quoteLiteral(source.Path),
			quoteIdentifier(source.Table),
		)
		_, err := s.db.ExecContext(ctx, query)
		s.mu.Unlock()
		if err != nil {
			return fmt.Errorf("reattach duckdb source %q: %w", source.Table, err)
		}
	}
	return nil
}

func (s *Service) importExcelLocked(ctx context.Context, path, table, sheet string) error {
	workbook, err := excelize.OpenFile(path)
	if err != nil {
		return fmt.Errorf("open excel workbook: %w", err)
	}
	defer func() { _ = workbook.Close() }()

	sheets := workbook.GetSheetList()
	if len(sheets) == 0 {
		return errors.New("excel workbook has no sheets")
	}
	if strings.TrimSpace(sheet) == "" {
		sheet = sheets[0]
	}
	rows, err := workbook.GetRows(sheet)
	if err != nil {
		return fmt.Errorf("read excel sheet %q: %w", sheet, err)
	}
	if len(rows) == 0 {
		return fmt.Errorf("excel sheet %q is empty", sheet)
	}

	temp, err := os.CreateTemp("", "duckdb-report-*.csv")
	if err != nil {
		return fmt.Errorf("create excel staging file: %w", err)
	}
	tempPath := temp.Name()
	defer func() { _ = os.Remove(tempPath) }()

	writer := csv.NewWriter(temp)
	writeErr := writer.WriteAll(rows)
	closeErr := temp.Close()
	if writeErr != nil {
		return fmt.Errorf("write excel staging csv: %w", writeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close excel staging csv: %w", closeErr)
	}

	query := fmt.Sprintf(
		"CREATE OR REPLACE TABLE %s AS SELECT * FROM read_csv_auto(%s, header = true)",
		quoteIdentifier(table),
		quoteLiteral(tempPath),
	)
	if _, err := s.db.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("load excel sheet %q into duckdb: %w", sheet, err)
	}
	return nil
}

func firstSheet(path string) string {
	workbook, err := excelize.OpenFile(path)
	if err != nil {
		return ""
	}
	defer func() { _ = workbook.Close() }()
	sheets := workbook.GetSheetList()
	if len(sheets) == 0 {
		return ""
	}
	return sheets[0]
}

func readerForKind(kind string) string {
	switch kind {
	case "json":
		return "read_json_auto"
	case "parquet":
		return "read_parquet"
	default:
		return "read_csv_auto"
	}
}
