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
	Page        int           `json:"page"`
	PageSize    int           `json:"pageSize"`
	Search      string        `json:"search"`
	Sort        []querySort   `json:"sort"`
	Filters     []queryFilter `json:"filters"`
	FilterLogic string        `json:"filterLogic"`
}

type querySort struct {
	Column    string `json:"column"`
	Direction string `json:"direction"`
}

type queryFilter struct {
	Column    string `json:"column"`
	Operator  string `json:"operator"`
	Value     string `json:"value"`
	Connector string `json:"connector"`
}

type queryResponse struct {
	DatasetID string              `json:"datasetId"`
	Columns   []model.ShareColumn `json:"columns"`
	Rows      [][]any             `json:"rows"`
	Summary   []columnSummary     `json:"summary"`
	Total     int64               `json:"total"`
	Page      int                 `json:"page"`
	PageSize  int                 `json:"pageSize"`
	ElapsedMS int64               `json:"elapsedMs"`
}

type columnSummary struct {
	Column       string `json:"column"`
	Sum          any    `json:"sum"`
	Avg          any    `json:"avg"`
	Min          any    `json:"min"`
	Max          any    `json:"max"`
	Count        int64  `json:"count"`
	NumericCount int64  `json:"numericCount"`
}

type summaryColumnPlan struct {
	column  model.ShareColumn
	numeric bool
}

type datasetQueryPlan struct {
	aggregateSQL   string
	aggregateArgs  []any
	dataSQL        string
	dataArgs       []any
	normalized     queryRequest
	pageSize       int
	summaryColumns []summaryColumnPlan
}

type queryScope struct {
	normalized         queryRequest
	columns            map[string]model.ShareColumn
	tableAlias         string
	defaultOrderColumn string
	where              string
	args               []any
}

func (m *Manager) queryDataset(
	ctx context.Context,
	shareID string,
	datasetID string,
	request queryRequest,
) (queryResponse, error) {
	select {
	case m.querySlots <- struct{}{}:
		defer func() { <-m.querySlots }()
	case <-ctx.Done():
		return queryResponse{}, ctx.Err()
	}

	m.dataMu.RLock()
	defer m.dataMu.RUnlock()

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
			dataset.Columns = append([]model.ShareColumn{}, candidate.Columns...)
			found = true
			break
		}
	}
	m.mu.Unlock()
	if !found {
		return queryResponse{}, errDatasetNotFound
	}

	return m.queryStoredDataset(
		ctx,
		shareDatabasePath(m.shareDataDir(shareID)),
		dataset,
		"",
		request,
	)
}

