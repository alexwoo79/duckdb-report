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
	"sort"
	"strings"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/database"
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
	datasets, currentCatalog, dataSnapshotAt, err := m.inspectWorkspaceShareSource(ctx)
	if err != nil {
		return model.ShareSourceInfo{}, err
	}
	return model.ShareSourceInfo{
		RunID:            strings.TrimSpace(runID),
		ReportFile:       reportFile,
		ReportRenderedAt: fileModifiedAt(filepath.Join(runDir, reportFile)),
		DataSnapshotAt:   dataSnapshotAt,
		CurrentCatalog:   currentCatalog,
		Datasets:         datasets,
	}, nil
}

// InspectWorkspaceShareSource returns the datasets and snapshot timestamp
// available for sharing from a temporary snapshot of the active workspace
// database and its attached DuckDB catalogs.
func (m *Manager) InspectWorkspaceShareSource(ctx context.Context) (model.ShareSourceInfo, error) {
	datasets, currentCatalog, dataSnapshotAt, err := m.inspectWorkspaceShareSource(ctx)
	if err != nil {
		return model.ShareSourceInfo{}, err
	}
	return model.ShareSourceInfo{
		DataSnapshotAt: dataSnapshotAt,
		CurrentCatalog: currentCatalog,
		Datasets:       datasets,
	}, nil
}

