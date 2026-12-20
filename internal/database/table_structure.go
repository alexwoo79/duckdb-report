package database

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

// PreviewTableStructure validates a table-structure change and returns the DDL
// that would be executed, plus any warnings, without modifying the database.
func (s *Service) PreviewTableStructure(
	ctx context.Context,
	request model.TableStructureRequest,
) (model.TableStructurePreview, error) {
	request.Operation = strings.ToLower(strings.TrimSpace(request.Operation))
	s.mu.Lock()
	defer s.mu.Unlock()

	statement, _, warnings, err := s.prepareTableStructureLocked(ctx, request)
	if err != nil {
		return model.TableStructurePreview{}, err
	}
	return model.TableStructurePreview{
		Operation: request.Operation,
		SQL:       statement,
		Warnings:  warnings,
	}, nil
}

// AlterTableStructure prepares and executes a supported table-structure change
// against a writable base table and returns the resulting table and executed
// SQL. Use [Service.PreviewTableStructure] to inspect the statement first.
func (s *Service) AlterTableStructure(
	ctx context.Context,
	request model.TableStructureRequest,
) (model.TableStructureResult, error) {
	request.Operation = strings.ToLower(strings.TrimSpace(request.Operation))
	s.mu.Lock()
	defer s.mu.Unlock()

	statement, resultTable, _, err := s.prepareTableStructureLocked(ctx, request)
	if err != nil {
		return model.TableStructureResult{}, err
	}
	if _, err := s.db.ExecContext(ctx, statement); err != nil {
		return model.TableStructureResult{}, fmt.Errorf("alter table structure: %w", err)
	}
	return model.TableStructureResult{
		Table:     resultTable,
		Operation: request.Operation,
		SQL:       statement,
	}, nil
}

func (s *Service) prepareTableStructureLocked(
	ctx context.Context,
	request model.TableStructureRequest,
) (string, model.TableRef, []string, error) {
	tableType, columns, err := s.tableColumnsLocked(ctx, request.Table)
	if err != nil {
		return "", model.TableRef{}, nil, err
	}
	if !strings.EqualFold(tableType, "BASE TABLE") && !strings.EqualFold(tableType, "TABLE") {
		return "", model.TableRef{}, nil, fmt.Errorf(
			"table %q is %s and its structure cannot be altered here",
			request.Table.Name,
			tableType,
		)
	}
	readOnly, err := s.databaseReadOnlyLocked(ctx, request.Table.Catalog)
	if err != nil {
		return "", model.TableRef{}, nil, err
	}
	if readOnly {
		return "", model.TableRef{}, nil, fmt.Errorf("database %q is read-only", request.Table.Catalog)
	}
	keys, err := s.tableKeysLocked(ctx, request.Table)
	if err != nil {
		return "", model.TableRef{}, nil, err
	}
	return buildTableStructureStatement(request, columns, keys)
}

