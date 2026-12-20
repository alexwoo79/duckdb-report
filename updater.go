package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/alexwoo79/duckdb-report/internal/update"
	appversion "github.com/alexwoo79/duckdb-report/internal/version"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	updateRepository      = "alexwoo79/duckdb-report"
	updateCheckTimeout    = 20 * time.Second
	updateDownloadTimeout = 15 * time.Minute
	updateProgressEvent   = "update:progress"
)

type updateProgressPayload struct {
	Phase      string `json:"phase"`
	Downloaded int64  `json:"downloaded"`
	Total      int64  `json:"total"`
}

type updateState struct {
	mu             sync.Mutex
	downloadMu     sync.Mutex
	latest         *update.Release
	downloadedPath string
}

func newUpdateChecker() *update.Checker {
	return update.NewChecker(update.Config{
		Repository:     updateRepository,
		CurrentVersion: appversion.Current,
		UserAgent:      "duckdb-report/" + appversion.Current,
	})
}

// CheckForUpdates queries the configured GitHub release feed, caches the latest
// release for a subsequent download, and returns update metadata. The check
// has a 20-second timeout.
func (a *App) CheckForUpdates() (model.UpdateInfo, error) {
	if a.updater == nil {
		return model.UpdateInfo{}, errors.New("update checker is not available")
	}
	ctx, cancel := context.WithTimeout(a.operationContext(), updateCheckTimeout)
	defer cancel()
	release, err := a.updater.Check(ctx)
	if err != nil {
		return model.UpdateInfo{}, err
	}
	a.updates.mu.Lock()
	a.updates.latest = release
	a.updates.mu.Unlock()
	return release.Info(), nil
}

// DownloadUpdate downloads and verifies the release cached by CheckForUpdates,
// emitting update:progress events to the frontend. It requires a prior update
// check and has a 15-minute timeout.
func (a *App) DownloadUpdate() (model.UpdateDownload, error) {
	a.updates.downloadMu.Lock()
	defer a.updates.downloadMu.Unlock()

	a.updates.mu.Lock()
	release := a.updates.latest
	a.updates.mu.Unlock()
	if release == nil {
		return model.UpdateDownload{}, errors.New("check for updates before downloading")
	}
	downloadDir, err := updateDownloadDirectory()
	if err != nil {
		return model.UpdateDownload{}, err
	}
	ctx, cancel := context.WithTimeout(a.operationContext(), updateDownloadTimeout)
	defer cancel()
	download, err := a.updater.DownloadWithProgress(
		ctx,
		release,
		downloadDir,
		func(progress update.Progress) {
			a.emitUpdateProgress(progress)
		},
	)
	if err != nil {
		return model.UpdateDownload{}, err
	}
	a.updates.mu.Lock()
	a.updates.downloadedPath = download.Path
	a.updates.mu.Unlock()
	return download, nil
}

func (a *App) emitUpdateProgress(progress update.Progress) {
	if a.ctx == nil {
		return
	}
	runtime.EventsEmit(a.ctx, updateProgressEvent, updateProgressPayload{
		Phase:      progress.Phase,
		Downloaded: progress.Downloaded,
		Total:      progress.Total,
	})
}

// OpenUpdateRelease opens the cached release page in the user's browser.
func (a *App) OpenUpdateRelease() error {
	a.updates.mu.Lock()
	release := a.updates.latest
	a.updates.mu.Unlock()
	info := release.Info()
	if strings.TrimSpace(info.ReleaseURL) == "" {
		return errors.New("release page is not available")
	}
	if a.ctx == nil {
		return errors.New("desktop runtime is not available")
	}
	runtime.BrowserOpenURL(a.ctx, info.ReleaseURL)
	return nil
}

// OpenDownloadedUpdate opens the most recently downloaded update package with
// the operating system's default handler.
func (a *App) OpenDownloadedUpdate() error {
	a.updates.mu.Lock()
	path := a.updates.downloadedPath
	a.updates.mu.Unlock()
	if path == "" {
		return errors.New("no update package has been downloaded")
	}
	return openWithSystem(path)
}

func updateDownloadDirectory() (string, error) {
	home, err := os.UserHomeDir()
	if err == nil && strings.TrimSpace(home) != "" {
		return filepath.Join(home, "Downloads", "duckdb-report-updates"), nil
	}
	cacheDir, cacheErr := os.UserCacheDir()
	if cacheErr != nil {
		return "", fmt.Errorf("locate update download directory: %w", cacheErr)
	}
	return filepath.Join(cacheDir, "duckdb_report", "updates"), nil
}
