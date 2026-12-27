package share

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/database"
	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/alexwoo79/duckdb-report/internal/querypage"
	"github.com/alexwoo79/duckdb-report/internal/workspace"
)

type shareQueryRequest struct {
	Params map[string]string `json:"params"`
}

type shareQueryResponse struct {
	QueryID        string              `json:"queryId"`
	ResultID       string              `json:"resultId"`
	Columns        []string            `json:"columns"`
	ColumnMetadata []model.ShareColumn `json:"columnMetadata"`
	Rows           [][]any             `json:"rows"`
	Summary        []columnSummary     `json:"summary"`
	Total          int64               `json:"total"`
	Page           int                 `json:"page"`
	PageSize       int                 `json:"pageSize"`
	RowCount       int                 `json:"rowCount"`
	Truncated      bool                `json:"truncated"`
	ElapsedMS      int64               `json:"elapsedMs"`
	Parameters     []string            `json:"parameters"`
}

func queryDatabasePath(dataDir string) string {
	return filepath.Join(dataDir, "workspace.duckdb")
}

func legacyQueryDatabasePath(dataDir string) string {
	return filepath.Join(dataDir, "queries.duckdb")
}

func existingQueryDatabasePath(dataDir string) (string, error) {
	for _, path := range []string{
		queryDatabasePath(dataDir),
		legacyQueryDatabasePath(dataDir),
	} {
		info, err := os.Stat(path)
		if err == nil && !info.IsDir() {
			return path, nil
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("检查查询页面数据快照: %w", err)
		}
	}
	return "", errors.New("查询页面数据快照不存在")
}

func (m *Manager) loadSelectedShareQueries(
	store *workspace.Store,
	requestedIDs []string,
) ([]persistedShareQuery, error) {
	if store == nil {
		return []persistedShareQuery{}, nil
	}
	ids := make([]string, 0, len(requestedIDs))
	seen := make(map[string]struct{})
	for _, value := range requestedIDs {
		id := strings.TrimSpace(value)
		if id == "" {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return []persistedShareQuery{}, nil
	}
	pages, err := store.LoadQueryPages()
	if err != nil {
		return nil, err
	}
	pageIndex := make(map[string]model.QueryPage, len(pages))
	for _, page := range pages {
		pageIndex[page.ID] = page
	}
	result := make([]persistedShareQuery, 0, len(ids))
	for _, id := range ids {
		page, ok := pageIndex[id]
		if !ok {
			return nil, fmt.Errorf("查询页面不存在：%s", id)
		}
		sqlText, err := resolveShareQuerySQL(store, page)
		if err != nil {
			return nil, err
		}
		if err := database.ValidateReadOnlySQL(sqlText); err != nil {
			return nil, fmt.Errorf("查询页面 %s：%w", page.Name, err)
		}
		names, err := database.ExtractSQLParameters(sqlText)
		if err != nil {
			return nil, fmt.Errorf("查询页面 %s：%w", page.Name, err)
		}
		parameters, err := normalizeShareQueryParameters(page.Parameters, names)
		if err != nil {
			return nil, fmt.Errorf("查询页面 %s：%w", page.Name, err)
		}
		maxRows := page.MaxRows
		if maxRows <= 0 {
			maxRows = 500
		}
		if maxRows > 5000 {
			maxRows = 5000
		}
		result = append(result, persistedShareQuery{
			ID:          page.ID,
			Name:        page.Name,
			Description: page.Description,
			SQL:         sqlText,
			Parameters:  parameters,
			MaxRows:     maxRows,
		})
	}
	return result, nil
}

func resolveShareQuerySQL(store *workspace.Store, page model.QueryPage) (string, error) {
	fileValue := strings.TrimSpace(page.SQLFile)
	if fileValue == "" {
		if strings.TrimSpace(page.SQL) == "" {
			return "", errors.New("查询页面未配置 SQL")
		}
		return page.SQL, nil
	}
	if filepath.IsAbs(fileValue) {
		return "", errors.New("查询页面的 SQL 文件必须是工作区相对路径")
	}
	resolved, err := store.ResolveWorkspace(fileValue)
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(store.Root, resolved)
	if err != nil || relative == ".." ||
		strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", errors.New("查询页面的 SQL 文件不能超出工作区")
	}
	if !strings.EqualFold(filepath.Ext(resolved), ".sql") {
		return "", errors.New("查询页面只能引用 .sql 文件")
	}
	data, err := os.ReadFile(resolved)
	if err != nil {
		return "", fmt.Errorf("读取查询 SQL 文件: %w", err)
	}
	return string(data), nil
}

