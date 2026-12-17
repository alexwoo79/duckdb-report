package workspace

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFileWatcherEmitsSQLChange(t *testing.T) {
	root := t.TempDir()
	sqlRoot := filepath.Join(root, "sql")
	templateRoot := filepath.Join(root, "templates")
	runsRoot := filepath.Join(root, "runs")
	for _, directory := range []string{sqlRoot, templateRoot, runsRoot} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	watcher, err := NewFileWatcher(root, sqlRoot, templateRoot, runsRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer watcher.Close()

	path := filepath.Join(sqlRoot, "query.sql")
	if err := os.WriteFile(path, []byte("SELECT 1;"), 0o644); err != nil {
		t.Fatal(err)
	}

	select {
	case event := <-watcher.Events():
		if event.Path != "sql/query.sql" || event.Kind != "sql" || event.Operation != "change" {
			t.Fatalf("event = %#v", event)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for SQL file event")
	}
}

func TestFileWatcherEmitsRunArtifactChanges(t *testing.T) {
	root := t.TempDir()
	sqlRoot := filepath.Join(root, "sql")
	templateRoot := filepath.Join(root, "templates")
	runsRoot := filepath.Join(root, "runs")
	runDir := filepath.Join(runsRoot, "20261217-monthly")
	for _, directory := range []string{sqlRoot, templateRoot, runDir} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	watcher, err := NewFileWatcher(root, sqlRoot, templateRoot, runsRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer watcher.Close()

	reportPath := filepath.Join(runDir, "report.html")
	if err := os.WriteFile(reportPath, []byte("<h1>report</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitForWorkspaceEvent(t, watcher, "runs/20261217-monthly/report.html", "report")

	snapshotPath := filepath.Join(runDir, "analysis.duckdb")
	if err := os.WriteFile(snapshotPath, []byte("snapshot"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitForWorkspaceEvent(t, watcher, "runs/20261217-monthly/analysis.duckdb", "snapshot")
}

func TestFileWatcherEmitsNewRunDirectory(t *testing.T) {
	root := t.TempDir()
	sqlRoot := filepath.Join(root, "sql")
	templateRoot := filepath.Join(root, "templates")
	runsRoot := filepath.Join(root, "runs")
	for _, directory := range []string{sqlRoot, templateRoot, runsRoot} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	watcher, err := NewFileWatcher(root, sqlRoot, templateRoot, runsRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer watcher.Close()

	if err := os.Mkdir(filepath.Join(runsRoot, "20261217-new"), 0o755); err != nil {
		t.Fatal(err)
	}
	waitForWorkspaceEvent(t, watcher, "runs/20261217-new", "report")
}

func waitForWorkspaceEvent(t *testing.T, watcher *FileWatcher, wantPath, wantKind string) {
	t.Helper()
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	for {
		select {
		case event := <-watcher.Events():
			if event.Path == wantPath && event.Kind == wantKind {
				return
			}
		case <-timer.C:
			t.Fatalf("timed out waiting for workspace event %q (%s)", wantPath, wantKind)
		}
	}
}

func TestFileWatcherClassifiesNestedFiles(t *testing.T) {
	root := t.TempDir()
	watcher := &FileWatcher{
		root:         root,
		sqlRoot:      filepath.Join(root, "sql"),
		templateRoot: filepath.Join(root, "templates"),
		runsRoot:     filepath.Join(root, "runs"),
	}

	tests := []struct {
		path      string
		wantPath  string
		wantKind  string
		wantMatch bool
	}{
		{filepath.Join(root, "sql", "nested", "query.sql"), "sql/nested/query.sql", "sql", true},
		{filepath.Join(root, "templates", "reports", "report.qmd"), "templates/reports/report.qmd", "template", true},
		{filepath.Join(root, "runs", "run-1"), "runs/run-1", "report", true},
		{filepath.Join(root, "runs", "run-1", "report.html"), "runs/run-1/report.html", "report", true},
		{filepath.Join(root, "runs", "run-1", "analysis.duckdb"), "runs/run-1/analysis.duckdb", "snapshot", true},
		{filepath.Join(root, "data", "source.csv"), "", "", false},
		{filepath.Join(root, "templates", "notes.txt"), "", "", false},
		{filepath.Join(root, "runs", "run-1", "report_files", "chart.png"), "", "", false},
	}
	for _, test := range tests {
		path, kind, match := watcher.classify(test.path)
		if path != test.wantPath || kind != test.wantKind || match != test.wantMatch {
			t.Errorf("classify(%q) = %q, %q, %v", test.path, path, kind, match)
		}
	}
}
