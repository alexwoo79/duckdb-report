package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	duckdb "github.com/duckdb/duckdb-go/v2"
)

type snapshotForeignKey struct {
	Columns           []string
	ReferencedColumns []string
}

type snapshotTable struct {
	Schema        string
	Name          string
	Columns       []string
	AllColumns    []string
	RowIDShadowed bool
	SelfFKs       []snapshotForeignKey
	DependsOn     []string
}

func (s *Service) copyDatabaseLocked(
	ctx context.Context,
	database snapshotDatabaseFile,
	destination string,
) (returnErr error) {
	if _, err := os.Stat(destination); err == nil {
		return fmt.Errorf("snapshot destination already exists: %s", destination)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect snapshot destination: %w", err)
	}
	if err := s.clearSnapshotAliasLocked(ctx); err != nil {
		return err
	}
	attach := fmt.Sprintf(
		"ATTACH %s AS %s (STORAGE_VERSION 'v1.0.0')",
		quoteLiteral(destination),
		quoteIdentifier(snapshotDatabaseAlias),
	)
	if _, err := s.db.ExecContext(ctx, attach); err != nil {
		if removeErr := removeSnapshotFiles(destination); removeErr != nil {
			return fmt.Errorf("attach report snapshot: %w", errors.Join(err, removeErr))
		}
		return fmt.Errorf("attach report snapshot: %w", err)
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(
			context.WithoutCancel(ctx),
			snapshotCleanupTimeout,
		)
		defer cancel()
		if _, err := s.db.ExecContext(
			cleanupCtx,
			"DETACH "+quoteIdentifier(snapshotDatabaseAlias),
		); err != nil {
			returnErr = errors.Join(
				returnErr,
				fmt.Errorf("detach report snapshot: %w", err),
			)
		}
		if returnErr != nil {
			if removeErr := removeSnapshotFiles(destination); removeErr != nil {
				returnErr = errors.Join(returnErr, removeErr)
			}
		}
	}()

	if database.Type == "" || strings.EqualFold(database.Type, "duckdb") {
		hasSelfReference, err := s.snapshotHasSelfReferencingForeignKeysLocked(
			ctx,
			database.Name,
		)
		if err != nil {
			return fmt.Errorf("inspect snapshot foreign keys: %w", err)
		}
		if hasSelfReference {
			if err := s.copyDatabaseWithSelfReferencingForeignKeysLocked(
				ctx,
				database.Name,
			); err != nil {
				return fmt.Errorf("copy snapshot data: %w", err)
			}
			return nil
		}
	}

	query := fmt.Sprintf(
		"COPY FROM DATABASE %s TO %s",
		quoteIdentifier(database.Name),
		quoteIdentifier(snapshotDatabaseAlias),
	)
	if _, err := s.db.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("copy snapshot database: %w", err)
	}
	return nil
}

func (s *Service) snapshotHasSelfReferencingForeignKeysLocked(
	ctx context.Context,
	databaseName string,
) (bool, error) {
	var exists bool
	if err := s.db.QueryRowContext(ctx, `
		SELECT count(*) > 0
		FROM duckdb_constraints()
		WHERE database_name = ?
		  AND constraint_type = 'FOREIGN KEY'
		  AND referenced_table = table_name
	`, databaseName).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

func (s *Service) copyDatabaseWithSelfReferencingForeignKeysLocked(
	ctx context.Context,
	sourceDatabase string,
) (returnErr error) {
	query := fmt.Sprintf(
		"COPY FROM DATABASE %s TO %s (SCHEMA)",
		quoteIdentifier(sourceDatabase),
		quoteIdentifier(snapshotDatabaseAlias),
	)
	if _, err := s.db.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("copy snapshot schema: %w", err)
	}

	tables, err := s.snapshotTablesLocked(ctx, sourceDatabase)
	if err != nil {
		return err
	}
	ordered, err := orderSnapshotTables(tables)
	if err != nil {
		return err
	}

	tempTables := make([]string, 0)
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(
			context.WithoutCancel(ctx),
			snapshotCleanupTimeout,
		)
		defer cancel()
		for _, name := range tempTables {
			if _, err := s.db.ExecContext(
				cleanupCtx,
				"DROP TABLE IF EXISTS temp.main."+quoteIdentifier(name),
			); err != nil {
				returnErr = errors.Join(
					returnErr,
					fmt.Errorf(
						"drop snapshot staging table %q: %w",
						name,
						err,
					),
				)
			}
		}
	}()

	for index := range ordered {
		if err := ctx.Err(); err != nil {
			return err
		}
		table := ordered[index]
		if len(table.SelfFKs) == 0 {
			if err := s.copySnapshotTableRowsLocked(
				ctx,
				sourceDatabase,
				table,
			); err != nil {
				return fmt.Errorf(
					"copy snapshot table %q.%q: %w",
					table.Schema,
					table.Name,
					err,
				)
			}
			continue
		}
		if err := s.copySnapshotSelfReferencingTableLocked(
			ctx,
			sourceDatabase,
			table,
			index,
			&tempTables,
		); err != nil {
			return fmt.Errorf(
				"copy snapshot self-referencing table %q.%q: %w",
				table.Schema,
				table.Name,
				err,
			)
		}
	}

	if err := s.restoreSnapshotSequencesLocked(ctx, sourceDatabase); err != nil {
		return err
	}
	return nil
}

