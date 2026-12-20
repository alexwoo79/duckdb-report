package main

import (
	"context"
	"testing"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/alexwoo79/duckdb-report/internal/runner"
	"github.com/alexwoo79/duckdb-report/internal/workflow"
)

type blockingReportService struct {
	started chan struct{}
	release <-chan struct{}
}

func (s *blockingReportService) Environments(context.Context) model.Environment {
	return model.Environment{}
}

func (s *blockingReportService) Render(
	ctx context.Context,
	_ model.RenderRequest,
) (model.RenderResult, error) {
	close(s.started)
	select {
	case <-s.release:
		return model.RenderResult{}, nil
	case <-ctx.Done():
		return model.RenderResult{}, ctx.Err()
	}
}

type blockingWorkflowService struct {
	started chan struct{}
	release <-chan struct{}
}

func (s *blockingWorkflowService) Run(
	ctx context.Context,
	_ model.WorkflowRequest,
	_ runner.EventSink,
) (model.WorkflowResult, error) {
	close(s.started)
	select {
	case <-s.release:
		return model.WorkflowResult{}, nil
	case <-ctx.Done():
		return model.WorkflowResult{}, ctx.Err()
	}
}

func TestRenderReportDoesNotBlockWorkspaceCalls(t *testing.T) {
	t.Parallel()
	app := newWorkspaceSwitchTestApp(t, t.TempDir())
	started := make(chan struct{})
	release := make(chan struct{})
	app.renderer = &blockingReportService{started: started, release: release}

	renderDone := make(chan error, 1)
	go func() {
		_, err := app.RenderReport(model.RenderRequest{})
		renderDone <- err
	}()
	waitForTestSignal(t, started, "RenderReport")

	runsDone := make(chan error, 1)
	go func() {
		_, err := app.ListRuns()
		runsDone <- err
	}()
	select {
	case err := <-runsDone:
		if err != nil {
			t.Fatalf("ListRuns() error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("ListRuns blocked while RenderReport was running")
	}

	close(release)
	select {
	case err := <-renderDone:
		if err != nil {
			t.Fatalf("RenderReport() error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("RenderReport did not finish after release")
	}
}

func TestRunWorkflowDoesNotBlockWorkspaceCalls(t *testing.T) {
	t.Parallel()
	app := newWorkspaceSwitchTestApp(t, t.TempDir())
	started := make(chan struct{})
	release := make(chan struct{})
	app.runner = &blockingWorkflowService{started: started, release: release}

	workflowDone := make(chan error, 1)
	go func() {
		_, err := app.RunWorkflow(model.WorkflowRequest{
			Workflow: workflow.DefaultWorkflow(),
		})
		workflowDone <- err
	}()
	waitForTestSignal(t, started, "RunWorkflow")

	runsDone := make(chan error, 1)
	go func() {
		_, err := app.ListRuns()
		runsDone <- err
	}()
	select {
	case err := <-runsDone:
		if err != nil {
			t.Fatalf("ListRuns() error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("ListRuns blocked while RunWorkflow was running")
	}

	close(release)
	select {
	case err := <-workflowDone:
		if err != nil {
			t.Fatalf("RunWorkflow() error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("RunWorkflow did not finish after release")
	}
}

func TestSaveSettingsWaitsForActiveLongOperation(t *testing.T) {
	t.Parallel()
	app := newWorkspaceSwitchTestApp(t, t.TempDir())
	started := make(chan struct{})
	release := make(chan struct{})
	app.renderer = &blockingReportService{started: started, release: release}

	renderDone := make(chan error, 1)
	go func() {
		_, err := app.RenderReport(model.RenderRequest{})
		renderDone <- err
	}()
	waitForTestSignal(t, started, "RenderReport")

	nextWorkspace := t.TempDir()
	switchDone := make(chan error, 1)
	go func() {
		_, err := app.SaveSettings(model.AppSettings{
			DisplayName: "Switched workspace",
			Workspace:   nextWorkspace,
			UIFontSize:  13,
		})
		switchDone <- err
	}()
	select {
	case err := <-switchDone:
		close(release)
		t.Fatalf("SaveSettings returned before active render finished: %v", err)
	case <-time.After(200 * time.Millisecond):
	}

	close(release)
	select {
	case err := <-renderDone:
		if err != nil {
			t.Fatalf("RenderReport() error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("RenderReport did not finish after release")
	}
	select {
	case err := <-switchDone:
		if err != nil {
			t.Fatalf("SaveSettings() error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("SaveSettings did not finish after render completed")
	}
}

func waitForTestSignal(t *testing.T, signal <-chan struct{}, operation string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(time.Second):
		t.Fatalf("%s did not start", operation)
	}
}