func normalizeShareQueryParameters(
	configured []model.QueryPageParameter,
	names []string,
) ([]model.QueryPageParameter, error) {
	byKey := make(map[string]model.QueryPageParameter, len(configured))
	for _, parameter := range configured {
		byKey[parameter.Key] = parameter
	}
	result := make([]model.QueryPageParameter, 0, len(names))
	for _, name := range names {
		parameter, ok := byKey[name]
		if !ok {
			parameter = model.QueryPageParameter{
				Key:      name,
				Label:    name,
				Type:     model.QueryParamText,
				Required: true,
			}
		}
		if parameter.Label == "" {
			parameter.Label = name
		}
		if parameter.Type == "" {
			parameter.Type = model.QueryParamText
		}
		parameter.OptionSource = strings.ToLower(strings.TrimSpace(parameter.OptionSource))
		parameter.OptionColumn = strings.TrimSpace(parameter.OptionColumn)
		switch parameter.Type {
		case model.QueryParamText,
			model.QueryParamTextarea,
			model.QueryParamNumber,
			model.QueryParamDate:
			parameter.Options = nil
			parameter.OptionSource = ""
			parameter.OptionColumn = ""
		case model.QueryParamSelect:
			options := make([]string, 0, len(parameter.Options))
			seen := make(map[string]struct{}, len(parameter.Options))
			for _, option := range parameter.Options {
				option = strings.TrimSpace(option)
				if option == "" {
					continue
				}
				if _, exists := seen[option]; exists {
					continue
				}
				seen[option] = struct{}{}
				options = append(options, option)
			}
			if parameter.OptionSource == "" {
				parameter.OptionSource = model.QueryParamOptionManual
			}
			parameter.Options = options
			switch parameter.OptionSource {
			case model.QueryParamOptionManual:
				parameter.OptionColumn = ""
				if len(options) == 0 {
					return nil, fmt.Errorf("参数 %s 的下拉选项不能为空", parameter.Label)
				}
			case model.QueryParamOptionDistinct:
				if err := querypage.ValidateOptionColumn(parameter.OptionColumn); err != nil {
					return nil, fmt.Errorf("参数 %s：%w", parameter.Label, err)
				}
			default:
				return nil, fmt.Errorf("参数 %s 的下拉选项来源无效", parameter.Label)
			}
		default:
			return nil, fmt.Errorf("参数 %s 的控件类型无效", parameter.Label)
		}
		result = append(result, parameter)
	}
	return result, nil
}

func resolveStagedShareQueryOptions(
	ctx context.Context,
	stage stagedShareData,
	queries []persistedShareQuery,
) ([]persistedShareQuery, error) {
	if len(queries) == 0 {
		return queries, nil
	}
	attachments := make([]database.ReadOnlyAttachment, 0, len(stage.sourceSnapshots))
	for _, source := range stage.sourceSnapshots {
		attachments = append(attachments, database.ReadOnlyAttachment{
			Name: source.Catalog,
			Path: filepath.Join(stage.sourcesDirectory, source.File),
		})
	}
	resolved := make([]persistedShareQuery, len(queries))
	for index, query := range queries {
		resolved[index] = query
		resolved[index].Parameters = make(
			[]model.QueryPageParameter,
			len(query.Parameters),
		)
		for parameterIndex, parameter := range query.Parameters {
			resolved[index].Parameters[parameterIndex] = parameter
			if parameter.Type != model.QueryParamSelect ||
				parameter.OptionSource != model.QueryParamOptionDistinct {
				continue
			}
			options, err := querypage.LoadDistinctColumnValuesFromSnapshot(
				ctx,
				stage.queryDatabase,
				parameter.OptionColumn,
				querypage.DefaultOptionLimit,
				attachments,
			)
			if err != nil {
				return nil, fmt.Errorf(
					"查询页面 %s 参数 %s：%w",
					query.Name,
					parameter.Label,
					err,
				)
			}
			resolved[index].Parameters[parameterIndex].Options = options
			if parameter.DefaultValue != "" &&
				!containsShareOption(options, parameter.DefaultValue) {
				return nil, fmt.Errorf(
					"查询页面 %s 参数 %s 的默认值不在数据列去重结果中",
					query.Name,
					parameter.Label,
				)
			}
		}
	}
	return resolved, nil
}

