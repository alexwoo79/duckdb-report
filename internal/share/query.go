package share

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

const (
	defaultPageSize = 50
	maxPageSize     = 200
	maxSearchRunes  = 200
	maxFilters      = 10
	maxSorts        = 3
)

type queryRequest struct {
	Page     int           `json:"page"`
	PageSize int           `json:"pageSize"`
	Search   string        `json:"search"`
	Sort     []querySort   `json:"sort"`
	Filters  []queryFilter `json:"filters"`
}

type querySort struct {
	Column    string `json:"column"`
	Direction string `json:"direction"`
}

type queryFilter struct {
	Column   string `json:"column"`
	Operator string `json:"operator"`
	Value    string `json:"value"`
}

type queryResponse struct {
	DatasetID string              `json:"datasetId"`
	Columns   []model.ShareColumn `json:"columns"`
	Rows      [][]any             `json:"rows"`
	Total     int64               `json:"total"`
	Page      int                 `json:"page"`
	PageSize  int                 `json:"pageSize"`
	ElapsedMS int64               `json:"elapsedMs"`
}

func (m *Manager) queryDataset(
	ctx context.Context,
	shareID string,
	datasetID string,
	request queryRequest,
) (queryResponse, error) {
	m.mu.Lock()
	record, ok := m.shares[shareID]
	if !ok {
		m.mu.Unlock()
		return queryResponse{}, errShareNotFound
	}
	var dataset model.ShareDataset
	found := false
	for _, candidate := range record.Datasets {
		if candidate.ID == datasetID {
			dataset = candidate
			found = true
			break
		}
	}
	m.mu.Unlock()
	if !found {
		return queryResponse{}, errDatasetNotFound
	}

	select {
	case m.querySlots <- struct{}{}:
		defer func() { <-m.querySlots }()
	case <-ctx.Done():
		return queryResponse{}, ctx.Err()
	}

	m.dataMu.RLock()
	defer m.dataMu.RUnlock()
	path := shareDatabasePath(m.shareDataDir(shareID))
	db, err := sql.Open("duckdb", readOnlyDSN(path))
	if err != nil {
		return queryResponse{}, fmt.Errorf("打开分享数据: %w", err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return queryResponse{}, fmt.Errorf("连接分享数据: %w", err)
	}

	started := time.Now()
	countSQL, countArgs, dataSQL, dataArgs, normalized, totalLimit, err := buildDatasetQuery(dataset, request)
	if err != nil {
		return queryResponse{}, fmt.Errorf("%w: %v", errInvalidQuery, err)
	}
	var total int64
	if err := db.QueryRowContext(ctx, countSQL, countArgs...).Scan(&total); err != nil {
		return queryResponse{}, fmt.Errorf("统计分享数据: %w", err)
	}
	rows, err := db.QueryContext(ctx, dataSQL, dataArgs...)
	if err != nil {
		return queryResponse{}, fmt.Errorf("查询分享数据: %w", err)
	}
	defer rows.Close()

	result := queryResponse{
		DatasetID: dataset.ID,
		Columns:   append([]model.ShareColumn{}, dataset.Columns...),
		Rows:      make([][]any, 0, normalized.PageSize),
		Total:     total,
		Page:      normalized.Page,
		PageSize:  normalized.PageSize,
	}
	columnCount := len(result.Columns)
	for rows.Next() {
		if len(result.Rows) >= totalLimit {
			break
		}
		values := make([]any, columnCount)
		destinations := make([]any, columnCount)
		for index := range values {
			destinations[index] = &values[index]
		}
		if err := rows.Scan(destinations...); err != nil {
			return queryResponse{}, fmt.Errorf("读取分享查询结果: %w", err)
		}
		for index := range values {
			values[index] = normalizeJSONValue(values[index])
		}
		result.Rows = append(result.Rows, values)
	}
	if err := rows.Err(); err != nil {
		return queryResponse{}, fmt.Errorf("遍历分享查询结果: %w", err)
	}
	result.ElapsedMS = time.Since(started).Milliseconds()
	return result, nil
}

func buildDatasetQuery(
	dataset model.ShareDataset,
	request queryRequest,
) (string, []any, string, []any, queryRequest, int, error) {
	normalized := queryRequest{
		Page:     request.Page,
		PageSize: request.PageSize,
		Search:   strings.TrimSpace(request.Search),
		Sort:     append([]querySort{}, request.Sort...),
		Filters:  append([]queryFilter{}, request.Filters...),
	}
	if normalized.Page < 1 {
		normalized.Page = 1
	}
	if normalized.PageSize <= 0 {
		normalized.PageSize = defaultPageSize
	}
	if normalized.PageSize > maxPageSize {
		return "", nil, "", nil, queryRequest{}, 0, fmt.Errorf("每页行数不能超过 %d", maxPageSize)
	}
	if len([]rune(normalized.Search)) > maxSearchRunes {
		return "", nil, "", nil, queryRequest{}, 0, fmt.Errorf("搜索文本不能超过 %d 个字符", maxSearchRunes)
	}
	if len(normalized.Filters) > maxFilters {
		return "", nil, "", nil, queryRequest{}, 0, fmt.Errorf("筛选条件不能超过 %d 个", maxFilters)
	}
	if len(normalized.Sort) > maxSorts {
		return "", nil, "", nil, queryRequest{}, 0, fmt.Errorf("排序字段不能超过 %d 个", maxSorts)
	}

	columns := make(map[string]model.ShareColumn, len(dataset.Columns))
	quotedColumns := make([]string, 0, len(dataset.Columns))
	tableAlias := quoteIdentifier(dataset.ID)
	for _, column := range dataset.Columns {
		columns[column.Name] = column
		quotedColumns = append(quotedColumns, tableAlias+"."+quoteIdentifier(column.Name))
	}
	if len(quotedColumns) == 0 {
		return "", nil, "", nil, queryRequest{}, 0, errors.New("分享数据表没有可查询字段")
	}

	conditions := make([]string, 0, len(normalized.Filters)+1)
	args := make([]any, 0, len(normalized.Filters)*2)
	if normalized.Search != "" {
		pattern := "%" + escapeLike(normalized.Search) + "%"
		searchParts := make([]string, 0, len(dataset.Columns))
		for _, column := range dataset.Columns {
			searchParts = append(searchParts, "CAST("+tableAlias+"."+quoteIdentifier(column.Name)+" AS VARCHAR) ILIKE ? ESCAPE '!'")
			args = append(args, pattern)
		}
		conditions = append(conditions, "("+strings.Join(searchParts, " OR ")+")")
	}
	for _, filter := range normalized.Filters {
		column, ok := columns[filter.Column]
		if !ok {
			return "", nil, "", nil, queryRequest{}, 0, fmt.Errorf("未知筛选字段 %q", filter.Column)
		}
		expression := tableAlias + "." + quoteIdentifier(column.Name)
		operator := strings.ToLower(strings.TrimSpace(filter.Operator))
		switch operator {
		case "eq", "neq", "contains", "starts_with":
			cast := "CAST(" + expression + " AS VARCHAR)"
			switch operator {
			case "eq":
				conditions = append(conditions, cast+" = ?")
			case "neq":
				conditions = append(conditions, cast+" <> ?")
			case "contains":
				conditions = append(conditions, cast+" ILIKE ? ESCAPE '!'")
				filter.Value = "%" + escapeLike(filter.Value) + "%"
			case "starts_with":
				conditions = append(conditions, cast+" ILIKE ? ESCAPE '!'")
				filter.Value = escapeLike(filter.Value) + "%"
			}
			args = append(args, filter.Value)
		case "gt", "gte", "lt", "lte":
			symbol := map[string]string{"gt": ">", "gte": ">=", "lt": "<", "lte": "<="}[operator]
			if numericType(column.Type) {
				number, err := strconv.ParseFloat(strings.TrimSpace(filter.Value), 64)
				if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
					return "", nil, "", nil, queryRequest{}, 0, fmt.Errorf("字段 %s 需要数字筛选值", column.Name)
				}
				conditions = append(conditions, expression+" "+symbol+" ?")
				args = append(args, number)
			} else {
				conditions = append(conditions, "CAST("+expression+" AS VARCHAR) "+symbol+" ?")
				args = append(args, filter.Value)
			}
		case "is_null":
			conditions = append(conditions, expression+" IS NULL")
		case "not_null":
			conditions = append(conditions, expression+" IS NOT NULL")
		default:
			return "", nil, "", nil, queryRequest{}, 0, fmt.Errorf("不支持的筛选操作符 %q", filter.Operator)
		}
	}

	where := ""
	if len(conditions) > 0 {
		where = " WHERE " + strings.Join(conditions, " AND ")
	}
	columnList := strings.Join(quotedColumns, ", ")
	countSQL := "SELECT COUNT(*) FROM " + tableAlias + where

	orderBy := ""
	if len(normalized.Sort) > 0 {
		parts := make([]string, 0, len(normalized.Sort))
		for _, sort := range normalized.Sort {
			column, ok := columns[sort.Column]
			if !ok {
				return "", nil, "", nil, queryRequest{}, 0, fmt.Errorf("未知排序字段 %q", sort.Column)
			}
			direction := strings.ToLower(strings.TrimSpace(sort.Direction))
			if direction != "asc" && direction != "desc" {
				return "", nil, "", nil, queryRequest{}, 0, fmt.Errorf("不支持的排序方向 %q", sort.Direction)
			}
			parts = append(parts, tableAlias+"."+quoteIdentifier(column.Name)+" "+strings.ToUpper(direction))
		}
		orderBy = " ORDER BY " + strings.Join(parts, ", ")
	}
	offset := (normalized.Page - 1) * normalized.PageSize
	dataSQL := "SELECT " + columnList + " FROM " + tableAlias + where + orderBy + " LIMIT ? OFFSET ?"
	dataArgs := append(append([]any{}, args...), normalized.PageSize, offset)
	return countSQL, args, dataSQL, dataArgs, normalized, normalized.PageSize, nil
}

func escapeLike(value string) string {
	value = strings.ReplaceAll(value, "!", "!!")
	value = strings.ReplaceAll(value, "%", "!%")
	return strings.ReplaceAll(value, "_", "!_")
}

func numericType(value string) bool {
	upper := strings.ToUpper(value)
	for _, fragment := range []string{
		"INT", "DECIMAL", "NUMERIC", "REAL", "FLOAT", "DOUBLE", "HUGEINT",
	} {
		if strings.Contains(upper, fragment) {
			return true
		}
	}
	return false
}

func normalizeJSONValue(value any) any {
	switch typed := value.(type) {
	case []byte:
		return string(typed)
	case time.Time:
		return typed.Format(time.RFC3339)
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) {
			return fmt.Sprint(typed)
		}
		return typed
	case float32:
		converted := float64(typed)
		if math.IsNaN(converted) || math.IsInf(converted, 0) {
			return fmt.Sprint(typed)
		}
		return converted
	case fmt.Stringer:
		return typed.String()
	default:
		return typed
	}
}

var (
	errShareNotFound   = errors.New("分享不存在")
	errDatasetNotFound = errors.New("数据集不存在")
	errInvalidQuery    = errors.New("查询参数无效")
)
