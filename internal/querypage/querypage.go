// Package querypage resolves and executes saved read-only SQL query pages with
// typed named parameters.
package querypage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/alexwoo79/duckdb-report/internal/database"
	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/alexwoo79/duckdb-report/internal/workspace"
)

// ResolveSQL loads a query page's workspace SQL file or returns its inline SQL.
// A SQL file must be a workspace-relative .sql path that resolves inside the
// workspace. The returned string is the SQL text followed by the normalized
// workspace-relative file path, which is empty for inline SQL. It returns an
// error when neither source is supplied or when the file is outside the
// workspace.
func ResolveSQL(
	store *workspace.Store,
	fileValue string,
	inlineValue string,
) (string, string, error) {
	fileValue = strings.TrimSpace(fileValue)
	if fileValue != "" {
		if filepath.IsAbs(fileValue) {
			return "", "", errors.New("查询页面的 SQL 文件必须是工作区相对路径")
		}
		resolved, err := store.ResolveWorkspace(fileValue)
		if err != nil {
			return "", "", err
		}
		relative, err := filepath.Rel(store.Root, resolved)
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

// Run loads the saved query page identified by request.ID, resolves its SQL,
// validates that it is a single read-only SELECT or WITH statement, and binds
// declared named parameters through DuckDB's native parameter support. Missing
// values fall back to parameter defaults; required values, numeric conversion,
// manual select options, and live DISTINCT select options are validated before
// execution. A non-positive MaxRows defaults to 500, and context cancellation
// is honored by the database query.
func Run(
	ctx context.Context,
	store *workspace.Store,
	db *database.Service,
	request model.QueryPageRunRequest,
) (model.QueryPageRunResult, error) {
	id := strings.TrimSpace(request.ID)
	pages, err := store.LoadQueryPages()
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
	sqlText, resolvedFile, err := ResolveSQL(store, page.SQLFile, page.SQL)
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
	args, err := parameterArgs(ctx, db, page, names, request.Params)
	if err != nil {
		return model.QueryPageRunResult{}, err
	}
	limit := page.MaxRows
	if limit <= 0 {
		limit = 500
	}
	result, err := db.QueryWithNamed(ctx, sqlText, limit, args)
	if err != nil {
		return model.QueryPageRunResult{}, fmt.Errorf("执行查询页面: %w", err)
	}
	return model.QueryPageRunResult{
		QueryPageID:     page.ID,
		ResolvedSQLFile: resolvedFile,
		QueryResult:     result,
	}, nil
}

func parameterArgs(
	ctx context.Context,
	db *database.Service,
	page *model.QueryPage,
	names []string,
	values map[string]string,
) (map[string]any, error) {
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
		value := values[name]
		if strings.TrimSpace(value) == "" {
			value = parameter.DefaultValue
		}
		if parameter.Required && strings.TrimSpace(value) == "" {
			return nil, fmt.Errorf("缺少必填参数：%s", parameter.Label)
		}
		if parameter.Type == model.QueryParamSelect &&
			parameter.OptionSource == model.QueryParamOptionDistinct &&
			strings.TrimSpace(value) != "" {
			options, err := LoadDistinctColumnValues(
				ctx,
				db,
				parameter.OptionColumn,
				DefaultOptionLimit,
			)
			if err != nil {
				return nil, fmt.Errorf("参数 %s 加载下拉选项失败: %w", parameter.Label, err)
			}
			parameter.Options = options
		}
		converted, err := parameterValue(parameter, value)
		if err != nil {
			return nil, err
		}
		args[name] = converted
	}
	return args, nil
}

func parameterValue(parameter model.QueryPageParameter, value string) (any, error) {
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
