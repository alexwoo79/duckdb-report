package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/database"
	"github.com/alexwoo79/duckdb-report/internal/model"
)

var queryPageIDPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,79}$`)

func (a *App) SaveQueryPage(request model.QueryPage) (model.QueryPage, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return model.QueryPage{}, a.initErr
	}

	page := request
	page.ID = strings.TrimSpace(page.ID)
	page.Name = strings.TrimSpace(page.Name)
	page.Description = strings.TrimSpace(page.Description)
	page.SQLFile = strings.TrimSpace(filepath.ToSlash(page.SQLFile))
	if page.Name == "" {
		return model.QueryPage{}, errors.New("查询页面名称不能为空")
	}
	if len([]rune(page.Name)) > 80 {
		return model.QueryPage{}, errors.New("查询页面名称不能超过 80 个字符")
	}
	if page.ID == "" {
		page.ID = "qry_" + strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	if !queryPageIDPattern.MatchString(page.ID) {
		return model.QueryPage{}, errors.New("查询页面 ID 无效")
	}

	sqlText, resolvedFile, err := a.resolveQueryPageSQL(page.SQLFile, page.SQL)
	if err != nil {
		return model.QueryPage{}, err
	}
	if err := database.ValidateReadOnlySQL(sqlText); err != nil {
		return model.QueryPage{}, err
	}
	names, err := database.ExtractSQLParameters(sqlText)
	if err != nil {
		return model.QueryPage{}, err
	}
	page.Parameters, err = normalizeQueryPageParameters(page.Parameters, names)
	if err != nil {
		return model.QueryPage{}, err
	}
	if page.MaxRows == 0 {
		page.MaxRows = 500
	}
	if page.MaxRows < 1 || page.MaxRows > 5000 {
		return model.QueryPage{}, errors.New("最大返回行数必须在 1 到 5000 之间")
	}
	page.SQLFile = resolvedFile

	pages, err := a.store.LoadQueryPages()
	if err != nil {
		return model.QueryPage{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	updated := false
	for index := range pages {
		if pages[index].ID == page.ID {
			page.CreatedAt = pages[index].CreatedAt
			if page.CreatedAt == "" {
				page.CreatedAt = now
			}
			pages[index] = page
			updated = true
			break
		}
	}
	if !updated {
		page.CreatedAt = now
		pages = append(pages, page)
	}
	page.UpdatedAt = now
	for index := range pages {
		if pages[index].ID == page.ID {
			pages[index].UpdatedAt = now
			break
		}
	}
	if err := a.store.SaveQueryPages(pages); err != nil {
		return model.QueryPage{}, err
	}
	return page, nil
}

func (a *App) DeleteQueryPage(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return a.initErr
	}
	id = strings.TrimSpace(id)
	pages, err := a.store.LoadQueryPages()
	if err != nil {
		return err
	}
	filtered := pages[:0]
	found := false
	for _, page := range pages {
		if page.ID == id {
			found = true
			continue
		}
		filtered = append(filtered, page)
	}
	if !found {
		return errors.New("查询页面不存在")
	}
	return a.store.SaveQueryPages(filtered)
}

func (a *App) RunQueryPage(request model.QueryPageRunRequest) (model.QueryPageRunResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return model.QueryPageRunResult{}, a.initErr
	}
	id := strings.TrimSpace(request.ID)
	pages, err := a.store.LoadQueryPages()
	if err != nil {
		return model.QueryPageRunResult{}, err
	}
	var page *model.QueryPage
	for index := range pages {
		if pages[index].ID == id {
			page = &pages[index]
			break
		}
	}
	if page == nil {
		return model.QueryPageRunResult{}, errors.New("查询页面不存在")
	}
	sqlText, resolvedFile, err := a.resolveQueryPageSQL(page.SQLFile, page.SQL)
	if err != nil {
		return model.QueryPageRunResult{}, err
	}
	if err := database.ValidateReadOnlySQL(sqlText); err != nil {
		return model.QueryPageRunResult{}, err
	}
	names, err := database.ExtractSQLParameters(sqlText)
	if err != nil {
		return model.QueryPageRunResult{}, err
	}
	parameterIndex := make(map[string]model.QueryPageParameter, len(page.Parameters))
	for _, parameter := range page.Parameters {
		parameterIndex[parameter.Key] = parameter
	}
	args := make(map[string]any, len(names))
	for _, name := range names {
		parameter, ok := parameterIndex[name]
		if !ok {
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
			return model.QueryPageRunResult{}, fmt.Errorf("缺少必填参数：%s", parameter.Label)
		}
		converted, err := queryPageParameterValue(parameter, value)
		if err != nil {
			return model.QueryPageRunResult{}, err
		}
		args[name] = converted
	}
	limit := page.MaxRows
	if limit <= 0 {
		limit = 500
	}
	ctx, cancel := context.WithTimeout(a.operationContext(), 60*time.Second)
	defer cancel()
	result, err := a.database.QueryWithNamed(ctx, sqlText, limit, args)
	if err != nil {
		return model.QueryPageRunResult{}, fmt.Errorf("执行查询页面: %w", err)
	}
	return model.QueryPageRunResult{
		QueryPageID:     page.ID,
		ResolvedSQLFile: resolvedFile,
		QueryResult:     result,
	}, nil
}

func (a *App) resolveQueryPageSQL(fileValue, inlineValue string) (string, string, error) {
	fileValue = strings.TrimSpace(fileValue)
	if fileValue != "" {
		if filepath.IsAbs(fileValue) {
			return "", "", errors.New("查询页面的 SQL 文件必须是工作区相对路径")
		}
		resolved, err := a.store.ResolveWorkspace(fileValue)
		if err != nil {
			return "", "", err
		}
		relative, err := filepath.Rel(a.store.Root, resolved)
		if err != nil || relative == ".." ||
			strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return "", "", errors.New("查询页面的 SQL 文件不能超出工作区")
		}
		if !strings.EqualFold(filepath.Ext(resolved), ".sql") {
			return "", "", errors.New("查询页面只能引用 .sql 文件")
		}
		data, err := os.ReadFile(resolved)
		if err != nil {
			return "", "", fmt.Errorf("读取查询 SQL 文件: %w", err)
		}
		return string(data), filepath.ToSlash(relative), nil
	}
	if strings.TrimSpace(inlineValue) == "" {
		return "", "", errors.New("请选择 SQL 文件或填写内联 SQL")
	}
	return inlineValue, "", nil
}

func normalizeQueryPageParameters(
	configured []model.QueryPageParameter,
	names []string,
) ([]model.QueryPageParameter, error) {
	byKey := make(map[string]model.QueryPageParameter, len(configured))
	for _, parameter := range configured {
		key := strings.TrimSpace(parameter.Key)
		if key == "" {
			continue
		}
		byKey[key] = parameter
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
		parameter.Key = name
		parameter.Label = strings.TrimSpace(parameter.Label)
		if parameter.Label == "" {
			parameter.Label = name
		}
		parameter.Type = strings.ToLower(strings.TrimSpace(parameter.Type))
		if parameter.Type == "" {
			parameter.Type = model.QueryParamText
		}
		parameter.Placeholder = strings.TrimSpace(parameter.Placeholder)
		switch parameter.Type {
		case model.QueryParamText,
			model.QueryParamTextarea,
			model.QueryParamNumber,
			model.QueryParamDate:
		case model.QueryParamSelect:
			options := make([]string, 0, len(parameter.Options))
			seen := make(map[string]struct{})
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
			if len(options) == 0 {
				return nil, fmt.Errorf("参数 %s 的下拉选项不能为空", parameter.Label)
			}
			parameter.Options = options
		default:
			return nil, fmt.Errorf("参数 %s 的控件类型无效", parameter.Label)
		}
		if parameter.Type == model.QueryParamSelect &&
			parameter.DefaultValue != "" {
			validDefault := false
			for _, option := range parameter.Options {
				if option == parameter.DefaultValue {
					validDefault = true
					break
				}
			}
			if !validDefault {
				return nil, fmt.Errorf("参数 %s 的默认值不在下拉选项中", parameter.Label)
			}
		}
		result = append(result, parameter)
	}
	return result, nil
}

func queryPageParameterValue(parameter model.QueryPageParameter, value string) (any, error) {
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