func (s *Service) snapshotTablesLocked(
	ctx context.Context,
	sourceDatabase string,
) ([]snapshotTable, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT schema_name, table_name
		FROM duckdb_tables()
		WHERE database_name = ?
		  AND NOT internal
		  AND NOT temporary
		ORDER BY schema_name, table_name
	`, sourceDatabase)
	if err != nil {
		return nil, fmt.Errorf("list snapshot tables: %w", err)
	}
	tables := make([]snapshotTable, 0)
	index := make(map[string]int)
	for rows.Next() {
		var table snapshotTable
		if err := rows.Scan(&table.Schema, &table.Name); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan snapshot table: %w", err)
		}
		index[snapshotTableKey(table.Schema, table.Name)] = len(tables)
		tables = append(tables, table)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("iterate snapshot tables: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close snapshot table list: %w", err)
	}

	columnRows, err := s.db.QueryContext(ctx, `
		SELECT table_schema, table_name, column_name, is_generated
		FROM information_schema.columns
		WHERE table_catalog = ?
		ORDER BY table_schema, table_name, ordinal_position
	`, sourceDatabase)
	if err != nil {
		return nil, fmt.Errorf("list snapshot table columns: %w", err)
	}
	for columnRows.Next() {
		var (
			schemaName  string
			tableName   string
			columnName  string
			isGenerated sql.NullString
		)
		if err := columnRows.Scan(
			&schemaName,
			&tableName,
			&columnName,
			&isGenerated,
		); err != nil {
			_ = columnRows.Close()
			return nil, fmt.Errorf("scan snapshot table column: %w", err)
		}
		tableIndex, exists := index[snapshotTableKey(schemaName, tableName)]
		if !exists {
			continue
		}
		table := &tables[tableIndex]
		table.AllColumns = append(table.AllColumns, columnName)
		if strings.EqualFold(columnName, "rowid") {
			table.RowIDShadowed = true
		}
		if snapshotColumnIsGenerated(isGenerated) {
			continue
		}
		table.Columns = append(table.Columns, columnName)
	}
	if err := columnRows.Err(); err != nil {
		_ = columnRows.Close()
		return nil, fmt.Errorf("iterate snapshot table columns: %w", err)
	}
	if err := columnRows.Close(); err != nil {
		return nil, fmt.Errorf("close snapshot column list: %w", err)
	}

	constraintRows, err := s.db.QueryContext(ctx, `
		SELECT
			schema_name,
			table_name,
			constraint_column_names,
			referenced_table,
			referenced_column_names
		FROM duckdb_constraints()
		WHERE database_name = ?
		  AND constraint_type = 'FOREIGN KEY'
		ORDER BY schema_name, table_name, constraint_index
	`, sourceDatabase)
	if err != nil {
		return nil, fmt.Errorf("list snapshot foreign keys: %w", err)
	}
	for constraintRows.Next() {
		var (
			schemaName        string
			tableName         string
			columns           duckdb.Composite[[]string]
			referencedTable   sql.NullString
			referencedColumns duckdb.Composite[[]string]
		)
		if err := constraintRows.Scan(
			&schemaName,
			&tableName,
			&columns,
			&referencedTable,
			&referencedColumns,
		); err != nil {
			_ = constraintRows.Close()
			return nil, fmt.Errorf("scan snapshot foreign key: %w", err)
		}
		tableIndex, exists := index[snapshotTableKey(schemaName, tableName)]
		if !exists || !referencedTable.Valid || referencedTable.String == "" {
			continue
		}
		foreignKey := snapshotForeignKey{
			Columns:           columns.Get(),
			ReferencedColumns: referencedColumns.Get(),
		}
		if len(foreignKey.Columns) != len(foreignKey.ReferencedColumns) {
			_ = constraintRows.Close()
			return nil, fmt.Errorf(
				"snapshot foreign key on %q.%q has mismatched column counts",
				schemaName,
				tableName,
			)
		}
		if len(foreignKey.Columns) == 0 {
			continue
		}
		table := &tables[tableIndex]
		if strings.EqualFold(referencedTable.String, tableName) {
			table.SelfFKs = append(table.SelfFKs, foreignKey)
			continue
		}
		dependencyKey := snapshotTableKey(schemaName, referencedTable.String)
		if _, exists := index[dependencyKey]; !exists {
			_ = constraintRows.Close()
			return nil, fmt.Errorf(
				"snapshot foreign key on %q.%q references unknown table %q",
				schemaName,
				tableName,
				referencedTable.String,
			)
		}
		table.DependsOn = append(table.DependsOn, dependencyKey)
	}
	if err := constraintRows.Err(); err != nil {
		_ = constraintRows.Close()
		return nil, fmt.Errorf("iterate snapshot foreign keys: %w", err)
	}
	if err := constraintRows.Close(); err != nil {
		return nil, fmt.Errorf("close snapshot foreign key list: %w", err)
	}
	return tables, nil
}

func snapshotColumnIsGenerated(value sql.NullString) bool {
	if !value.Valid {
		return false
	}
	switch strings.ToUpper(strings.TrimSpace(value.String)) {
	case "ALWAYS", "YES", "TRUE":
		return true
	default:
		return false
	}
}

func orderSnapshotTables(tables []snapshotTable) ([]snapshotTable, error) {
	index := make(map[string]int, len(tables))
	for tableIndex, table := range tables {
		index[snapshotTableKey(table.Schema, table.Name)] = tableIndex
	}
	indegree := make([]int, len(tables))
	dependents := make([][]int, len(tables))
	for tableIndex, table := range tables {
		seen := make(map[int]struct{}, len(table.DependsOn))
		for _, dependency := range table.DependsOn {
			dependencyIndex, exists := index[dependency]
			if !exists {
				return nil, fmt.Errorf(
					"snapshot table %q.%q depends on unknown table %q",
					table.Schema,
					table.Name,
					dependency,
				)
			}
			if _, duplicate := seen[dependencyIndex]; duplicate {
				continue
			}
			seen[dependencyIndex] = struct{}{}
			dependents[dependencyIndex] = append(
				dependents[dependencyIndex],
				tableIndex,
			)
			indegree[tableIndex]++
		}
	}

	ready := make([]int, 0, len(tables))
	for tableIndex, degree := range indegree {
		if degree == 0 {
			ready = append(ready, tableIndex)
		}
	}
	ordered := make([]snapshotTable, 0, len(tables))
	for len(ready) > 0 {
		sort.Ints(ready)
		tableIndex := ready[0]
		ready = ready[1:]
		ordered = append(ordered, tables[tableIndex])
		for _, dependent := range dependents[tableIndex] {
			indegree[dependent]--
			if indegree[dependent] == 0 {
				ready = append(ready, dependent)
			}
		}
	}
	if len(ordered) != len(tables) {
		return nil, errors.New("snapshot tables contain a foreign key cycle")
	}
	return ordered, nil
}

func (s *Service) copySnapshotTableRowsLocked(
	ctx context.Context,
	sourceDatabase string,
	table snapshotTable,
) error {
	if len(table.Columns) == 0 {
		return errors.New("table has no insertable columns")
	}
	query := fmt.Sprintf(
		"INSERT INTO %s (%s) SELECT %s FROM %s s",
		qualifiedSnapshotTable(snapshotDatabaseAlias, table.Schema, table.Name),
		quotedSnapshotColumns(table.Columns, ""),
		quotedSnapshotColumns(table.Columns, "s"),
		qualifiedSnapshotTable(sourceDatabase, table.Schema, table.Name),
	)
	if _, err := s.db.ExecContext(ctx, query); err != nil {
		return err
	}
	return nil
}

func (s *Service) copySnapshotSelfReferencingTableLocked(
	ctx context.Context,
	sourceDatabase string,
	table snapshotTable,
	tableIndex int,
	tempTables *[]string,
) error {
	if len(table.Columns) == 0 {
		return errors.New("table has no insertable columns")
	}

	prefix := fmt.Sprintf(
		"__duckdb_report_snapshot_%d_%d_",
		time.Now().UnixNano(),
		tableIndex,
	)
	rowSource := qualifiedSnapshotTable(
		sourceDatabase,
		table.Schema,
		table.Name,
	)
	rowIDExpr := "rowid"
	if table.RowIDShadowed {
		ridAlias := "__duckdb_report_rid"
		for suffix := 0; snapshotHasColumn(table.AllColumns, ridAlias); suffix++ {
			ridAlias = fmt.Sprintf("__duckdb_report_rid_%d", suffix+1)
		}
		stagingTable := prefix + "rows"
		*tempTables = append(*tempTables, stagingTable)
		createStaging := fmt.Sprintf(
			"CREATE TEMP TABLE %s AS SELECT ROW_NUMBER() OVER () AS %s, s.* FROM %s s",
			qualifiedSnapshotTempTable(stagingTable),
			quoteIdentifier(ridAlias),
			qualifiedSnapshotTable(sourceDatabase, table.Schema, table.Name),
		)
		if _, err := s.db.ExecContext(ctx, createStaging); err != nil {
			return fmt.Errorf("stage snapshot table rows: %w", err)
		}
		rowSource = qualifiedSnapshotTempTable(stagingTable)
		rowIDExpr = quoteIdentifier(ridAlias)
	}

	depthTable := prefix + "depth"
	*tempTables = append(*tempTables, depthTable)
	depthQuery := buildSnapshotDepthQuery(
		rowSource,
		rowIDExpr,
		table.SelfFKs,
		qualifiedSnapshotTempTable(depthTable),
	)
	if _, err := s.db.ExecContext(ctx, depthQuery); err != nil {
		return fmt.Errorf("compute snapshot row depth: %w", err)
	}

	var (
		rowCount int64
		maxDepth int64
	)
	if err := s.db.QueryRowContext(
		ctx,
		"SELECT COUNT(*), COALESCE(MAX(\"__snapshot_depth\"), 0::BIGINT) FROM "+
			qualifiedSnapshotTempTable(depthTable),
	).Scan(&rowCount, &maxDepth); err != nil {
		return fmt.Errorf("inspect snapshot row depth: %w", err)
	}
	if rowCount == 0 {
		return nil
	}

	insertQuery := fmt.Sprintf(
		"INSERT INTO %s (%s) SELECT %s FROM %s s JOIN %s d ON d.\"__snapshot_rid\" = s.%s WHERE d.\"__snapshot_depth\" = ?",
		qualifiedSnapshotTable(snapshotDatabaseAlias, table.Schema, table.Name),
		quotedSnapshotColumns(table.Columns, ""),
		quotedSnapshotColumns(table.Columns, "s"),
		rowSource,
		qualifiedSnapshotTempTable(depthTable),
		rowIDExpr,
	)
	for depth := int64(0); depth <= maxDepth; depth++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, insertQuery, depth); err != nil {
			return fmt.Errorf("copy snapshot rows at depth %d: %w", depth, err)
		}
	}
	return nil
}

func buildSnapshotDepthQuery(
	rowSource string,
	rowIDExpr string,
	selfFKs []snapshotForeignKey,
	depthTable string,
) string {
	ctes := make([]string, 0, len(selfFKs))
	joins := make([]string, 0, len(selfFKs))
	depthExpressions := make([]string, 0, len(selfFKs))
	for index, foreignKey := range selfFKs {
		cteName := fmt.Sprintf("fk_%d", index)
		baseKeys := make([]string, len(foreignKey.ReferencedColumns))
		childKeys := make([]string, len(foreignKey.ReferencedColumns))
		joinConditions := make([]string, len(foreignKey.ReferencedColumns))
		for keyIndex, column := range foreignKey.ReferencedColumns {
			keyAlias := fmt.Sprintf("__snapshot_key_%d", keyIndex)
			baseKeys[keyIndex] = quoteIdentifier(column) +
				" AS " + quoteIdentifier(keyAlias)
			childKeys[keyIndex] = "child." + quoteIdentifier(column) +
				" AS " + quoteIdentifier(keyAlias)
			joinConditions[keyIndex] = "child." +
				quoteIdentifier(foreignKey.Columns[keyIndex]) +
				" = parent." + quoteIdentifier(keyAlias)
		}
		nullConditions := make([]string, len(foreignKey.Columns))
		notNullConditions := make([]string, len(foreignKey.Columns))
		for columnIndex, column := range foreignKey.Columns {
			quotedColumn := quoteIdentifier(column)
			nullConditions[columnIndex] = quotedColumn + " IS NULL"
			notNullConditions[columnIndex] = "child." + quotedColumn + " IS NOT NULL"
		}
		ctes = append(ctes, fmt.Sprintf(`%s AS (
			SELECT %s AS "__snapshot_rid", %s, 0::BIGINT AS "__snapshot_depth"
			FROM %s
			WHERE %s
			UNION ALL
			SELECT child.%s AS "__snapshot_rid", %s, parent."__snapshot_depth" + 1::BIGINT AS "__snapshot_depth"
			FROM %s child
			JOIN %s parent ON %s
			WHERE %s
		)`,
			cteName,
			rowIDExpr,
			strings.Join(baseKeys, ", "),
			rowSource,
			strings.Join(nullConditions, " OR "),
			rowIDExpr,
			strings.Join(childKeys, ", "),
			rowSource,
			cteName,
			strings.Join(joinConditions, " AND "),
			strings.Join(notNullConditions, " AND "),
		))
		joins = append(joins, fmt.Sprintf(
			"LEFT JOIN %s ON %s.\"__snapshot_rid\" = s.%s",
			cteName,
			cteName,
			rowIDExpr,
		))
		depthExpressions = append(depthExpressions, fmt.Sprintf(
			"COALESCE(%s.\"__snapshot_depth\", 0::BIGINT)",
			cteName,
		))
	}

	depthExpression := "0::BIGINT"
	if len(depthExpressions) == 1 {
		depthExpression = depthExpressions[0]
	} else if len(depthExpressions) > 1 {
		depthExpression = "GREATEST(" +
			strings.Join(depthExpressions, ", ") + ")"
	}

	return fmt.Sprintf(`CREATE TEMP TABLE %s AS
		WITH RECURSIVE
		%s
		SELECT s.%s AS "__snapshot_rid", %s AS "__snapshot_depth"
		FROM %s s
		%s`,
		depthTable,
		strings.Join(ctes, ",\n\t\t"),
		rowIDExpr,
		depthExpression,
		rowSource,
		strings.Join(joins, "\n\t\t"),
	)
}

func (s *Service) restoreSnapshotSequencesLocked(
	ctx context.Context,
	sourceDatabase string,
) error {
	rows, err := s.db.QueryContext(ctx, `
		SELECT schema_name, sequence_name, start_value, last_value
		FROM duckdb_sequences()
		WHERE database_name = ?
		ORDER BY schema_name, sequence_name
	`, sourceDatabase)
	if err != nil {
		return fmt.Errorf("list snapshot sequences: %w", err)
	}
	type snapshotSequence struct {
		schema string
		name   string
		start  int64
		last   sql.NullInt64
	}
	sequences := make([]snapshotSequence, 0)
	for rows.Next() {
		var sequence snapshotSequence
		if err := rows.Scan(
			&sequence.schema,
			&sequence.name,
			&sequence.start,
			&sequence.last,
		); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan snapshot sequence: %w", err)
		}
		sequences = append(sequences, sequence)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("iterate snapshot sequences: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close snapshot sequence list: %w", err)
	}

	for _, sequence := range sequences {
		if err := ctx.Err(); err != nil {
			return err
		}
		value := sequence.start
		isCalled := false
		if sequence.last.Valid {
			value = sequence.last.Int64
			isCalled = true
		}
		qualifiedName := quoteIdentifier(snapshotDatabaseAlias) + "." +
			quoteIdentifier(sequence.schema) + "." +
			quoteIdentifier(sequence.name)
		var applied int64
		if err := s.db.QueryRowContext(
			ctx,
			fmt.Sprintf("SELECT setval(%s, ?, ?)", quoteLiteral(qualifiedName)),
			value,
			isCalled,
		).Scan(&applied); err != nil {
			return fmt.Errorf(
				"restore snapshot sequence %q.%q: %w",
				sequence.schema,
				sequence.name,
				err,
			)
		}
	}
	return nil
}

func snapshotTableKey(schema string, table string) string {
	return schema + "\x00" + table
}

func snapshotHasColumn(columns []string, name string) bool {
	for _, column := range columns {
		if strings.EqualFold(column, name) {
			return true
		}
	}
	return false
}

func qualifiedSnapshotTable(database string, schema string, table string) string {
	return quoteIdentifier(database) + "." +
		quoteIdentifier(schema) + "." +
		quoteIdentifier(table)
}

func qualifiedSnapshotTempTable(table string) string {
	return "temp.main." + quoteIdentifier(table)
}

func quotedSnapshotColumns(columns []string, qualifier string) string {
	quoted := make([]string, len(columns))
	for index, column := range columns {
		if qualifier == "" {
			quoted[index] = quoteIdentifier(column)
		} else {
			quoted[index] = qualifier + "." + quoteIdentifier(column)
		}
	}
	return strings.Join(quoted, ", ")
}
