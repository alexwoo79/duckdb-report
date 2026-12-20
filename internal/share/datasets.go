package share

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

// InspectShareSource returns metadata for the HTML report in runID together
// with the datasets currently available for sharing from a temporary snapshot
// of the active workspace database. It returns an error when the run has no
// HTML report or the snapshot cannot be inspected.
func (m *Manager) InspectShareSource(ctx context.Context, runID string) (model.ShareSourceInfo, error) {
	m.mu.Lock()
	if m.initErr != nil {
		m.mu.Unlock()
		return model.ShareSourceInfo{}, m.initErr
	}
	store := m.store
	m.mu.Unlock()

	runDir, err := store.RunDir(strings.TrimSpace(runID))
	if err != nil {
		return model.ShareSourceInfo{}, err
	}
	reportFile, err := reportFileInRun(runDir)
	if err != nil {
		return model.ShareSourceInfo{}, err
	}
	datasets, dataSnapshotAt, err := m.inspectWorkspaceShareSource(ctx)
	if err != nil {
		return model.ShareSourceInfo{}, err
	}
	return model.ShareSourceInfo{
		RunID:            strings.TrimSpace(runID),
		ReportFile:       reportFile,
		ReportRenderedAt: fileModifiedAt(filepath.Join(runDir, reportFile)),
		DataSnapshotAt:   dataSnapshotAt,
		Datasets:         datasets,
	}, nil
}

// InspectWorkspaceShareSource returns the datasets and snapshot timestamp
// available for sharing from a temporary snapshot of the active workspace
// database.
func (m *Manager) InspectWorkspaceShareSource(ctx context.Context) (model.ShareSourceInfo, error) {
	datasets, dataSnapshotAt, err := m.inspectWorkspaceShareSource(ctx)
	if err != nil {
		return model.ShareSourceInfo{}, err
	}
	return model.ShareSourceInfo{
		DataSnapshotAt: dataSnapshotAt,
		Datasets:       datasets,
	}, nil
}

func (m *Manager) inspectWorkspaceShareSource(ctx context.Context) ([]model.ShareDatasetCandidate, string, error) {
	m.mu.Lock()
	if m.initErr != nil {
		err := m.initErr
		m.mu.Unlock()
		return nil, "", err
	}
	database := m.database
	dataRoot := m.dataRoot
	m.mu.Unlock()
	if database == nil {
		return nil, "", errors.New("DuckDB 服务不可用")
	}
	if err := os.MkdirAll(dataRoot, 0o700); err != nil {
		return nil, "", fmt.Errorf("创建分享数据目录: %w", err)
	}
	suffix, err := newIdentifier("")
	if err != nil {
		return nil, "", err
	}
	snapshot := filepath.Join(dataRoot, "inspect-"+suffix+".duckdb")
	defer os.Remove(snapshot)
	if err := database.Snapshot(ctx, snapshot); err != nil {
		_ = os.Remove(snapshot)
		return nil, "", fmt.Errorf("创建当前工作库快照: %w", err)
	}
	datasets, err := inspectSnapshot(ctx, snapshot)
	if err != nil {
		return nil, "", err
	}
	return datasets, time.Now().UTC().Format(time.RFC3339), nil
}

func reportFileInRun(runDir string) (string, error) {
	matches, err := filepath.Glob(filepath.Join(runDir, "report*.html"))
	if err != nil {
		return "", fmt.Errorf("查找报告 HTML: %w", err)
	}
	if len(matches) == 0 {
		return "", errors.New("该运行记录中没有 HTML 报告，请先渲染 HTML")
	}
	return filepath.Base(matches[0]), nil
}

func fileModifiedAt(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return info.ModTime().UTC().Format(time.RFC3339)
}