func (m *Manager) queryStoredDataset(
	ctx context.Context,
	path string,
	dataset model.ShareDataset,
	defaultOrderColumn string,
	request queryRequest,
) (queryResponse, error) {
	db, err := sql.Open("duckdb", readOnlyDSN(path))
	if err != nil {
		return queryResponse{}, fmt.Errorf("打开分享数据: %w", err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return queryResponse{}, fmt.Errorf("连接分享数据: %w", err)
	}

	started := time.Now()
	plan, err := buildDatasetQueryWithDefaultOrder(
		dataset,
		request,
		defaultOrderColumn,
	)
	if err != nil {
		return queryResponse{}, fmt.Errorf("%w: %v", errInvalidQuery, err)
	}
	total, summaries, err := queryColumnSummaries(
		ctx,
		db,
		plan.aggregateSQL,
		plan.aggregateArgs,
		plan.summaryColumns,
	)
	if err != nil {
		return queryResponse{}, fmt.Errorf("统计分享数据: %w", err)
	}
	rows, err := db.QueryContext(ctx, plan.dataSQL, plan.dataArgs...)
	if err != nil {
		return queryResponse{}, fmt.Errorf("查询分享数据: %w", err)
	}
	defer rows.Close()

	result := queryResponse{
		DatasetID: dataset.ID,
		Columns:   append([]model.ShareColumn{}, dataset.Columns...),
		Rows:      make([][]any, 0, plan.normalized.PageSize),
		Summary:   summaries,
		Total:     total,
		Page:      plan.normalized.Page,
		PageSize:  plan.normalized.PageSize,
	}
	columnCount := len(result.Columns)
	for rows.Next() {
		if len(result.Rows) >= plan.pageSize {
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

func queryColumnSummaries(
	ctx context.Context,
	db *sql.DB,
	aggregateSQL string,
	aggregateArgs []any,
	summaryColumns []summaryColumnPlan,
) (int64, []columnSummary, error) {
	var total int64
	summaryCount := len(summaryColumns)
	sums := make([]sql.NullFloat64, summaryCount)
	averages := make([]sql.NullFloat64, summaryCount)
	minimums := make([]sql.NullFloat64, summaryCount)
	maximums := make([]sql.NullFloat64, summaryCount)
	counts := make([]int64, summaryCount)
	numericCounts := make([]int64, summaryCount)
	destinations := []any{&total}
	for index, column := range summaryColumns {
		destinations = append(destinations, &counts[index])
		if !column.numeric {
			continue
		}
		destinations = append(
			destinations,
			&sums[index],
			&averages[index],
			&minimums[index],
			&maximums[index],
			&numericCounts[index],
		)
	}
	if err := db.QueryRowContext(
		ctx,
		aggregateSQL,
		aggregateArgs...,
	).Scan(destinations...); err != nil {
		return 0, nil, err
	}
	summaries := make([]columnSummary, 0, summaryCount)
	for index, column := range summaryColumns {
		summary := columnSummary{
			Column: column.column.Name,
			Count:  counts[index],
		}
		if column.numeric {
			summary.Sum = nullableFloat(sums[index])
			summary.Avg = nullableFloat(averages[index])
			summary.Min = nullableFloat(minimums[index])
			summary.Max = nullableFloat(maximums[index])
			summary.NumericCount = numericCounts[index]
		}
		summaries = append(summaries, summary)
	}
	return total, summaries, nil
}

func buildDatasetQuery(
	dataset model.ShareDataset,
	request queryRequest,
) (datasetQueryPlan, error) {
	return buildDatasetQueryWithDefaultOrder(dataset, request, "")
}

func buildDatasetQueryWithDefaultOrder(
	dataset model.ShareDataset,
	request queryRequest,
	defaultOrderColumn string,
) (datasetQueryPlan, error) {
	scope, err := prepareQueryScopeWithDefaultOrder(
		dataset,
		request,
		defaultOrderColumn,
	)
	if err != nil {
		return datasetQueryPlan{}, err
	}
	quotedColumns := make([]string, 0, len(dataset.Columns))
	for _, column := range dataset.Columns {
		quotedColumns = append(
			quotedColumns,
			scope.tableAlias+"."+quoteIdentifier(column.Name),
		)
	}
	columnList := strings.Join(quotedColumns, ", ")
	aggregateParts, summaryColumns := buildColumnSummarySelect(
		scope.tableAlias,
		dataset.Columns,
	)
	aggregateSQL := "SELECT " + strings.Join(aggregateParts, ", ") +
		" FROM " + scope.tableAlias + scope.where

	orderBy, err := scope.orderBySQL()
	if err != nil {
		return datasetQueryPlan{}, err
	}
	normalized := scope.normalized
	offset := (normalized.Page - 1) * normalized.PageSize
	dataSQL := "SELECT " + columnList + " FROM " + scope.tableAlias +
		scope.where + orderBy + " LIMIT ? OFFSET ?"
	dataArgs := append(
		append([]any{}, scope.args...),
		normalized.PageSize,
		offset,
	)
	return datasetQueryPlan{
		aggregateSQL:   aggregateSQL,
		aggregateArgs:  append([]any{}, scope.args...),
		dataSQL:        dataSQL,
		dataArgs:       dataArgs,
		normalized:     normalized,
		pageSize:       normalized.PageSize,
		summaryColumns: summaryColumns,
	}, nil
}

func buildColumnSummarySelect(
	tableAlias string,
	columns []model.ShareColumn,
) ([]string, []summaryColumnPlan) {
	aggregateParts := []string{"COUNT(*)"}
	summaryColumns := make([]summaryColumnPlan, 0, len(columns))
	for _, column := range columns {
		expression := tableAlias + "." + quoteIdentifier(column.Name)
		plan := summaryColumnPlan{
			column:  column,
			numeric: numericType(column.Type) || rateLikeColumn(column.Name),
		}
		summaryColumns = append(summaryColumns, plan)
		aggregateParts = append(aggregateParts, "COUNT("+expression+")")
		if !plan.numeric {
			continue
		}
		numericExpression := expression
		if !numericType(column.Type) {
			numericExpression = "TRY_CAST(REPLACE(REPLACE(CAST(" +
				expression +
				" AS VARCHAR), ',', ''), '%', '') AS DOUBLE)"
		}
		aggregateParts = append(
			aggregateParts,
			"CAST(SUM("+numericExpression+") AS DOUBLE)",
			"CAST(AVG("+numericExpression+") AS DOUBLE)",
			"CAST(MIN("+numericExpression+") AS DOUBLE)",
			"CAST(MAX("+numericExpression+") AS DOUBLE)",
			"COUNT("+numericExpression+")",
		)
	}
	return aggregateParts, summaryColumns
}

func prepareQueryScope(
	dataset model.ShareDataset,
	request queryRequest,
) (queryScope, error) {
	return prepareQueryScopeWithDefaultOrder(dataset, request, "")
}

func prepareQueryScopeWithDefaultOrder(
	dataset model.ShareDataset,
	request queryRequest,
	defaultOrderColumn string,
) (queryScope, error) {
	normalized := queryRequest{
		Page:        request.Page,
		PageSize:    request.PageSize,
		Search:      strings.TrimSpace(request.Search),
		Sort:        append([]querySort{}, request.Sort...),
		Filters:     append([]queryFilter{}, request.Filters...),
		FilterLogic: strings.ToLower(strings.TrimSpace(request.FilterLogic)),
	}
	if normalized.Page < 1 {
		normalized.Page = 1
	}
	if normalized.PageSize <= 0 {
		normalized.PageSize = defaultPageSize
	}
	if normalized.PageSize > maxPageSize {
		return queryScope{}, fmt.Errorf("每页行数不能超过 %d", maxPageSize)
	}
	if len([]rune(normalized.Search)) > maxSearchRunes {
		return queryScope{}, fmt.Errorf("搜索文本不能超过 %d 个字符", maxSearchRunes)
	}
	if len(normalized.Filters) > maxFilters {
		return queryScope{}, fmt.Errorf("筛选条件不能超过 %d 个", maxFilters)
	}
	if len(normalized.Sort) > maxSorts {
		return queryScope{}, fmt.Errorf("排序字段不能超过 %d 个", maxSorts)
	}
	if normalized.FilterLogic == "" {
		normalized.FilterLogic = "and"
	}
	if normalized.FilterLogic != "and" && normalized.FilterLogic != "or" {
		return queryScope{}, fmt.Errorf("不支持的筛选关系 %q", request.FilterLogic)
	}

	columns := make(map[string]model.ShareColumn, len(dataset.Columns))
	tableAlias := quoteIdentifier(dataset.ID)
	for _, column := range dataset.Columns {
		columns[column.Name] = column
	}
	if len(columns) == 0 {
		return queryScope{}, errors.New("分享数据表没有可查询字段")
	}

	conditions := make([]string, 0, 2)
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
	filterConditions := make([]string, 0, len(normalized.Filters))
	filterConnectors := make([]string, 0, len(normalized.Filters))
	for index, filter := range normalized.Filters {
		connector := "and"
		if index > 0 {
			connector = normalized.FilterLogic
			if raw := strings.ToLower(strings.TrimSpace(filter.Connector)); raw != "" {
				connector = raw
			}
			if connector != "and" && connector != "or" {
				return queryScope{}, fmt.Errorf(
					"不支持的筛选关系 %q",
					filter.Connector,
				)
			}
		}
		filterConnectors = append(filterConnectors, connector)

		column, ok := columns[filter.Column]
		if !ok {
			return queryScope{}, fmt.Errorf("未知筛选字段 %q", filter.Column)
		}
		expression := tableAlias + "." + quoteIdentifier(column.Name)
		operator := strings.ToLower(strings.TrimSpace(filter.Operator))
		switch operator {
		case "eq", "neq", "contains", "not_contains", "starts_with":
			cast := "CAST(" + expression + " AS VARCHAR)"
			switch operator {
			case "eq":
				filterConditions = append(filterConditions, cast+" = ?")
			case "neq":
				filterConditions = append(filterConditions, cast+" <> ?")
			case "contains":
				filterConditions = append(filterConditions, cast+" ILIKE ? ESCAPE '!'")
				filter.Value = "%" + escapeLike(filter.Value) + "%"
			case "not_contains":
				filterConditions = append(filterConditions, cast+" NOT ILIKE ? ESCAPE '!'")
				filter.Value = "%" + escapeLike(filter.Value) + "%"
			case "starts_with":
				filterConditions = append(filterConditions, cast+" ILIKE ? ESCAPE '!'")
				filter.Value = escapeLike(filter.Value) + "%"
			}
			args = append(args, filter.Value)
		case "gt", "gte", "lt", "lte":
			symbol := map[string]string{"gt": ">", "gte": ">=", "lt": "<", "lte": "<="}[operator]
			if numericType(column.Type) {
				number, err := strconv.ParseFloat(strings.TrimSpace(filter.Value), 64)
				if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
					return queryScope{}, fmt.Errorf("字段 %s 需要数字筛选值", column.Name)
				}
				filterConditions = append(filterConditions, expression+" "+symbol+" ?")
				args = append(args, number)
			} else {
				filterConditions = append(filterConditions, "CAST("+expression+" AS VARCHAR) "+symbol+" ?")
				args = append(args, filter.Value)
			}
		case "is_null":
			filterConditions = append(filterConditions, expression+" IS NULL")
		case "not_null":
			filterConditions = append(filterConditions, expression+" IS NOT NULL")
		default:
			return queryScope{}, fmt.Errorf("不支持的筛选操作符 %q", filter.Operator)
		}
	}

	if len(filterConditions) > 0 {
		groups := make([][]string, 0, len(filterConditions))
		current := []string{filterConditions[0]}
		for index := 1; index < len(filterConditions); index++ {
			if filterConnectors[index] == "or" {
				groups = append(groups, current)
				current = []string{filterConditions[index]}
				continue
			}
			current = append(current, filterConditions[index])
		}
		groups = append(groups, current)

		parts := make([]string, 0, len(groups))
		for _, group := range groups {
			if len(group) == 1 {
				parts = append(parts, group[0])
				continue
			}
			parts = append(parts, "("+strings.Join(group, " AND ")+")")
		}
		expression := strings.Join(parts, " OR ")
		if len(groups) > 1 {
			expression = "(" + expression + ")"
		}
		conditions = append(conditions, expression)
	}

	where := ""
	if len(conditions) > 0 {
		where = " WHERE " + strings.Join(conditions, " AND ")
	}
	return queryScope{
		normalized:         normalized,
		columns:            columns,
		tableAlias:         tableAlias,
		defaultOrderColumn: defaultOrderColumn,
		where:              where,
		args:               args,
	}, nil
}

func (s queryScope) orderBySQL() (string, error) {
	if len(s.normalized.Sort) == 0 {
		if s.defaultOrderColumn != "" {
			return " ORDER BY " + s.tableAlias + "." +
				quoteIdentifier(s.defaultOrderColumn) + " ASC", nil
		}
		return "", nil
	}
	parts := make([]string, 0, len(s.normalized.Sort))
	for _, sort := range s.normalized.Sort {
		column, ok := s.columns[sort.Column]
		if !ok {
			return "", fmt.Errorf("未知排序字段 %q", sort.Column)
		}
		direction := strings.ToLower(strings.TrimSpace(sort.Direction))
		if direction != "asc" && direction != "desc" {
			return "", fmt.Errorf("不支持的排序方向 %q", sort.Direction)
		}
		parts = append(
			parts,
			s.tableAlias+"."+quoteIdentifier(column.Name)+" "+strings.ToUpper(direction),
		)
	}
	return " ORDER BY " + strings.Join(parts, ", "), nil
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

func rateLikeColumn(name string) bool {
	lower := strings.ToLower(name)
	for _, marker := range []string{
		"率", "比例", "占比", "百分比", "平均", "均值",
		"rate", "ratio", "percent", "avg", "average",
	} {
		if strings.Contains(lower, marker) {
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

func nullableFloat(value sql.NullFloat64) any {
	if !value.Valid {
		return nil
	}
	return normalizeJSONValue(value.Float64)
}

var (
	errShareNotFound   = errors.New("分享不存在")
	errDatasetNotFound = errors.New("数据集不存在")
	errInvalidQuery    = errors.New("查询参数无效")
)