func (m *Manager) inspectWorkspaceShareSource(
	ctx context.Context,
) ([]model.ShareDatasetCandidate, string, string, error) {
	m.mu.Lock()
	if m.initErr != nil {
		err := m.initErr
		m.mu.Unlock()
		return nil, "", "", err
	}
	database := m.database
	dataRoot := m.dataRoot
	m.mu.Unlock()
	if database == nil {
		return nil, "", "", errors.New("DuckDB 服务不可用")
	}
	if err := os.MkdirAll(dataRoot, 0o700); err != nil {
		return nil, "", "", fmt.Errorf("创建分享数据目录: %w", err)
	}
	snapshotDir, err := os.MkdirTemp(dataRoot, "inspect-")
	if err != nil {
		return nil, "", "", fmt.Errorf("创建检查快照目录: %w", err)
	}
	defer os.RemoveAll(snapshotDir)
	snapshot, err := database.SnapshotAll(ctx, snapshotDir)
	if err != nil {
		return nil, "", "", fmt.Errorf("创建当前工作库快照: %w", err)
	}
	datasets, err := inspectSnapshot(ctx, snapshot)
	if err != nil {
		return nil, "", "", err
	}
	return datasets, snapshot.CurrentCatalog, time.Now().UTC().Format(time.RFC3339), nil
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

func inspectSnapshot(
	ctx context.Context,
	snapshot database.DatabaseSnapshot,
) ([]model.ShareDatasetCandidate, error) {
	db, err := sql.Open("duckdb", ":memory:")
	if err != nil {
		return nil, fmt.Errorf("打开数据快照: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("连接数据快照: %w", err)
	}
	if err := attachSnapshotDatabases(ctx, db, snapshot); err != nil {
		return nil, err
	}
	allowedCatalogs := make(map[string]struct{}, len(snapshot.Catalogs)+1)
	allowedCatalogs[snapshot.CurrentCatalog] = struct{}{}
	for _, catalog := range snapshot.Catalogs {
		allowedCatalogs[catalog.Name] = struct{}{}
	}
	rows, err := db.QueryContext(ctx, `
		SELECT
			c.table_catalog,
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
		WHERE c.table_schema NOT IN ('information_schema', 'pg_catalog')
		ORDER BY c.table_catalog, c.table_schema, c.table_name, c.ordinal_position
	`)
	if err != nil {
		return nil, fmt.Errorf("读取快照数据表: %w", err)
	}
	defer rows.Close()

	result := make([]model.ShareDatasetCandidate, 0)
	index := make(map[string]int)
	for rows.Next() {
		var catalogName, schemaName, tableName, tableType, columnName, columnType, nullable string
		if err := rows.Scan(
			&catalogName,
			&schemaName,
			&tableName,
			&tableType,
			&columnName,
			&columnType,
			&nullable,
		); err != nil {
			return nil, fmt.Errorf("读取快照字段: %w", err)
		}
		if _, ok := allowedCatalogs[catalogName]; !ok {
			continue
		}
		key := datasetCandidateKey(catalogName, schemaName, tableName)
		position, ok := index[key]
		if !ok {
			position = len(result)
			index[key] = position
			result = append(result, model.ShareDatasetCandidate{
				Catalog: catalogName,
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

func datasetCandidateKey(catalogName, schemaName, tableName string) string {
	return catalogName + "\x00" + schemaName + "\x00" + tableName
}

func datasetIdentifier(catalogName, currentCatalog, schemaName, tableName string) string {
	key := schemaName + "\x00" + tableName
	if catalogName != "" && catalogName != currentCatalog {
		key = catalogName + "\x00" + key
	}
	sum := sha256.Sum256([]byte(key))
	return "ds_" + hex.EncodeToString(sum[:6])
}

func datasetLabel(catalogName, currentCatalog, schemaName, tableName string) string {
	parts := make([]string, 0, 3)
	if catalogName != "" && catalogName != currentCatalog {
		parts = append(parts, catalogName)
	}
	if schemaName != "" && schemaName != "main" {
		parts = append(parts, schemaName)
	}
	parts = append(parts, tableName)
	return strings.Join(parts, ".")
}

func attachSnapshotDatabases(
	ctx context.Context,
	db *sql.DB,
	snapshot database.DatabaseSnapshot,
) error {
	seen := make(map[string]struct{}, len(snapshot.Catalogs)+1)
	attach := func(name, path string) error {
		name = strings.TrimSpace(name)
		path = strings.TrimSpace(path)
		if name == "" || path == "" {
			return errors.New("快照 catalog 名称和路径不能为空")
		}
		if _, exists := seen[name]; exists {
			return fmt.Errorf("快照 catalog 名称重复：%s", name)
		}
		seen[name] = struct{}{}
		statement := fmt.Sprintf(
			"ATTACH %s AS %s (READ_ONLY)",
			quoteLiteral(path),
			quoteIdentifier(name),
		)
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("附加快照 %s: %w", name, err)
		}
		return nil
	}
	if err := attach(snapshot.CurrentCatalog, snapshot.CurrentPath); err != nil {
		return err
	}
	for _, catalog := range snapshot.Catalogs {
		if err := attach(catalog.Name, catalog.Path); err != nil {
			return err
		}
	}
	return nil
}

func materializeSnapshot(
	ctx context.Context,
	workDir string,
	snapshot database.DatabaseSnapshot,
	selections []model.ShareDatasetSelection,
) ([]model.ShareDataset, string, error) {
	resolved := make([]model.ShareDataset, 0, len(selections))
	if len(selections) == 0 {
		return resolved, "", nil
	}
	if strings.TrimSpace(snapshot.CurrentPath) == "" {
		return nil, "", errors.New("数据快照不可用")
	}
	candidates, err := inspectSnapshot(ctx, snapshot)
	if err != nil {
		return nil, "", err
	}
	candidateIndex := make(map[string]model.ShareDatasetCandidate, len(candidates))
	for _, candidate := range candidates {
		candidateIndex[datasetCandidateKey(
			candidate.Catalog,
			candidate.Schema,
			candidate.Name,
		)] = candidate
	}
	seen := make(map[string]struct{}, len(selections))
	for _, selection := range selections {
		catalogName := strings.TrimSpace(selection.Catalog)
		if catalogName == "" {
			catalogName = snapshot.CurrentCatalog
		}
		key := datasetCandidateKey(catalogName, selection.Schema, selection.Name)
		candidate, ok := candidateIndex[key]
		if !ok {
			return nil, "", fmt.Errorf(
				"当前工作库快照中不存在数据表 %s",
				datasetLabel(catalogName, snapshot.CurrentCatalog, selection.Schema, selection.Name),
			)
		}
		id := datasetIdentifier(
			candidate.Catalog,
			snapshot.CurrentCatalog,
			candidate.Schema,
			candidate.Name,
		)
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		if len(resolved) >= 32 {
			return nil, "", errors.New("单个分享最多包含 32 个数据表")
		}
		resolved = append(resolved, model.ShareDataset{
			ID: id,
			Label: datasetLabel(
				candidate.Catalog,
				snapshot.CurrentCatalog,
				candidate.Schema,
				candidate.Name,
			),
			Catalog: candidate.Catalog,
			Schema:  candidate.Schema,
			Name:    candidate.Name,
			Columns: append([]model.ShareColumn{}, candidate.Columns...),
		})
	}

	target := filepath.Join(workDir, "share.duckdb")
	db, err := sql.Open("duckdb", target)
	if err != nil {
		return nil, "", fmt.Errorf("创建分享数据: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		_ = os.Remove(target)
		return nil, "", fmt.Errorf("连接分享数据: %w", err)
	}
	if err := attachSnapshotDatabases(ctx, db, snapshot); err != nil {
		db.Close()
		_ = os.Remove(target)
		return nil, "", err
	}
	for _, dataset := range resolved {
		statement := fmt.Sprintf(
			"CREATE TABLE %s AS SELECT * FROM %s.%s.%s",
			quoteIdentifier(dataset.ID),
			quoteIdentifier(dataset.Catalog),
			quoteIdentifier(dataset.Schema),
			quoteIdentifier(dataset.Name),
		)
		if _, err := db.ExecContext(ctx, statement); err != nil {
			db.Close()
			_ = os.Remove(target)
			return nil, "", fmt.Errorf("复制数据表 %s: %w", dataset.Label, err)
		}
	}
	if err := db.Close(); err != nil {
		return nil, "", fmt.Errorf("保存分享数据: %w", err)
	}
	return resolved, target, nil
}

type stagedShareData struct {
	directory        string
	shareDatabase    string
	queryDatabase    string
	sourcesDirectory string
	sourceSnapshots  []persistedShareSource
	datasets         []model.ShareDataset
}

func (s stagedShareData) cleanup() {
	if s.directory != "" {
		_ = os.RemoveAll(s.directory)
	}
}

func stageShareData(
	ctx context.Context,
	targetDir string,
	databaseService *database.Service,
	selections []model.ShareDatasetSelection,
	includeQueries bool,
) (stagedShareData, error) {
	if err := os.MkdirAll(targetDir, 0o700); err != nil {
		return stagedShareData{}, fmt.Errorf("创建分享数据目录: %w", err)
	}
	stagingDir, err := os.MkdirTemp(targetDir, ".stage-")
	if err != nil {
		return stagedShareData{}, fmt.Errorf("创建分享暂存目录: %w", err)
	}
	stage := stagedShareData{
		directory:       stagingDir,
		sourceSnapshots: []persistedShareSource{},
		datasets:        []model.ShareDataset{},
	}
	cleanupOnError := true
	defer func() {
		if cleanupOnError {
			stage.cleanup()
		}
	}()

	snapshot, err := databaseService.SnapshotAll(ctx, stagingDir)
	if err != nil {
		return stagedShareData{}, fmt.Errorf("创建当前工作库快照: %w", err)
	}
	datasets, shareDatabase, err := materializeSnapshot(ctx, stagingDir, snapshot, selections)
	if err != nil {
		return stagedShareData{}, err
	}
	stage.datasets = datasets
	stage.shareDatabase = shareDatabase
	if !includeQueries {
		cleanupOnError = false
		return stage, nil
	}

	stage.queryDatabase = snapshot.CurrentPath
	if len(snapshot.Catalogs) > 0 {
		sourcesDirectory := filepath.Join(stagingDir, "sources")
		if err := os.MkdirAll(sourcesDirectory, 0o700); err != nil {
			return stagedShareData{}, fmt.Errorf("创建查询快照目录: %w", err)
		}
		usedNames := make(map[string]struct{}, len(snapshot.Catalogs))
		for _, catalog := range snapshot.Catalogs {
			filename := shareSourceFilename(catalog.Name)
			if _, exists := usedNames[filename]; exists {
				return stagedShareData{}, fmt.Errorf("外部 catalog 快照文件名冲突：%s", filename)
			}
			usedNames[filename] = struct{}{}
			if err := os.Rename(
				catalog.Path,
				filepath.Join(sourcesDirectory, filename),
			); err != nil {
				return stagedShareData{}, fmt.Errorf("暂存外部 catalog 快照 %s: %w", catalog.Name, err)
			}
			stage.sourceSnapshots = append(stage.sourceSnapshots, persistedShareSource{
				Catalog: catalog.Name,
				File:    filename,
			})
		}
		stage.sourcesDirectory = sourcesDirectory
	}
	cleanupOnError = false
	return stage, nil
}

func shareSourceFilename(catalogName string) string {
	sum := sha256.Sum256([]byte(catalogName))
	return "source-" + hex.EncodeToString(sum[:12]) + ".duckdb"
}

func (m *Manager) refreshShare(ctx context.Context, id string) error {
	m.snapshotMu.Lock()
	defer m.snapshotMu.Unlock()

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

	targetDir := m.shareDataDir(id)
	selections := make([]model.ShareDatasetSelection, 0, len(record.Datasets))
	for _, dataset := range record.Datasets {
		selections = append(selections, model.ShareDatasetSelection{
			Catalog: dataset.Catalog,
			Schema:  dataset.Schema,
			Name:    dataset.Name,
		})
	}
	stage, err := stageShareData(
		ctx,
		targetDir,
		database,
		selections,
		len(record.Queries) > 0,
	)
	if err != nil {
		return fmt.Errorf("创建最新分享数据: %w", err)
	}
	defer stage.cleanup()
	queries := record.Queries
	if len(queries) > 0 {
		queries, err = resolveStagedShareQueryOptions(ctx, stage, queries)
		if err != nil {
			return fmt.Errorf("刷新分享查询下拉选项: %w", err)
		}
	}

	m.dataMu.Lock()
	if err := commitStagedShareData(stage, targetDir); err != nil {
		m.dataMu.Unlock()
		return err
	}
	updatedAt := time.Now().UTC().Format(time.RFC3339Nano)
	m.mu.Lock()
	current, ok := m.shares[id]
	if !ok {
		m.mu.Unlock()
		m.dataMu.Unlock()
		return errors.New("分享不存在")
	}
	current.Datasets = stage.datasets
	current.Queries = queries
	current.SourceSnapshots = stage.sourceSnapshots
	current.DataUpdatedAt = updatedAt
	current.ReportRenderedAt = m.shareReportRenderedAt(current)
	current.UpdatedAt = updatedAt
	if err := m.persistLocked(); err != nil {
		m.mu.Unlock()
		m.dataMu.Unlock()
		return err
	}
	m.mu.Unlock()
	m.dataMu.Unlock()
	return nil
}

func (m *Manager) validateEnabledShareArtifacts(ctx context.Context) error {
	m.mu.Lock()
	records := make([]persistedShare, 0, len(m.shares))
	for _, record := range m.shares {
		if record.Disabled ||
			(len(record.Datasets) == 0 && len(record.Queries) == 0) {
			continue
		}
		copied := persistedShare{
			ID:              record.ID,
			Name:            record.Name,
			Datasets:        append([]model.ShareDataset{}, record.Datasets...),
			Queries:         append([]persistedShareQuery{}, record.Queries...),
			SourceSnapshots: append([]persistedShareSource{}, record.SourceSnapshots...),
		}
		records = append(records, copied)
	}
	m.mu.Unlock()
	sort.SliceStable(records, func(i, j int) bool {
		return records[i].ID < records[j].ID
	})
	for _, record := range records {
		if err := m.validateShareArtifacts(ctx, &record); err != nil {
			return fmt.Errorf("分享“%s”的数据快照不可用：%w", record.Name, err)
		}
	}
	return nil
}

func (m *Manager) validateShareArtifacts(ctx context.Context, record *persistedShare) error {
	dataDir := m.shareDataDir(record.ID)
	if len(record.Datasets) > 0 {
		path := shareDatabasePath(dataDir)
		if err := validateDatasetSnapshot(ctx, path, record.Datasets); err != nil {
			return fmt.Errorf("数据表快照不可用: %w", err)
		}
	}
	if len(record.Queries) > 0 {
		path, err := existingQueryDatabasePath(dataDir)
		if err != nil {
			return err
		}
		attachments, err := querySnapshotAttachments(dataDir, record.SourceSnapshots)
		if err != nil {
			return err
		}
		if err := database.ValidateReadOnlyFileWithAttachments(
			ctx,
			path,
			attachments,
		); err != nil {
			return fmt.Errorf("查询页面数据快照不可用: %w", err)
		}
	}
	return nil
}

func validateDatasetSnapshot(
	ctx context.Context,
	path string,
	datasets []model.ShareDataset,
) error {
	db, err := sql.Open("duckdb", readOnlyDSN(path))
	if err != nil {
		return fmt.Errorf("打开分享数据: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("连接分享数据: %w", err)
	}
	rows, err := db.QueryContext(ctx, `
		SELECT table_name
		FROM information_schema.tables
		WHERE table_catalog = current_database()
		  AND table_schema NOT IN ('information_schema', 'pg_catalog')
	`)
	if err != nil {
		return fmt.Errorf("读取分享数据表: %w", err)
	}
	available := make(map[string]struct{})
	for rows.Next() {
		var tableName string
		if err := rows.Scan(&tableName); err != nil {
			_ = rows.Close()
			return fmt.Errorf("读取分享数据表名: %w", err)
		}
		available[tableName] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("遍历分享数据表: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("关闭分享数据表列表: %w", err)
	}
	for _, dataset := range datasets {
		if _, ok := available[dataset.ID]; !ok {
			return fmt.Errorf("缺少已授权数据表 %s", dataset.Label)
		}
	}
	return nil
}

func shareDatabasePath(dataDir string) string {
	return filepath.Join(dataDir, "share.duckdb")
}

func shareSourcesDirectory(dataDir string) string {
	return filepath.Join(dataDir, "sources")
}

func readOnlyDSN(path string) string {
	return path + "?access_mode=read_only"
}

func commitStagedShareData(stage stagedShareData, targetDir string) error {
	finalShareDatabase := shareDatabasePath(targetDir)
	if stage.shareDatabase != "" {
		if err := replaceFile(stage.shareDatabase, finalShareDatabase); err != nil {
			return err
		}
	} else if err := removeFileIfExists(finalShareDatabase); err != nil {
		return fmt.Errorf("移除旧分享数据: %w", err)
	}

	finalQueryDatabase := queryDatabasePath(targetDir)
	if stage.queryDatabase != "" {
		if err := replaceFile(stage.queryDatabase, finalQueryDatabase); err != nil {
			return err
		}
	} else if err := removeFileIfExists(finalQueryDatabase); err != nil {
		return fmt.Errorf("移除旧查询页面数据快照: %w", err)
	}
	if err := removeFileIfExists(legacyQueryDatabasePath(targetDir)); err != nil {
		return fmt.Errorf("移除旧版查询页面数据快照: %w", err)
	}

	finalSourcesDirectory := shareSourcesDirectory(targetDir)
	if stage.sourcesDirectory != "" {
		if err := replaceDirectory(stage.sourcesDirectory, finalSourcesDirectory); err != nil {
			return err
		}
	} else if err := os.RemoveAll(finalSourcesDirectory); err != nil {
		return fmt.Errorf("移除旧外部 catalog 快照: %w", err)
	}
	return nil
}

func removeFileIfExists(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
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

func replaceDirectory(temporary, target string) error {
	backup := target + ".bak"
	_ = os.RemoveAll(backup)
	hadTarget := false
	if _, err := os.Stat(target); err == nil {
		if err := os.Rename(target, backup); err != nil {
			return fmt.Errorf("备份旧分享数据目录: %w", err)
		}
		hadTarget = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("检查旧分享数据目录: %w", err)
	}
	if err := os.Rename(temporary, target); err != nil {
		if hadTarget {
			_ = os.Rename(backup, target)
		}
		return fmt.Errorf("替换分享数据目录: %w", err)
	}
	if hadTarget {
		if err := os.RemoveAll(backup); err != nil {
			return fmt.Errorf("清理旧分享数据目录: %w", err)
		}
	}
	return nil
}

func quoteIdentifier(value string) string {
	return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
}

func quoteLiteral(value string) string {
	return `'` + strings.ReplaceAll(value, `'`, `''`) + `'`
}