func buildTableStructureStatement(
	request model.TableStructureRequest,
	columns []model.ColumnRef,
	keys []model.TableKey,
) (string, model.TableRef, []string, error) {
	columnSet := make(map[string]model.ColumnRef, len(columns))
	for _, column := range columns {
		columnSet[column.Name] = column
	}
	requireColumn := func(name string) (model.ColumnRef, error) {
		column, ok := columnSet[name]
		if !ok {
			return model.ColumnRef{}, fmt.Errorf("column %q does not belong to table %q", name, request.Table.Name)
		}
		return column, nil
	}
	qualifiedTable := qualifiedTableName(request.Table)
	resultTable := request.Table
	warnings := []string{}
	requestedColumns := func() ([]string, error) {
		result := make([]string, 0, len(request.Columns))
		seen := make(map[string]struct{}, len(request.Columns))
		for _, value := range request.Columns {
			column := strings.TrimSpace(value)
			if _, err := requireColumn(column); err != nil {
				return nil, err
			}
			if _, duplicate := seen[column]; duplicate {
				return nil, fmt.Errorf("column %q is selected more than once", column)
			}
			seen[column] = struct{}{}
			result = append(result, quoteIdentifier(column))
		}
		if len(result) == 0 {
			return nil, errors.New("at least one key column is required")
		}
		return result, nil
	}

	switch request.Operation {
	case model.TableStructureRenameTable:
		newName := strings.TrimSpace(request.NewName)
		if err := validateNewIdentifier(newName, "table name"); err != nil {
			return "", model.TableRef{}, nil, err
		}
		if newName == request.Table.Name {
			return "", model.TableRef{}, nil, errors.New("new table name must be different")
		}
		resultTable.Name = newName
		return fmt.Sprintf(
				"ALTER TABLE %s RENAME TO %s",
				qualifiedTable,
				quoteIdentifier(newName),
			),
			resultTable,
			[]string{"依赖该表的视图不会自动更新。"},
			nil
	case model.TableStructureAddColumn:
		columnName := strings.TrimSpace(request.Column)
		if err := validateNewIdentifier(columnName, "column name"); err != nil {
			return "", model.TableRef{}, nil, err
		}
		if _, exists := columnSet[columnName]; exists {
			return "", model.TableRef{}, nil, fmt.Errorf("column %q already exists", columnName)
		}
		columnType := strings.TrimSpace(request.ColumnType)
		if !tableColumnTypePattern.MatchString(columnType) {
			return "", model.TableRef{}, nil, fmt.Errorf("unsupported column type %q", request.ColumnType)
		}
		return fmt.Sprintf(
				"ALTER TABLE %s ADD COLUMN %s %s",
				qualifiedTable,
				quoteIdentifier(columnName),
				columnType,
			),
			resultTable,
			[]string{"现有行会在新字段中得到 NULL。"},
			nil
	case model.TableStructureRenameColumn:
		columnName := strings.TrimSpace(request.Column)
		if _, err := requireColumn(columnName); err != nil {
			return "", model.TableRef{}, nil, err
		}
		newName := strings.TrimSpace(request.NewName)
		if err := validateNewIdentifier(newName, "column name"); err != nil {
			return "", model.TableRef{}, nil, err
		}
		if newName == columnName {
			return "", model.TableRef{}, nil, errors.New("new column name must be different")
		}
		if _, exists := columnSet[newName]; exists {
			return "", model.TableRef{}, nil, fmt.Errorf("column %q already exists", newName)
		}
		return fmt.Sprintf(
				"ALTER TABLE %s RENAME COLUMN %s TO %s",
				qualifiedTable,
				quoteIdentifier(columnName),
				quoteIdentifier(newName),
			),
			resultTable,
			[]string{"依赖旧字段名的视图或查询需要同步更新。"},
			nil
	case model.TableStructureAlterType:
		columnName := strings.TrimSpace(request.Column)
		if _, err := requireColumn(columnName); err != nil {
			return "", model.TableRef{}, nil, err
		}
		columnType := strings.TrimSpace(request.ColumnType)
		if !tableColumnTypePattern.MatchString(columnType) {
			return "", model.TableRef{}, nil, fmt.Errorf("unsupported column type %q", request.ColumnType)
		}
		return fmt.Sprintf(
				"ALTER TABLE %s ALTER COLUMN %s TYPE %s",
				qualifiedTable,
				quoteIdentifier(columnName),
				columnType,
			),
			resultTable,
			[]string{
				"现有值会尝试转换为新类型。",
				"如果字段参与索引或 CHECK 约束，DuckDB 可能拒绝该操作。",
			},
			nil
	case model.TableStructureDropColumn:
		columnName := strings.TrimSpace(request.Column)
		if _, err := requireColumn(columnName); err != nil {
			return "", model.TableRef{}, nil, err
		}
		if len(columns) <= 1 {
			return "", model.TableRef{}, nil, errors.New("cannot drop the last column")
		}
		return fmt.Sprintf(
				"ALTER TABLE %s DROP COLUMN %s",
				qualifiedTable,
				quoteIdentifier(columnName),
			),
			resultTable,
			[]string{
				"该字段的数据会被永久删除。",
				"依赖该字段的视图或约束可能导致操作失败。",
			},
			nil
	case model.TableStructureSetNotNull:
		columnName := strings.TrimSpace(request.Column)
		if _, err := requireColumn(columnName); err != nil {
			return "", model.TableRef{}, nil, err
		}
		return fmt.Sprintf(
				"ALTER TABLE %s ALTER COLUMN %s SET NOT NULL",
				qualifiedTable,
				quoteIdentifier(columnName),
			),
			resultTable,
			[]string{"如果现有数据包含 NULL，该操作会失败。"},
			nil
	case model.TableStructureDropNotNull:
		columnName := strings.TrimSpace(request.Column)
		if _, err := requireColumn(columnName); err != nil {
			return "", model.TableRef{}, nil, err
		}
		return fmt.Sprintf(
				"ALTER TABLE %s ALTER COLUMN %s DROP NOT NULL",
				qualifiedTable,
				quoteIdentifier(columnName),
			),
			resultTable,
			warnings,
			nil
	case model.TableStructureDropDefault:
		columnName := strings.TrimSpace(request.Column)
		if _, err := requireColumn(columnName); err != nil {
			return "", model.TableRef{}, nil, err
		}
		return fmt.Sprintf(
				"ALTER TABLE %s ALTER COLUMN %s DROP DEFAULT",
				qualifiedTable,
				quoteIdentifier(columnName),
			),
			resultTable,
			[]string{"已有数据不会改变；后续新增行将不再使用原默认值。"},
			nil
	case model.TableStructureAddPrimaryKey:
		for _, key := range keys {
			if key.Type == "PRIMARY KEY" {
				return "", model.TableRef{}, nil, errors.New("table already has a primary key")
			}
		}
		keyColumns, err := requestedColumns()
		if err != nil {
			return "", model.TableRef{}, nil, err
		}
		return fmt.Sprintf(
				"ALTER TABLE %s ADD PRIMARY KEY (%s)",
				qualifiedTable,
				strings.Join(keyColumns, ", "),
			),
			resultTable,
			[]string{
				"现有数据必须非空且在键字段组合上唯一，否则操作会失败。",
				"主键会创建 ART 索引，并禁止键字段包含 NULL。",
			},
			nil
	case model.TableStructureAddUniqueKey:
		keyColumns, err := requestedColumns()
		if err != nil {
			return "", model.TableRef{}, nil, err
		}
		requested := make(map[string]struct{}, len(request.Columns))
		for _, column := range request.Columns {
			requested[strings.TrimSpace(column)] = struct{}{}
		}
		for _, key := range keys {
			if key.Type != "UNIQUE" || len(key.Columns) != len(requested) {
				continue
			}
			same := true
			for _, column := range key.Columns {
				if _, ok := requested[column]; !ok {
					same = false
					break
				}
			}
			if same {
				return "", model.TableRef{}, nil, errors.New("an identical unique key already exists")
			}
		}
		return fmt.Sprintf(
				"ALTER TABLE %s ADD UNIQUE (%s)",
				qualifiedTable,
				strings.Join(keyColumns, ", "),
			),
			resultTable,
			[]string{
				"现有数据必须在键字段组合上唯一，否则操作会失败。",
				"唯一键会创建 ART 索引。",
			},
			nil
	default:
		return "", model.TableRef{}, nil, fmt.Errorf("unsupported table structure operation %q", request.Operation)
	}
}

func validateNewIdentifier(value, label string) error {
	if value == "" {
		return fmt.Errorf("%s is empty", label)
	}
	if strings.ContainsRune(value, '\x00') {
		return fmt.Errorf("%s contains an invalid character", label)
	}
	return nil
}

func (s *Service) databaseReadOnlyLocked(ctx context.Context, database string) (bool, error) {
	var readOnly bool
	if err := s.db.QueryRowContext(
		ctx,
		"SELECT readonly FROM duckdb_databases() WHERE database_name = ?",
		database,
	).Scan(&readOnly); err != nil {
		return false, fmt.Errorf("read database write mode: %w", err)
	}
	return readOnly, nil
}