func inspectSnapshot(ctx context.Context, path string) ([]model.ShareDatasetCandidate, error) {
	db, err := sql.Open("duckdb", readOnlyDSN(path))
	if err != nil {
		return nil, fmt.Errorf("打开数据快照: %w", err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("连接数据快照: %w", err)
	}
	rows, err := db.QueryContext(ctx, `
		SELECT
			c.table_schema,
			c.table_name,
			t.table_type,
			c.column_name,
			c.data_type,
			c.is_nullable
		FROM information_schema.columns c
		JOIN information_schema.tables t
		  ON t.table_catalog = c.table_catalog
		 AND t.table_schema = c.table_schema
		 AND t.table_name = c.table_name
		WHERE c.table_catalog = current_database()
		  AND c.table_schema NOT IN ('information_schema', 'pg_catalog')
		ORDER BY c.table_schema, c.table_name, c.ordinal_position
	`)
	if err != nil {
		return nil, fmt.Errorf("读取快照数据表: %w", err)
	}
	defer rows.Close()

	result := make([]model.ShareDatasetCandidate, 0)
	index := make(map[string]int)
	for rows.Next() {
		var schemaName, tableName, tableType, columnName, columnType, nullable string
		if err := rows.Scan(
			&schemaName,
			&tableName,
			&tableType,
			&columnName,
			&columnType,
			&nullable,
		); err != nil {
			return nil, fmt.Errorf("读取快照字段: %w", err)
		}
		key := schemaName + "\x00" + tableName
		position, ok := index[key]
		if !ok {
			position = len(result)
			index[key] = position
			result = append(result, model.ShareDatasetCandidate{
				Schema:  schemaName,
				Name:    tableName,
				Type:    tableType,
				Columns: []model.ShareColumn{},
			})
		}
		result[position].Columns = append(result[position].Columns, model.ShareColumn{
			Name:     columnName,
			Type:     columnType,
			Nullable: strings.EqualFold(nullable, "YES"),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历快照数据表: %w", err)
	}
	return result, nil
}

func datasetIdentifier(schemaName, tableName string) string {
	sum := sha256.Sum256([]byte(schemaName + "\x00" + tableName))
	return "ds_" + hex.EncodeToString(sum[:6])
}

func datasetLabel(schemaName, tableName string) string {
	if schemaName == "" || schemaName == "main" {
		return tableName
	}
	return schemaName + "." + tableName
}

func (m *Manager) materializeLocked(
	ctx context.Context,
	shareID string,
	sourcePath string,
	selections []model.ShareDatasetSelection,
) ([]model.ShareDataset, string, error) {
	targetDir := m.shareDataDir(shareID)
	target := shareDatabasePath(targetDir)
	resolved := make([]model.ShareDataset, 0, len(selections))
	if len(selections) == 0 {
		if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, "", fmt.Errorf("移除旧分享数据: %w", err)
		}
		return resolved, "", nil
	}
	if strings.TrimSpace(sourcePath) == "" {
		return nil, "", errors.New("数据快照不可用")
	}
	candidates, err := inspectSnapshot(ctx, sourcePath)
	if err != nil {
		return nil, "", err
	}
	candidateIndex := make(map[string]model.ShareDatasetCandidate, len(candidates))
	for _, candidate := range candidates {
		candidateIndex[candidate.Schema+"\x00"+candidate.Name] = candidate
	}
	seen := make(map[string]struct{}, len(selections))
	for _, selection := range selections {
		key := selection.Schema + "\x00" + selection.Name
		candidate, ok := candidateIndex[key]
		if !ok {
			return nil, "", fmt.Errorf("当前工作库快照中不存在数据表 %s.%s", selection.Schema, selection.Name)
		}
		id := datasetIdentifier(candidate.Schema, candidate.Name)
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		if len(resolved) >= 32 {
			return nil, "", errors.New("单个分享最多包含 32 个数据表")
		}
		resolved = append(resolved, model.ShareDataset{
			ID:      id,
			Label:   datasetLabel(candidate.Schema, candidate.Name),
			Schema:  candidate.Schema,
			Name:    candidate.Name,
			Columns: append([]model.ShareColumn{}, candidate.Columns...),
		})
	}

	if err := os.MkdirAll(targetDir, 0o700); err != nil {
		return nil, "", fmt.Errorf("创建分享数据目录: %w", err)
	}
	suffix, err := newIdentifier("")
	if err != nil {
		return nil, "", err
	}
	temporary := filepath.Join(targetDir, "share-"+suffix+".duckdb")
	defer os.Remove(temporary)

	db, err := sql.Open("duckdb", temporary)
	if err != nil {
		return nil, "", fmt.Errorf("创建分享数据: %w", err)
	}
	attach := fmt.Sprintf(
		"ATTACH %s AS %s (READ_ONLY)",
		quoteLiteral(sourcePath),
		quoteIdentifier("_share_source"),
	)
	if _, err := db.ExecContext(ctx, attach); err != nil {
		db.Close()
		return nil, "", fmt.Errorf("附加报告快照: %w", err)
	}
	for _, dataset := range resolved {
		statement := fmt.Sprintf(
			"CREATE TABLE %s AS SELECT * FROM %s.%s.%s",
			quoteIdentifier(dataset.ID),
			quoteIdentifier("_share_source"),
			quoteIdentifier(dataset.Schema),
			quoteIdentifier(dataset.Name),
		)
		if _, err := db.ExecContext(ctx, statement); err != nil {
			_, _ = db.ExecContext(context.Background(), "DETACH "+quoteIdentifier("_share_source"))
			db.Close()
			return nil, "", fmt.Errorf("复制数据表 %s: %w", dataset.Label, err)
		}
	}
	_, _ = db.ExecContext(context.Background(), "DETACH "+quoteIdentifier("_share_source"))
	if err := db.Close(); err != nil {
		return nil, "", fmt.Errorf("保存分享数据: %w", err)
	}
	if err := replaceFile(temporary, target); err != nil {
		return nil, "", err
	}
	return resolved, target, nil
}

func (m *Manager) refreshShare(ctx context.Context, id string) error {
	m.mu.Lock()
	record, ok := m.cloneShareLocked(id)
	if !ok {
		m.mu.Unlock()
		return errors.New("分享不存在")
	}
	database := m.database
	if m.initErr != nil {
		err := m.initErr
		m.mu.Unlock()
		return err
	}
	m.mu.Unlock()
	if database == nil {
		return errors.New("DuckDB 服务不可用")
	}

	m.dataMu.Lock()
	defer m.dataMu.Unlock()

	targetDir := m.shareDataDir(id)
	if err := os.MkdirAll(targetDir, 0o700); err != nil {
		return fmt.Errorf("创建分享数据目录: %w", err)
	}
	suffix, err := newIdentifier("")
	if err != nil {
		return err
	}
	snapshot := filepath.Join(targetDir, "snapshot-"+suffix+".duckdb")
	defer os.Remove(snapshot)
	if err := database.Snapshot(ctx, snapshot); err != nil {
		return fmt.Errorf("创建最新数据库快照: %w", err)
	}
	selections := make([]model.ShareDatasetSelection, 0, len(record.Datasets))
	for _, dataset := range record.Datasets {
		selections = append(selections, model.ShareDatasetSelection{
			Schema: dataset.Schema,
			Name:   dataset.Name,
		})
	}
	datasets, _, err := m.materializeLocked(ctx, id, snapshot, selections)
	if err != nil {
		return err
	}
	queryPath := queryDatabasePath(targetDir)
	if len(record.Queries) > 0 {
		if err := replaceFile(snapshot, queryPath); err != nil {
			return fmt.Errorf("更新查询页面数据快照: %w", err)
		}
	} else if err := os.Remove(queryPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("移除旧查询页面数据快照: %w", err)
	}
	updatedAt := time.Now().UTC().Format(time.RFC3339Nano)
	m.mu.Lock()
	defer m.mu.Unlock()
	current, ok := m.shares[id]
	if !ok {
		return errors.New("分享不存在")
	}
	current.Datasets = datasets
	current.DataUpdatedAt = updatedAt
	current.ReportRenderedAt = m.shareReportRenderedAt(current)
	current.UpdatedAt = updatedAt
	if err := m.persistLocked(); err != nil {
		return err
	}
	return nil
}

func shareDatabasePath(dataDir string) string {
	return filepath.Join(dataDir, "share.duckdb")
}

func readOnlyDSN(path string) string {
	return path + "?access_mode=read_only"
}

func replaceFile(temporary, target string) error {
	backup := target + ".bak"
	_ = os.Remove(backup)
	hadTarget := false
	if _, err := os.Stat(target); err == nil {
		if err := os.Rename(target, backup); err != nil {
			return fmt.Errorf("备份旧分享数据: %w", err)
		}
		hadTarget = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("检查旧分享数据: %w", err)
	}
	if err := os.Rename(temporary, target); err != nil {
		if hadTarget {
			_ = os.Rename(backup, target)
		}
		return fmt.Errorf("替换分享数据: %w", err)
	}
	if hadTarget {
		_ = os.Remove(backup)
	}
	return nil
}

func quoteIdentifier(value string) string {
	return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
}

func quoteLiteral(value string) string {
	return `'` + strings.ReplaceAll(value, `'`, `''`) + `'`
}