func containsShareOption(options []string, value string) bool {
	for _, option := range options {
		if option == value {
			return true
		}
	}
	return false
}

func (m *Manager) runSharedQuery(
	ctx context.Context,
	shareID string,
	queryID string,
	request shareQueryRequest,
) (shareQueryResponse, error) {
	return m.runSharedQueryForIdentity(
		ctx,
		accessIdentity{ShareID: shareID},
		queryID,
		request,
	)
}

func (m *Manager) runSharedQueryForIdentity(
	ctx context.Context,
	identity accessIdentity,
	queryID string,
	request shareQueryRequest,
) (shareQueryResponse, error) {
	shareID := identity.ShareID
	m.cleanupQueryResults()

	select {
	case m.querySlots <- struct{}{}:
		defer func() { <-m.querySlots }()
	case <-ctx.Done():
		return shareQueryResponse{}, ctx.Err()
	}

	m.dataMu.RLock()
	defer m.dataMu.RUnlock()

	m.mu.Lock()
	record, ok := m.shares[shareID]
	if !ok {
		m.mu.Unlock()
		return shareQueryResponse{}, errShareNotFound
	}
	var query *persistedShareQuery
	for index := range record.Queries {
		if record.Queries[index].ID == queryID {
			copied := record.Queries[index]
			copied.Parameters = append([]model.QueryPageParameter{}, copied.Parameters...)
			query = &copied
			break
		}
	}
	sourceSnapshots := append([]persistedShareSource{}, record.SourceSnapshots...)
	m.mu.Unlock()
	if query == nil {
		return shareQueryResponse{}, errDatasetNotFound
	}
	if err := database.ValidateReadOnlySQL(query.SQL); err != nil {
		return shareQueryResponse{}, fmt.Errorf("%w: %v", errInvalidQuery, err)
	}
	names, err := database.ExtractSQLParameters(query.SQL)
	if err != nil {
		return shareQueryResponse{}, fmt.Errorf("%w: %v", errInvalidQuery, err)
	}
	parameterIndex := make(map[string]model.QueryPageParameter, len(query.Parameters))
	for _, parameter := range query.Parameters {
		parameterIndex[parameter.Key] = parameter
	}
	args := make(map[string]any, len(names))
	for _, name := range names {
		parameter, exists := parameterIndex[name]
		if !exists {
			parameter = model.QueryPageParameter{
				Key:      name,
				Label:    name,
				Type:     model.QueryParamText,
				Required: true,
			}
		}
		value := request.Params[name]
		if strings.TrimSpace(value) == "" {
			value = parameter.DefaultValue
		}
		if parameter.Required && strings.TrimSpace(value) == "" {
			return shareQueryResponse{}, fmt.Errorf("%w: 缺少必填参数：%s", errInvalidQuery, parameter.Label)
		}
		converted, err := shareQueryParameterValue(parameter, value)
		if err != nil {
			return shareQueryResponse{}, fmt.Errorf("%w: %v", errInvalidQuery, err)
		}
		args[name] = converted
	}
	dataDir := m.shareDataDir(shareID)
	queryPath, err := existingQueryDatabasePath(dataDir)
	if err != nil {
		return shareQueryResponse{}, err
	}
	attachments, err := querySnapshotAttachments(dataDir, sourceSnapshots)
	if err != nil {
		return shareQueryResponse{}, err
	}
	limit := query.MaxRows
	if limit <= 0 || limit > 5000 {
		limit = 500
	}
	resultID, err := newIdentifier("qrs_")
	if err != nil {
		return shareQueryResponse{}, err
	}
	if err := os.MkdirAll(m.queryResultsRoot(), 0o700); err != nil {
		return shareQueryResponse{}, fmt.Errorf("创建查询结果目录: %w", err)
	}
	resultFile := filepath.Join(m.queryResultsRoot(), resultID+".duckdb")
	materialized, err := database.MaterializeReadOnlyQueryWithAttachments(
		ctx,
		queryPath,
		resultFile,
		query.SQL,
		limit,
		args,
		attachments,
	)
	if err != nil {
		return shareQueryResponse{}, err
	}
	columns := append([]model.ShareColumn(nil), materialized.Columns...)
	columnNames := make([]string, len(columns))
	for index, column := range columns {
		columnNames[index] = column.Name
	}
	m.registerQueryResult(sharedQueryResult{
		ID:         resultID,
		ShareID:    shareID,
		GrantID:    identity.GrantID,
		QueryID:    query.ID,
		File:       resultFile,
		Columns:    columns,
		RowCount:   int(materialized.RowCount),
		Truncated:  materialized.Truncated,
		Parameters: append([]string(nil), names...),
		CreatedAt:  time.Now(),
	})
	dataset := model.ShareDataset{
		ID:      queryResultTableName,
		Columns: columns,
	}
	page, err := m.queryStoredDataset(
		ctx,
		resultFile,
		dataset,
		queryResultOrderColumn,
		queryRequest{Page: 1, PageSize: defaultPageSize},
	)
	if err != nil {
		return shareQueryResponse{}, err
	}
	return shareQueryResponse{
		QueryID:        query.ID,
		ResultID:       resultID,
		Columns:        columnNames,
		ColumnMetadata: columns,
		Rows:           page.Rows,
		Summary:        page.Summary,
		Total:          page.Total,
		Page:           page.Page,
		PageSize:       page.PageSize,
		RowCount:       int(materialized.RowCount),
		Truncated:      materialized.Truncated,
		ElapsedMS:      materialized.ElapsedMS + page.ElapsedMS,
		Parameters:     names,
	}, nil
}

