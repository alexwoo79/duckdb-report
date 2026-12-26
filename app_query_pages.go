package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/database"
	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/alexwoo79/duckdb-report/internal/querypage"
)

var queryPageIDPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,79}$`)

// SaveQueryPage creates or updates a saved read-only query page. It validates
// the page ID and name, resolves inline or workspace SQL, requires a single
// SELECT or WITH query, and normalizes declared parameters. New pages default
// to 500 maximum rows and are capped at 5000.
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

// DeleteQueryPage removes a saved query page by ID and returns an error when
// the page does not exist.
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

// RunQueryPage executes a saved read-only query page with named parameters and
// returns its rows and parameter metadata. Execution has a 60-second timeout.
func (a *App) RunQueryPage(request model.QueryPageRunRequest) (model.QueryPageRunResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return model.QueryPageRunResult{}, a.initErr
	}
	ctx, cancel := context.WithTimeout(a.operationContext(), 60*time.Second)
	defer cancel()
	return querypage.Run(ctx, a.store, a.database, request)
}

// LoadDistinctColumnValues returns sorted distinct values for an
// automatically populated select parameter column. The column must use a
// qualified identifier such as contracts.status or main.contracts.status.
func (a *App) LoadDistinctColumnValues(column string) ([]string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return nil, a.initErr
	}
	ctx, cancel := context.WithTimeout(a.operationContext(), 30*time.Second)
	defer cancel()
	return querypage.LoadDistinctColumnValues(
		ctx,
		a.database,
		strings.TrimSpace(column),
		querypage.DefaultOptionLimit,
	)
}

func (a *App) resolveQueryPageSQL(fileValue, inlineValue string) (string, string, error) {
	return querypage.ResolveSQL(a.store, fileValue, inlineValue)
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
				if parameter.DefaultValue != "" && !containsOption(options, parameter.DefaultValue) {
					return nil, fmt.Errorf("参数 %s 的默认值不在下拉选项中", parameter.Label)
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

func containsOption(options []string, value string) bool {
	for _, option := range options {
		if option == value {
			return true
		}
	}
	return false
}
