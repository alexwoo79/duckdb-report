// Package workflow validates workflow definitions and resolves step parameters
// and workspace paths used by the workflow runner and CLI.
package workflow

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/alexwoo79/duckdb-report/internal/template"
)

var (
	// ErrWorkflowInvalid marks a workflow-level validation error such as a
	// missing name, missing steps, or duplicate preset or step identifiers.
	ErrWorkflowInvalid = errors.New("workflow is invalid")
	// ErrStepInvalid marks an invalid step kind, preset reference, or workspace
	// path.
	ErrStepInvalid = errors.New("workflow step is invalid")
	// ErrVariableMissing is returned when a template placeholder has no value.
	ErrVariableMissing = template.ErrVariableMissing
)

// Validate checks that w has a name, at least one step, unique preset and step
// IDs, supported step kinds, and a preset reference for every step. It does not
// validate whether each preset's type matches its step kind.
func Validate(w model.Workflow) error {
	if strings.TrimSpace(w.Name) == "" {
		return fmt.Errorf("%w: name is required", ErrWorkflowInvalid)
	}
	if len(w.Steps) == 0 {
		return fmt.Errorf("%w: at least one step is required", ErrWorkflowInvalid)
	}

	presets := make(map[string]model.Preset, len(w.Presets))
	for _, preset := range w.Presets {
		if strings.TrimSpace(preset.ID) == "" {
			return fmt.Errorf("%w: preset id is required", ErrWorkflowInvalid)
		}
		if _, exists := presets[preset.ID]; exists {
			return fmt.Errorf("%w: duplicate preset %q", ErrWorkflowInvalid, preset.ID)
		}
		presets[preset.ID] = preset
	}

	stepIDs := make(map[string]struct{}, len(w.Steps))
	for _, step := range w.Steps {
		if strings.TrimSpace(step.ID) == "" {
			return fmt.Errorf("%w: step id is required", ErrWorkflowInvalid)
		}
		if _, exists := stepIDs[step.ID]; exists {
			return fmt.Errorf("%w: duplicate step %q", ErrWorkflowInvalid, step.ID)
		}
		stepIDs[step.ID] = struct{}{}
		switch step.Kind {
		case model.StepImport, model.StepSQL, model.StepRender, model.StepExport:
		default:
			return fmt.Errorf("%w: unsupported kind %q", ErrStepInvalid, step.Kind)
		}
		if _, exists := presets[step.PresetID]; !exists {
			return fmt.Errorf("%w: preset %q does not exist", ErrStepInvalid, step.PresetID)
		}
	}
	return nil
}

// ParamsForStep returns the effective parameters for step by layering preset
// parameters, step overrides, and runtime values; later layers replace earlier
// keys. It returns an error when the step references a missing preset.
func ParamsForStep(w model.Workflow, step model.Step, runtime map[string]string) (map[string]string, error) {
	var preset *model.Preset
	for i := range w.Presets {
		if w.Presets[i].ID == step.PresetID {
			preset = &w.Presets[i]
			break
		}
	}
	if preset == nil {
		return nil, fmt.Errorf("%w: preset %q does not exist", ErrStepInvalid, step.PresetID)
	}

	params := make(map[string]string, len(preset.Params)+len(step.Overrides)+len(runtime))
	for key, value := range preset.Params {
		params[key] = value
	}
	for key, value := range step.Overrides {
		params[key] = value
	}
	for key, value := range runtime {
		params[key] = value
	}
	return params, nil
}

// ResolveTemplate replaces {{ variable }} placeholders with values from params.
// It returns an error wrapping [ErrVariableMissing] when one or more
// placeholders cannot be resolved.
func ResolveTemplate(input string, params map[string]string) (string, error) {
	return template.Resolve(input, params)
}

// ResolveWorkspacePath resolves value and verifies that it exists. Relative
// paths are joined to root and rejected if they escape it; absolute paths are
// accepted after the existence check. It returns an error wrapping
// [ErrStepInvalid] for an empty or escaping relative path.
func ResolveWorkspacePath(root, value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("%w: path is empty", ErrStepInvalid)
	}
	path := value
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	path = filepath.Clean(path)

	if !filepath.IsAbs(value) {
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return "", fmt.Errorf("resolve workspace path: %w", err)
		}
		if relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("%w: path escapes workspace", ErrStepInvalid)
		}
	}
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("open workflow file %q: %w", path, err)
	}
	return path, nil
}

// DefaultWorkflow returns the built-in monthly sales analysis workflow used to
// seed new workspaces.
func DefaultWorkflow() model.Workflow {
	return model.Workflow{
		ID:          "demo-monthly",
		Name:        "月度经营分析",
		Description: "导入销售明细，执行 SQL 聚合，并渲染为可预览的经营报告。",
		Runtime: map[string]string{
			"title":      "月度经营分析",
			"start_date": "2026-01-01",
			"end_date":   "2026-12-31",
		},
		Presets: []model.Preset{
			{
				ID:          "source-sales",
				Type:        model.PresetDataSource,
				Name:        "销售明细 CSV",
				Description: "示例数据源，导入时会在工作库中重建 sales 表。",
				Params: map[string]string{
					"kind":  "csv",
					"path":  "data/sales.csv",
					"table": "sales",
				},
			},
			{
				ID:          "sql-monthly",
				Type:        model.PresetSQLSet,
				Name:        "月度经营口径",
				Description: "按月份、区域与产品汇总收入、成本和毛利。",
				Params: map[string]string{
					"mode":       "file",
					"file":       "sql/monthly_analysis.sql",
					"inline_sql": "",
					"query_file": "sql/monthly_result.sql",
					"limit":      "500",
				},
			},
		},
		Steps: []model.Step{
			{ID: "import", Name: "导入销售明细", Kind: model.StepImport, PresetID: "source-sales", Enabled: true},
			{ID: "analyze", Name: "计算月度汇总", Kind: model.StepSQL, PresetID: "sql-monthly", Enabled: true},
		},
	}
}
