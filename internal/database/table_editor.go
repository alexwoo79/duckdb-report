package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

// WriteTableRow inserts or updates a row in a writable base table. It accepts
// only the insert and update operations, rejects views and read-only databases,
// and returns the affected row count together with the generated SQL.
func (s *Service) WriteTableRow(
	ctx context.Context,
	request model.TableWriteRequest,
) (model.TableWriteResult, error) {
	request.Operation = strings.ToLower(strings.TrimSpace(request.Operation))
	if request.Operation != model.TableWriteInsert && request.Operation != model.TableWriteUpdate {
		return model.TableWriteResult{}, fmt.Errorf("unsupported table write operation %q", request.Operation)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tableType, columns, err := s.tableColumnsLocked(ctx, request.Table)
	if err != nil {
		return model.TableWriteResult{}, err
	}
	if !strings.EqualFold(tableType, "BASE TABLE") && !strings.EqualFold(tableType, "TABLE") {
		return model.TableWriteResult{}, fmt.Errorf(
			"table %q is %s and cannot be modified through the row editor",
			request.Table.Name,
			tableType,
		)
	}
	readOnly, err := s.databaseReadOnlyLocked(ctx, request.Table.Catalog)
	if err != nil {
		return model.TableWriteResult{}, err
	}
	if readOnly {
		return model.TableWriteResult{}, fmt.Errorf("database %q is read-only", request.Table.Catalog)
	}

	statement, args, err := buildTableWriteStatement(request, columns)
	if err != nil {
		return model.TableWriteResult{}, err
	}
	result, err := s.db.ExecContext(ctx, statement, args...)
	if err != nil {
		return model.TableWriteResult{}, fmt.Errorf("execute table write: %w", err)
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return model.TableWriteResult{}, fmt.Errorf("read table write row count: %w", err)
	}
	return model.TableWriteResult{
		Table:        request.Table,
		Operation:    request.Operation,
		RowsAffected: rowsAffected,
		SQL:          statement,
	}, nil
}

// LoadTableEditorInfo returns the editor metadata for table, including columns,
// keys, relationships, estimated row count, source SQL, and whether the table
// can be modified. Views are reported as non-writable.
func (s *Service) LoadTableEditorInfo(
	ctx context.Context,
	table model.TableRef,
) (model.TableEditorInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	tableType, columns, err := s.tableColumnsLocked(ctx, table)
	if err != nil {
		return model.TableEditorInfo{}, err
	}
	readOnly, err := s.databaseReadOnlyLocked(ctx, table.Catalog)
	if err != nil {
		return model.TableEditorInfo{}, err
	}
	table.Type = tableType
	info := model.TableEditorInfo{
		Table:       table,
		Columns:     columns,
		Keys:        []model.TableKey{},
		KeyColumns:  []string{},
		Relations:   []model.TableRelation{},
		ColumnCount: int64(len(columns)),
		Writable: !readOnly &&
			(strings.EqualFold(tableType, "BASE TABLE") || strings.EqualFold(tableType, "TABLE")),
	}

	var indexCount int64
	err = s.db.QueryRowContext(ctx, `
		SELECT
			COALESCE(estimated_size, 0),
			COALESCE(column_count, 0),
			COALESCE(index_count, 0),
			COALESCE(comment, ''),
			COALESCE(sql, '')
		FROM duckdb_tables()
		WHERE database_name = ?
		  AND schema_name = ?
		  AND table_name = ?
	`, table.Catalog, table.Schema, table.Name).Scan(
		&info.EstimatedRows,
		&info.ColumnCount,
		&indexCount,
		&info.Comment,
		&info.SQL,
	)
	switch {
	case err == nil:
	case errors.Is(err, sql.ErrNoRows):
		if err := s.db.QueryRowContext(ctx, `
			SELECT
				COALESCE(column_count, 0),
				COALESCE(comment, ''),
				COALESCE(sql, '')
			FROM duckdb_views()
			WHERE database_name = ?
			  AND schema_name = ?
			  AND view_name = ?
		`, table.Catalog, table.Schema, table.Name).Scan(
			&info.ColumnCount,
			&info.Comment,
			&info.SQL,
		); err != nil {
			return model.TableEditorInfo{}, fmt.Errorf("read view metadata: %w", err)
		}
	default:
		return model.TableEditorInfo{}, fmt.Errorf("read table properties: %w", err)
	}
	info.IndexCount = indexCount

	info.Keys, err = s.tableKeysLocked(ctx, table)
	if err != nil {
		return model.TableEditorInfo{}, err
	}
	info.KeyType, info.KeyColumns = rowKeyFromKeys(info.Keys, columns)
	info.Relations, err = s.foreignKeyRelationsLocked(ctx, table)
	if err != nil {
		return model.TableEditorInfo{}, err
	}
	return info, nil
}

func (s *Service) tableKeysLocked(
	ctx context.Context,
	table model.TableRef,
) ([]model.TableKey, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT
			k.constraint_name,
			k.constraint_type,
			u.column_name
		FROM duckdb_constraints() k,
		LATERAL unnest(k.constraint_column_names)
			WITH ORDINALITY AS u(column_name, ordinal)
		WHERE k.database_name = ?
		  AND k.schema_name = ?
		  AND k.table_name = ?
		  AND k.constraint_type IN ('PRIMARY KEY', 'UNIQUE')
		ORDER BY k.constraint_index, u.ordinal
	`, table.Catalog, table.Schema, table.Name)
	if err != nil {
		return nil, fmt.Errorf("read table keys: %w", err)
	}
	defer func() { _ = rows.Close() }()

	keys := make([]model.TableKey, 0)
	keyIndexes := make(map[string]int)
	for rows.Next() {
		var keyName, keyType string
		var column string
		if err := rows.Scan(&keyName, &keyType, &column); err != nil {
			return nil, fmt.Errorf("scan table key: %w", err)
		}
		index, exists := keyIndexes[keyName]
		if !exists {
			index = len(keys)
			keyIndexes[keyName] = index
			keys = append(keys, model.TableKey{
				Name:    keyName,
				Type:    keyType,
				Columns: []string{},
			})
		}
		keys[index].Columns = append(keys[index].Columns, column)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate table keys: %w", err)
	}
	return keys, nil
}

func rowKeyFromKeys(
	keys []model.TableKey,
	columns []model.ColumnRef,
) (string, []string) {
	columnMetadata := make(map[string]model.ColumnRef, len(columns))
	for _, column := range columns {
		columnMetadata[column.Name] = column
	}
	for _, key := range keys {
		if key.Type == "PRIMARY KEY" && keyColumnsExist(key.Columns, columnMetadata) {
			return key.Type, append([]string(nil), key.Columns...)
		}
	}
	for _, key := range keys {
		if key.Type != "UNIQUE" || !keyColumnsExist(key.Columns, columnMetadata) {
			continue
		}
		nullable := false
		for _, column := range key.Columns {
			if columnMetadata[column].Nullable {
				nullable = true
				break
			}
		}
		if !nullable {
			return key.Type, append([]string(nil), key.Columns...)
		}
	}
	return "", []string{}
}

func keyColumnsExist(
	columns []string,
	metadata map[string]model.ColumnRef,
) bool {
	for _, column := range columns {
		if _, ok := metadata[column]; !ok {
			return false
		}
	}
	return true
}

func (s *Service) foreignKeyRelationsLocked(
	ctx context.Context,
	table model.TableRef,
) ([]model.TableRelation, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT
			tc.table_catalog,
			tc.table_schema,
			tc.table_name,
			tc.constraint_name,
			kcu.column_name,
			COALESCE(sc.is_nullable, 'NO'),
			rkcu.table_catalog,
			rkcu.table_schema,
			rkcu.table_name,
			rkcu.column_name
		FROM information_schema.table_constraints tc
		JOIN information_schema.key_column_usage kcu
			ON kcu.constraint_catalog = tc.constraint_catalog
			AND kcu.constraint_schema = tc.constraint_schema
			AND kcu.constraint_name = tc.constraint_name
		LEFT JOIN information_schema.columns sc
			ON sc.table_catalog = tc.table_catalog
			AND sc.table_schema = tc.table_schema
			AND sc.table_name = tc.table_name
			AND sc.column_name = kcu.column_name
		JOIN information_schema.referential_constraints rc
			ON rc.constraint_catalog = tc.constraint_catalog
			AND rc.constraint_schema = tc.constraint_schema
			AND rc.constraint_name = tc.constraint_name
		JOIN information_schema.key_column_usage rkcu
			ON rkcu.constraint_catalog = rc.unique_constraint_catalog
			AND rkcu.constraint_schema = rc.unique_constraint_schema
			AND rkcu.constraint_name = rc.unique_constraint_name
			AND rkcu.ordinal_position = kcu.position_in_unique_constraint
		WHERE tc.constraint_type = 'FOREIGN KEY'
		  AND (
			(tc.table_catalog = ? AND tc.table_schema = ? AND tc.table_name = ?)
			OR
			(rkcu.table_catalog = ? AND rkcu.table_schema = ? AND rkcu.table_name = ?)
		  )
		ORDER BY tc.table_catalog, tc.table_schema, tc.table_name, tc.constraint_name, kcu.ordinal_position
	`,
		table.Catalog,
		table.Schema,
		table.Name,
		table.Catalog,
		table.Schema,
		table.Name,
	)
	if err != nil {
		return nil, fmt.Errorf("list table relations: %w", err)
	}
	defer func() { _ = rows.Close() }()

	relations := make([]model.TableRelation, 0)
	relationIndexes := make(map[string]int)
	relationOptional := make(map[string]bool)
	for rows.Next() {
		var (
			source       model.TableRef
			target       model.TableRef
			constraint   string
			sourceColumn string
			sourceNull   string
			targetColumn string
		)
		if err := rows.Scan(
			&source.Catalog,
			&source.Schema,
			&source.Name,
			&constraint,
			&sourceColumn,
			&sourceNull,
			&target.Catalog,
			&target.Schema,
			&target.Name,
			&targetColumn,
		); err != nil {
			return nil, fmt.Errorf("scan table relation: %w", err)
		}
		key := source.Catalog + "\x00" + source.Schema + "\x00" + source.Name + "\x00" + constraint
		index, ok := relationIndexes[key]
		if !ok {
			direction := "outgoing"
			if !sameTable(source, table) {
				direction = "incoming"
			}
			index = len(relations)
			relationIndexes[key] = index
			relations = append(relations, model.TableRelation{
				Name:          constraint,
				Direction:     direction,
				Source:        source,
				SourceColumns: []string{},
				Target:        target,
				TargetColumns: []string{},
			})
		}
		relations[index].SourceColumns = append(relations[index].SourceColumns, sourceColumn)
		relations[index].TargetColumns = append(relations[index].TargetColumns, targetColumn)
		if strings.EqualFold(strings.TrimSpace(sourceNull), "YES") {
			relationOptional[key] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate table relations: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close table relation rows: %w", err)
	}

	keyCache := make(map[string][]model.TableKey)
	for index := range relations {
		relation := &relations[index]
		relation.Label = relationLabelFromColumns(relation.SourceColumns)

		sourceKey := relation.Source.Catalog + "\x00" +
			relation.Source.Schema + "\x00" + relation.Source.Name
		keys, cached := keyCache[sourceKey]
		if !cached {
			var keyErr error
			keys, keyErr = s.tableKeysLocked(ctx, relation.Source)
			if keyErr != nil {
				return nil, fmt.Errorf(
					"read foreign key source keys for %s: %w",
					relation.Source.Name,
					keyErr,
				)
			}
			keyCache[sourceKey] = keys
		}

		relationKey := relation.Source.Catalog + "\x00" +
			relation.Source.Schema + "\x00" + relation.Source.Name + "\x00" +
			relation.Name
		relation.Cardinality = foreignKeyCardinality(
			relationColumnsMatchKey(relation.SourceColumns, keys),
			relationOptional[relationKey],
		)
	}
	return relations, nil
}

func (s *Service) tableColumnsLocked(
	ctx context.Context,
	table model.TableRef,
) (string, []model.ColumnRef, error) {
	var tableType string
	err := s.db.QueryRowContext(ctx, `
		SELECT table_type
		FROM information_schema.tables
		WHERE table_catalog = ?
		  AND table_schema = ?
		  AND table_name = ?
	`, table.Catalog, table.Schema, table.Name).Scan(&tableType)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, fmt.Errorf(
			"table %q.%q.%q does not exist",
			table.Catalog,
			table.Schema,
			table.Name,
		)
	}
	if err != nil {
		return "", nil, fmt.Errorf("read table metadata: %w", err)
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT
			column_name,
			COALESCE(data_type, ''),
			COALESCE(is_nullable = 'YES', false),
			COALESCE(column_default, '')
		FROM information_schema.columns
		WHERE table_catalog = ?
		  AND table_schema = ?
		  AND table_name = ?
		ORDER BY ordinal_position
	`, table.Catalog, table.Schema, table.Name)
	if err != nil {
		return "", nil, fmt.Errorf("list table columns: %w", err)
	}
	defer func() { _ = rows.Close() }()

	columns := make([]model.ColumnRef, 0)
	for rows.Next() {
		var column model.ColumnRef
		if err := rows.Scan(
			&column.Name,
			&column.Type,
			&column.Nullable,
			&column.DefaultValue,
		); err != nil {
			return "", nil, fmt.Errorf("scan table column: %w", err)
		}
		columns = append(columns, column)
	}
	if err := rows.Err(); err != nil {
		return "", nil, fmt.Errorf("iterate table columns: %w", err)
	}
	if len(columns) == 0 {
		return "", nil, fmt.Errorf("table %q has no columns", table.Name)
	}
	return tableType, columns, nil
}

func buildTableWriteStatement(
	request model.TableWriteRequest,
	columns []model.ColumnRef,
) (string, []any, error) {
	columnSet := make(map[string]model.ColumnRef, len(columns))
	for _, column := range columns {
		columnSet[column.Name] = column
	}
	qualifiedTable := qualifiedTableName(request.Table)

	switch request.Operation {
	case model.TableWriteInsert:
		if len(request.Values) == 0 {
			return "INSERT INTO " + qualifiedTable + " DEFAULT VALUES", nil, nil
		}
		names := make([]string, 0, len(request.Values))
		placeholders := make([]string, 0, len(request.Values))
		args := make([]any, 0, len(request.Values))
		seen := make(map[string]struct{}, len(request.Values))
		for _, value := range request.Values {
			if _, ok := columnSet[value.Column]; !ok {
				return "", nil, fmt.Errorf("column %q does not belong to table %q", value.Column, request.Table.Name)
			}
			if _, duplicate := seen[value.Column]; duplicate {
				return "", nil, fmt.Errorf("column %q is specified more than once", value.Column)
			}
			seen[value.Column] = struct{}{}
			names = append(names, quoteIdentifier(value.Column))
			placeholders = append(placeholders, "?")
			if value.Null {
				args = append(args, nil)
			} else {
				args = append(args, value.Value)
			}
		}
		return fmt.Sprintf(
			"INSERT INTO %s (%s) VALUES (%s)",
			qualifiedTable,
			strings.Join(names, ", "),
			strings.Join(placeholders, ", "),
		), args, nil
	case model.TableWriteUpdate:
		if len(request.Values) == 0 {
			return "", nil, errors.New("update requires at least one value")
		}
		if len(request.Filters) == 0 {
			return "", nil, errors.New("update requires at least one filter")
		}
		assignments := make([]string, 0, len(request.Values))
		args := make([]any, 0, len(request.Values)+len(request.Filters))
		seen := make(map[string]struct{}, len(request.Values))
		for _, value := range request.Values {
			if _, ok := columnSet[value.Column]; !ok {
				return "", nil, fmt.Errorf("column %q does not belong to table %q", value.Column, request.Table.Name)
			}
			if _, duplicate := seen[value.Column]; duplicate {
				return "", nil, fmt.Errorf("column %q is specified more than once", value.Column)
			}
			seen[value.Column] = struct{}{}
			assignments = append(assignments, quoteIdentifier(value.Column)+" = ?")
			if value.Null {
				args = append(args, nil)
			} else {
				args = append(args, value.Value)
			}
		}
		conditions := make([]string, 0, len(request.Filters))
		for _, filter := range request.Filters {
			if _, ok := columnSet[filter.Column]; !ok {
				return "", nil, fmt.Errorf("filter column %q does not belong to table %q", filter.Column, request.Table.Name)
			}
			operator, ok := tableFilterOperators[strings.ToLower(strings.TrimSpace(filter.Operator))]
			if !ok {
				return "", nil, fmt.Errorf("unsupported filter operator %q", filter.Operator)
			}
			condition := quoteIdentifier(filter.Column) + " " + operator
			if operator != "IS NULL" && operator != "IS NOT NULL" {
				condition += " ?"
				args = append(args, filter.Value)
			}
			conditions = append(conditions, condition)
		}
		return fmt.Sprintf(
			"UPDATE %s SET %s WHERE %s",
			qualifiedTable,
			strings.Join(assignments, ", "),
			strings.Join(conditions, " AND "),
		), args, nil
	default:
		return "", nil, fmt.Errorf("unsupported table write operation %q", request.Operation)
	}
}

var tableFilterOperators = map[string]string{
	"eq":          "=",
	"ne":          "<>",
	"lt":          "<",
	"lte":         "<=",
	"gt":          ">",
	"gte":         ">=",
	"like":        "LIKE",
	"ilike":       "ILIKE",
	"is_null":     "IS NULL",
	"is_not_null": "IS NOT NULL",
}

func qualifiedTableName(table model.TableRef) string {
	return strings.Join([]string{
		quoteIdentifier(table.Catalog),
		quoteIdentifier(table.Schema),
		quoteIdentifier(table.Name),
	}, ".")
}