func querySnapshotAttachments(
	dataDir string,
	sources []persistedShareSource,
) ([]database.ReadOnlyAttachment, error) {
	result := make([]database.ReadOnlyAttachment, 0, len(sources))
	sourcesDirectory := shareSourcesDirectory(dataDir)
	for _, source := range sources {
		catalogName := strings.TrimSpace(source.Catalog)
		filename := strings.TrimSpace(source.File)
		if catalogName == "" || filename == "" ||
			filepath.Base(filename) != filename || !safeIDPattern(filename) {
			return nil, errors.New("外部 catalog 快照配置无效")
		}
		path := filepath.Join(sourcesDirectory, filename)
		relative, err := filepath.Rel(sourcesDirectory, path)
		if err != nil || relative == ".." ||
			strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return nil, errors.New("外部 catalog 快照路径无效")
		}
		result = append(result, database.ReadOnlyAttachment{
			Name: catalogName,
			Path: path,
		})
	}
	return result, nil
}

func shareQueryParameterValue(parameter model.QueryPageParameter, value string) (any, error) {
	if strings.TrimSpace(value) == "" && !parameter.Required {
		return nil, nil
	}
	switch parameter.Type {
	case model.QueryParamNumber:
		number, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil {
			return nil, fmt.Errorf("参数 %s 必须是有效数字", parameter.Label)
		}
		return number, nil
	case model.QueryParamSelect:
		for _, option := range parameter.Options {
			if option == value {
				return value, nil
			}
		}
		return nil, fmt.Errorf("参数 %s 的值不在下拉选项中", parameter.Label)
	default:
		return value, nil
	}
}
