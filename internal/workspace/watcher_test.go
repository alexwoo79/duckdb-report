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
	for _, directory := range []string{sqlRoot, templateRoot} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	watcher, err := NewFileWatcher(root, sqlRoot, templateRoot)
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

func TestFileWatcherClassifiesNestedFiles(t *testing.T) {
	root := t.TempDir()
	watcher := &FileWatcher{
		root:         root,
		sqlRoot:      filepath.Join(root, "sql"),
		templateRoot: filepath.Join(root, "templates"),
	}

	tests := []struct {
		path      string
		wantPath  string
		wantKind  string
		wantMatch bool
	}{
		{filepath.Join(root, "sql", "nested", "query.sql"), "sql/nested/query.sql", "sql", true},
		{filepath.Join(root, "templates", "reports", "report.qmd"), "templates/reports/report.qmd", "template", true},
		{filepath.Join(root, "data", "source.csv"), "", "", false},
		{filepath.Join(root, "templates", "notes.txt"), "", "", false},
	}
	for _, test := range tests {
		path, kind, match := watcher.classify(test.path)
		if path != test.wantPath || kind != test.wantKind || match != test.wantMatch {
			t.Errorf("classify(%q) = %q, %q, %v", test.path, path, kind, match)
		}
	}
}
