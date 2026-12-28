package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

// MaterializedQueryResult describes a bounded DuckDB table containing the
// ordered output of a shared query.
type MaterializedQueryResult struct {
	Columns   []model.ShareColumn
	RowCount  int64
	Truncated bool
	ElapsedMS int64
}

// MaterializeReadOnlyQueryWithAttachments executes a named-parameter query
// against an isolated snapshot and writes at most limit rows to a new DuckDB
// result file. The original query is evaluated once; later filtering operates
// on the materialized output rather than changing the saved query.
func MaterializeReadOnlyQueryWithAttachments(
	ctx context.Context,
	sourcePath string,
	destinationPath string,
	query string,
	limit int,
	params map[string]any,
	attachments []ReadOnlyAttachment,
) (result MaterializedQueryResult, err error) {
	if strings.TrimSpace(query) == "" {
		return MaterializedQueryResult{}, errors.New("sql is empty")
	}
	if limit <= 0 {
		limit = 500
	}
	if _, statErr := os.Stat(destinationPath); statErr == nil {
		return MaterializedQueryResult{}, errors.New("query result file already exists")
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return MaterializedQueryResult{}, fmt.Errorf("check query result file: %w", statErr)
	}

	db, err := sql.Open("duckdb", readOnlyDSNPath(sourcePath))
	if err != nil {
		return MaterializedQueryResult{}, fmt.Errorf("open snapshot: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	cleanup := true
	defer func() {
		closeErr := db.Close()
		if err == nil && closeErr != nil {
			err = fmt.Errorf("close materialized query: %w", closeErr)
		}
		if cleanup || err != nil {
			_ = os.Remove(destinationPath)
			_ = os.Remove(destinationPath + ".wal")
		}
	}()

	started := time.Now()
	if err := db.PingContext(ctx); err != nil {
		return MaterializedQueryResult{}, fmt.Errorf("connect snapshot: %w", err)
	}
	if err := attachReadOnlySnapshots(ctx, db, attachments); err != nil {
		return MaterializedQueryResult{}, err
	}
	attachResult := fmt.Sprintf(
		"ATTACH %s AS __share_result (READ_WRITE)",
		quoteLiteral(destinationPath),
	)
	if _, err := db.ExecContext(ctx, attachResult); err != nil {
		return MaterializedQueryResult{}, fmt.Errorf("create query result store: %w", err)
	}

	sourceSQL := strings.TrimSpace(query)
	sourceSQL = strings.TrimRight(sourceSQL, ";")
	createSQL := fmt.Sprintf(`
		CREATE TABLE "__share_result"."main"."result" AS
		SELECT
			ROW_NUMBER() OVER () AS "__share_row_order",
			"__share_source".*
		FROM (%s) AS "__share_source"
		LIMIT %d
	`, sourceSQL, limit+1)
	if _, err := db.ExecContext(
		ctx,
		createSQL,
		namedSQLArgs(params)...,
	); err != nil {
		return MaterializedQueryResult{}, fmt.Errorf("materialize query result: %w", err)
	}

	if err := db.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM "__share_result"."main"."result"`,
	).Scan(&result.RowCount); err != nil {
		return MaterializedQueryResult{}, fmt.Errorf("count materialized query: %w", err)
	}
	if result.RowCount > int64(limit) {
		result.Truncated = true
		if _, err := db.ExecContext(
			ctx,
			`DELETE FROM "__share_result"."main"."result"
			 WHERE "__share_row_order" > ?`,
			limit,
		); err != nil {
			return MaterializedQueryResult{}, fmt.Errorf("trim materialized query: %w", err)
		}
		result.RowCount = int64(limit)
	}

	rows, err := db.QueryContext(ctx, `
		SELECT column_name, column_type, CAST("null" AS VARCHAR)
		FROM (
			DESCRIBE SELECT * FROM "__share_result"."main"."result"
		)
	`)
	if err != nil {
		return MaterializedQueryResult{}, fmt.Errorf("describe materialized query: %w", err)
	}
	defer rows.Close()
	result.Columns = make([]model.ShareColumn, 0)
	for rows.Next() {
		var column model.ShareColumn
		var nullable string
		if err := rows.Scan(&column.Name, &column.Type, &nullable); err != nil {
			return MaterializedQueryResult{}, fmt.Errorf("scan materialized query schema: %w", err)
		}
		if column.Name == "__share_row_order" {
			continue
		}
		column.Nullable = strings.EqualFold(nullable, "YES")
		result.Columns = append(result.Columns, column)
	}
	if err := rows.Err(); err != nil {
		return MaterializedQueryResult{}, fmt.Errorf("iterate materialized query schema: %w", err)
	}
	result.ElapsedMS = time.Since(started).Milliseconds()
	cleanup = false
	return result, nil
}
