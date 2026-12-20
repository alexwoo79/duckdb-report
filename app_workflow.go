package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/alexwoo79/duckdb-report/internal/workflow"
	"github.com/alexwoo79/duckdb-report/internal/workflowbundle"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// SaveWorkflow persists the supplied workflow as the active workspace workflow.
// Call ValidateWorkflow first when the definition comes from outside the app.
func (a *App) SaveWorkflow(value model.Workflow) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return a.initErr
	}
	return a.store.SaveWorkflow(value)
}

// ExportWorkflowPackage prompts for a ZIP destination and exports the active
// workflow together with the workspace files it references. It returns an
// empty path when the dialog is canceled.
func (a *App) ExportWorkflowPackage() (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return "", a.initErr
	}
	current, err := a.store.LoadWorkflow()
	if err != nil {
		return "", err
	}
	destination, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "导出工作流包",
		DefaultFilename: current.ID + "-workflow.zip",
		Filters: []runtime.FileFilter{
			{DisplayName: "DuckDB Report Workflow", Pattern: "*.zip"},
		},
	})
	if err != nil {
		return "", fmt.Errorf("choose workflow package destination: %w", err)
	}
	if destination == "" {
		return "", nil
	}
	if !strings.HasSuffix(strings.ToLower(destination), ".zip") {
		destination += ".zip"
	}
	temporary := destination + ".tmp-" + time.Now().Format("20060102150405.000000000")
	file, err := os.Create(temporary)
	if err != nil {
		return "", fmt.Errorf("create workflow package: %w", err)
	}
	exportErr := workflowbundle.Export(file, a.store, current)
	closeErr := file.Close()
	if exportErr != nil {
		_ = os.Remove(temporary)
		return "", exportErr
	}
	if closeErr != nil {
		_ = os.Remove(temporary)
		return "", fmt.Errorf("close workflow package: %w", closeErr)
	}
	if err := replaceFile(temporary, destination); err != nil {
		_ = os.Remove(temporary)
		return "", err
	}
	return destination, nil
}

// ImportWorkflowPackage prompts for a workflow ZIP or JSON file, validates the
// workflow, saves it to the active workspace, and returns the imported
// definition. Canceled dialogs return a zero workflow without error.
func (a *App) ImportWorkflowPackage() (model.Workflow, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return model.Workflow{}, a.initErr
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "导入工作流包",
		Filters: []runtime.FileFilter{
			{DisplayName: "工作流文件", Pattern: "*.zip;*.json"},
		},
	})
	if err != nil {
		return model.Workflow{}, fmt.Errorf("choose workflow package: %w", err)
	}
	if path == "" {
		return model.Workflow{}, nil
	}
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return model.Workflow{}, fmt.Errorf("read workflow JSON: %w", readErr)
		}
		var imported model.Workflow
		if decodeErr := json.Unmarshal(data, &imported); decodeErr != nil {
			return model.Workflow{}, fmt.Errorf("decode workflow JSON: %w", decodeErr)
		}
		if validateErr := workflow.Validate(imported); validateErr != nil {
			return model.Workflow{}, validateErr
		}
		if saveErr := a.store.SaveWorkflow(imported); saveErr != nil {
			return model.Workflow{}, saveErr
		}
		return imported, nil
	}
	return workflowbundle.Import(path, a.store)
}

// RunWorkflow saves the requested workflow, executes its steps with a
// 20-minute timeout, and emits workflow:event notifications to the frontend as
// each step progresses.
func (a *App) RunWorkflow(request model.WorkflowRequest) (model.WorkflowResult, error) {
	var workflowRunner workflowService
	var eventContext context.Context
	ctx, finish, err := a.beginLongOperation(20*time.Minute, func() error {
		if err := a.store.SaveWorkflow(request.Workflow); err != nil {
			return err
		}
		workflowRunner = a.runner
		eventContext = a.ctx
		return nil
	})
	if err != nil {
		return model.WorkflowResult{}, err
	}
	defer finish()
	return workflowRunner.Run(ctx, request, func(event model.StepEvent) {
		runtime.EventsEmit(eventContext, "workflow:event", event)
	})
}

// ValidateWorkflow reports whether a workflow definition has valid steps,
// references, and parameters.
func (a *App) ValidateWorkflow(value model.Workflow) error {
	return workflow.Validate(value)
}
