package workspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/fsnotify/fsnotify"
)

const workspaceWatchDebounce = 120 * time.Millisecond

type pendingFileEvent struct {
	operation string
	updatedAt time.Time
}

// FileWatcher watches SQL files, QMD templates, and report artifacts under a
// workspace and emits debounced change events. Call [FileWatcher.Close] when
// the watcher is no longer needed.
type FileWatcher struct {
	root         string
	sqlRoot      string
	templateRoot string
	runsRoot     string
	watcher      *fsnotify.Watcher
	events       chan model.WorkspaceFileEvent
	done         chan struct{}
	closeOnce    sync.Once
}

// NewFileWatcher starts watching root and the recursive SQL, template, and runs
// subtrees. Missing subtrees are ignored and added if they appear later. The
// watcher emits events after a short debounce interval and buffers up to 64
// pending events.
func NewFileWatcher(root, sqlRoot, templateRoot, runsRoot string) (*FileWatcher, error) {
	native, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("create workspace file watcher: %w", err)
	}
	watcher := &FileWatcher{
		root:         filepath.Clean(root),
		sqlRoot:      filepath.Clean(sqlRoot),
		templateRoot: filepath.Clean(templateRoot),
		runsRoot:     filepath.Clean(runsRoot),
		watcher:      native,
		events:       make(chan model.WorkspaceFileEvent, 64),
		done:         make(chan struct{}),
	}
	if err := native.Add(watcher.root); err != nil {
		native.Close()
		return nil, fmt.Errorf("watch workspace root: %w", err)
	}
	for _, directory := range []string{watcher.sqlRoot, watcher.templateRoot, watcher.runsRoot} {
		if err := watcher.addDirectoryTree(directory); err != nil {
			native.Close()
			return nil, err
		}
	}
	go watcher.run()
	return watcher, nil
}

// Events returns the channel on which debounced workspace file events are
// delivered. The channel is closed when the watcher stops. Callers must not
// close it.
func (w *FileWatcher) Events() <-chan model.WorkspaceFileEvent {
	return w.events
}

// Close stops the watcher and releases its filesystem resources. It is
// idempotent; the first call returns any error from closing the underlying
// watch mechanism.
func (w *FileWatcher) Close() error {
	var closeErr error
	w.closeOnce.Do(func() {
		close(w.done)
		closeErr = w.watcher.Close()
	})
	return closeErr
}

func (w *FileWatcher) run() {
	defer close(w.events)
	ticker := time.NewTicker(workspaceWatchDebounce)
	defer ticker.Stop()
	pending := make(map[string]pendingFileEvent)

	for {
		select {
		case <-w.done:
			return
		case event, ok := <-w.watcher.Events:
			if !ok {
				return
			}
			if event.Op&fsnotify.Create != 0 {
				if info, err := os.Stat(event.Name); err == nil && info.IsDir() {
					if !w.isManagedDirectory(event.Name) {
						continue
					}
					_ = w.addDirectoryTree(event.Name)
					if _, _, ok := w.classify(event.Name); !ok {
						continue
					}
				}
			}
			if _, _, ok := w.classify(event.Name); !ok {
				continue
			}
			if event.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Remove|fsnotify.Rename) == 0 {
				continue
			}
			operation := "change"
			if event.Op&(fsnotify.Remove|fsnotify.Rename) != 0 {
				operation = "remove"
			}
			pending[filepath.Clean(event.Name)] = pendingFileEvent{
				operation: operation,
				updatedAt: time.Now(),
			}
		case _, ok := <-w.watcher.Errors:
			if !ok {
				return
			}
		case now := <-ticker.C:
			for path, event := range pending {
				if now.Sub(event.updatedAt) < workspaceWatchDebounce {
					continue
				}
				relative, kind, ok := w.classify(path)
				delete(pending, path)
				if !ok {
					continue
				}
				select {
				case w.events <- model.WorkspaceFileEvent{
					Path:      relative,
					Kind:      kind,
					Operation: event.operation,
				}:
				case <-w.done:
					return
				}
			}
		}
	}
}

func (w *FileWatcher) addDirectoryTree(directory string) error {
	info, err := os.Stat(directory)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect watched directory %q: %w", directory, err)
	}
	if !info.IsDir() {
		return nil
	}
	err = filepath.WalkDir(directory, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() {
			return nil
		}
		if err := w.watcher.Add(path); err != nil {
			return fmt.Errorf("watch directory %q: %w", path, err)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("watch directory tree %q: %w", directory, err)
	}
	return nil
}

func (w *FileWatcher) isManagedDirectory(path string) bool {
	return pathWithin(w.sqlRoot, path) ||
		pathWithin(w.templateRoot, path) ||
		pathWithin(w.runsRoot, path)
}

func (w *FileWatcher) classify(path string) (string, string, bool) {
	clean := filepath.Clean(path)
	switch {
	case pathWithin(w.sqlRoot, clean) && strings.EqualFold(filepath.Ext(clean), ".sql"):
		return filepath.ToSlash(relativePath(w.root, clean)), "sql", true
	case pathWithin(w.templateRoot, clean) && strings.EqualFold(filepath.Ext(clean), ".qmd"):
		return filepath.ToSlash(relativePath(w.root, clean)), "template", true
	case pathWithin(w.runsRoot, clean) && clean != filepath.Clean(w.runsRoot):
		relative := filepath.ToSlash(relativePath(w.root, clean))
		if filepath.Dir(clean) == filepath.Clean(w.runsRoot) {
			return relative, "report", true
		}
		base := strings.ToLower(filepath.Base(clean))
		extension := strings.ToLower(filepath.Ext(base))
		switch {
		case base == "analysis.duckdb" || base == "analysis.duckdb.wal":
			return relative, "snapshot", true
		case strings.HasPrefix(base, "report") && (extension == ".html" || extension == ".pdf"):
			return relative, "report", true
		}
		return "", "", false
	default:
		return "", "", false
	}
}

func pathWithin(base, target string) bool {
	relative, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	return relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func relativePath(base, target string) string {
	relative, err := filepath.Rel(base, target)
	if err != nil {
		return target
	}
	return relative
}
