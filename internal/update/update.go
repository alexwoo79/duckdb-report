// Package update checks GitHub Releases for newer DuckDB Report Studio
// packages and downloads release assets after SHA-256 verification.
//
// A Checker selects the package matching the current operating system and
// architecture, using either the host platform or the explicit Config values.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

const (
	defaultAPIBaseURL = "https://api.github.com"
	checksumAssetName = "checksums.txt"
	maxChecksumSize   = 2 << 20
	maxUpdateSize     = int64(1 << 30)
	maxReleaseNotes   = 50000
)

// Config configures a Checker. Zero values select the public GitHub API, the
// default HTTP client, the current host platform, and the package user agent.
type Config struct {
	// Repository is the GitHub "owner/name" repository queried for releases.
	Repository string
	// CurrentVersion is the running application version used for comparison.
	CurrentVersion string
	// APIBaseURL overrides the GitHub API endpoint, primarily for tests or proxies.
	APIBaseURL string
	// Client overrides the HTTP client used for API and download requests.
	Client *http.Client
	// GOOS overrides runtime.GOOS when selecting a release asset.
	GOOS string
	// GOARCH overrides runtime.GOARCH when selecting a release asset.
	GOARCH string
	// UserAgent is sent with GitHub API and asset requests.
	UserAgent string
}

const (
	// ProgressPreparing reports that download setup has begun.
	ProgressPreparing = "preparing"
	// ProgressDownloading reports bytes received from the release asset.
	ProgressDownloading = "downloading"
	// ProgressVerifying reports that the downloaded file is being checksummed.
	ProgressVerifying = "verifying"
	// ProgressComplete reports that the verified package is ready on disk.
	ProgressComplete = "complete"
)

// Progress describes the phase and byte counts of an update download.
type Progress struct {
	// Phase is one of the Progress* constants.
	Phase string
	// Downloaded is the number of bytes received so far.
	Downloaded int64
	// Total is the expected package size, or zero when it is unknown.
	Total int64
}

// Checker queries GitHub Releases and downloads update packages for one
// configured repository and target platform.
type Checker struct {
	repository     string
	currentVersion string
	apiBaseURL     string
	client         *http.Client
	goos           string
	goarch         string
	userAgent      string
}

// Release holds the selected release metadata and assets returned by Check.
// Its metadata is exposed through Info; the associated internal assets are used
// when downloading the selected update.
type Release struct {
	info      model.UpdateInfo
	asset     *githubAsset
	checksums *githubAsset
}

// Info returns the user-facing release metadata. It returns a zero UpdateInfo
// when called on a nil Release.
func (r *Release) Info() model.UpdateInfo {
	if r == nil {
		return model.UpdateInfo{}
	}
	return r.info
}

type githubRelease struct {
	TagName     string        `json:"tag_name"`
	Name        string        `json:"name"`
	HTMLURL     string        `json:"html_url"`
	PublishedAt string        `json:"published_at"`
	Body        string        `json:"body"`
	Draft       bool          `json:"draft"`
	Prerelease  bool          `json:"prerelease"`
	Assets      []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

type semanticVersion struct {
	major      int
	minor      int
	patch      int
	prerelease []string
}

// NewChecker creates an update Checker and fills empty Config fields with
// production defaults.
func NewChecker(config Config) *Checker {
	apiBaseURL := strings.TrimSpace(config.APIBaseURL)
	if apiBaseURL == "" {
		apiBaseURL = defaultAPIBaseURL
	}
	client := config.Client
	if client == nil {
		client = http.DefaultClient
	}
	goos := strings.TrimSpace(config.GOOS)
	if goos == "" {
		goos = goruntime.GOOS
	}
	goarch := strings.TrimSpace(config.GOARCH)
	if goarch == "" {
		goarch = goruntime.GOARCH
	}
	userAgent := strings.TrimSpace(config.UserAgent)
	if userAgent == "" {
		userAgent = "duckdb-report-update-checker"
	}
	return &Checker{
		repository:     strings.TrimSpace(config.Repository),
		currentVersion: strings.TrimSpace(config.CurrentVersion),
		apiBaseURL:     strings.TrimRight(apiBaseURL, "/"),
		client:         client,
		goos:           goos,
		goarch:         goarch,
		userAgent:      userAgent,
	}
}

// Check queries GitHub for the latest stable release and compares its semantic
// version with the configured current version. It selects assets for the
// configured platform and records whether an update is available.
//
// Check returns an error when the repository or versions are invalid, GitHub
// does not return a stable release, or the request fails.
func (c *Checker) Check(ctx context.Context) (*Release, error) {
	if c.repository == "" {
		return nil, errors.New("update repository is not configured")
	}
	endpoint := c.apiBaseURL + "/repos/" + c.repository + "/releases/latest"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("create github release request: %w", err)
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", c.userAgent)
	request.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	response, err := c.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("request github release: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(
			"request github release: HTTP %d %s",
			response.StatusCode,
			http.StatusText(response.StatusCode),
		)
	}

	var payload githubRelease
	decoder := json.NewDecoder(io.LimitReader(response.Body, 2<<20))
	if err := decoder.Decode(&payload); err != nil {
		return nil, fmt.Errorf("decode github release: %w", err)
	}
	if payload.Draft || payload.Prerelease {
		return nil, errors.New("github did not return a stable release")
	}
	latest, err := parseSemanticVersion(payload.TagName)
	if err != nil {
		return nil, fmt.Errorf("parse latest release version %q: %w", payload.TagName, err)
	}
	current, err := parseSemanticVersion(c.currentVersion)
	if err != nil {
		return nil, fmt.Errorf("parse current application version %q: %w", c.currentVersion, err)
	}

	targetAsset := selectTargetAsset(payload.Assets, c.goos, c.goarch)
	checksums := findAsset(payload.Assets, checksumAssetName)
	notes := payload.Body
	if len(notes) > maxReleaseNotes {
		notes = notes[:maxReleaseNotes]
	}
	release := &Release{
		info: model.UpdateInfo{
			CurrentVersion: versionString(current),
			LatestVersion:  versionString(latest),
			Available:      compareVersions(latest, current) > 0,
			ReleaseName:    fallback(payload.Name, payload.TagName),
			ReleaseURL:     payload.HTMLURL,
			PublishedAt:    payload.PublishedAt,
			ReleaseNotes:   notes,
		},
		asset:     targetAsset,
		checksums: checksums,
	}
	if targetAsset != nil {
		release.info.AssetName = targetAsset.Name
		release.info.AssetSize = targetAsset.Size
	}
	return release, nil
}

// Download downloads the platform package from a checked release into
// destinationDir without progress callbacks.
func (c *Checker) Download(
	ctx context.Context,
	release *Release,
	destinationDir string,
) (model.UpdateDownload, error) {
	return c.DownloadWithProgress(ctx, release, destinationDir, nil)
}

// DownloadWithProgress downloads, checksum-verifies, and stores the platform
// package from a checked release in destinationDir.
//
// The optional progress callback runs synchronously as the download advances.
// The temporary download is removed on failure, and an existing destination
// file is only replaced after the SHA-256 checksum matches checksums.txt.
// DownloadWithProgress returns an error when the release has no matching asset
// or checksum, exceeds the size limit, or fails verification.
func (c *Checker) DownloadWithProgress(
	ctx context.Context,
	release *Release,
	destinationDir string,
	progress func(Progress),
) (model.UpdateDownload, error) {
	if release == nil {
		return model.UpdateDownload{}, errors.New("check for updates before downloading")
	}
	if release.asset == nil {
		return model.UpdateDownload{}, fmt.Errorf(
			"release %s has no package for %s/%s",
			release.info.LatestVersion,
			c.goos,
			c.goarch,
		)
	}
	if release.checksums == nil {
		return model.UpdateDownload{}, errors.New("release checksums are not available")
	}
	destinationDir = strings.TrimSpace(destinationDir)
	if destinationDir == "" {
		return model.UpdateDownload{}, errors.New("update download directory is empty")
	}
	if err := os.MkdirAll(destinationDir, 0o755); err != nil {
		return model.UpdateDownload{}, fmt.Errorf("create update download directory: %w", err)
	}
	reportProgress(progress, Progress{
		Phase: ProgressPreparing,
		Total: release.info.AssetSize,
	})

	assetName := filepath.Base(release.asset.Name)
	if assetName != release.asset.Name {
		return model.UpdateDownload{}, fmt.Errorf("invalid update asset name %q", release.asset.Name)
	}
	expectedChecksum, err := c.readChecksum(ctx, release.checksums, assetName)
	if err != nil {
		return model.UpdateDownload{}, err
	}

	destination := filepath.Join(destinationDir, assetName)
	temporary := filepath.Join(
		destinationDir,
		"."+assetName+".part-"+time.Now().Format("20060102150405.000000000"),
	)
	defer os.Remove(temporary)

	written, err := c.downloadFile(
		ctx,
		release.asset.BrowserDownloadURL,
		temporary,
		maxUpdateSize,
		release.info.AssetSize,
		func(downloaded, total int64) {
			reportProgress(progress, Progress{
				Phase:      ProgressDownloading,
				Downloaded: downloaded,
				Total:      total,
			})
		},
	)
	if err != nil {
		return model.UpdateDownload{}, fmt.Errorf("download update package: %w", err)
	}
	reportProgress(progress, Progress{
		Phase:      ProgressVerifying,
		Downloaded: written,
		Total:      written,
	})
	actualChecksum, err := fileSHA256(temporary)
	if err != nil {
		return model.UpdateDownload{}, err
	}
	if !strings.EqualFold(actualChecksum, expectedChecksum) {
		return model.UpdateDownload{}, fmt.Errorf(
			"verify update package: checksum mismatch for %q",
			assetName,
		)
	}
	if err := os.Remove(destination); err != nil && !errors.Is(err, os.ErrNotExist) {
		return model.UpdateDownload{}, fmt.Errorf("replace existing update package: %w", err)
	}
	if err := os.Rename(temporary, destination); err != nil {
		return model.UpdateDownload{}, fmt.Errorf("store update package: %w", err)
	}
	reportProgress(progress, Progress{
		Phase:      ProgressComplete,
		Downloaded: written,
		Total:      written,
	})
	return model.UpdateDownload{
		Name: assetName,
		Path: destination,
		Size: written,
	}, nil
}

func reportProgress(progress func(Progress), value Progress) {
	if progress != nil {
		progress(value)
	}
}

func (c *Checker) readChecksum(
	ctx context.Context,
	asset *githubAsset,
	targetName string,
) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.BrowserDownloadURL, nil)
	if err != nil {
		return "", fmt.Errorf("create checksum request: %w", err)
	}
	request.Header.Set("User-Agent", c.userAgent)
	response, err := c.client.Do(request)
	if err != nil {
		return "", fmt.Errorf("download release checksums: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf(
			"download release checksums: HTTP %d %s",
			response.StatusCode,
			http.StatusText(response.StatusCode),
		)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxChecksumSize+1))
	if err != nil {
		return "", fmt.Errorf("read release checksums: %w", err)
	}
	if len(body) > maxChecksumSize {
		return "", errors.New("release checksums are too large")
	}
	for _, line := range strings.Split(string(body), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || strings.TrimPrefix(fields[1], "*") != targetName {
			continue
		}
		decoded, err := hex.DecodeString(fields[0])
		if err != nil || len(decoded) != sha256.Size {
			return "", fmt.Errorf("invalid checksum for %q", targetName)
		}
		return fields[0], nil
	}
	return "", fmt.Errorf("checksum for %q was not found", targetName)
}

func (c *Checker) downloadFile(
	ctx context.Context,
	url string,
	destination string,
	maxSize int64,
	sizeHint int64,
	progress func(downloaded, total int64),
) (int64, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, fmt.Errorf("create download request: %w", err)
	}
	request.Header.Set("User-Agent", c.userAgent)
	response, err := c.client.Do(request)
	if err != nil {
		return 0, fmt.Errorf("request update package: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return 0, fmt.Errorf(
			"request update package: HTTP %d %s",
			response.StatusCode,
			http.StatusText(response.StatusCode),
		)
	}

	total := response.ContentLength
	if total <= 0 {
		total = sizeHint
	}
	if total > maxSize {
		return 0, errors.New("update package exceeds the size limit")
	}
	if progress != nil {
		progress(0, total)
	}

	file, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return 0, fmt.Errorf("create downloaded update: %w", err)
	}
	reader := io.Reader(response.Body)
	if progress != nil {
		reader = &downloadProgressReader{
			reader:     reader,
			total:      total,
			onProgress: progress,
		}
	}
	written, copyErr := io.Copy(file, io.LimitReader(reader, maxSize+1))
	closeErr := file.Close()
	if copyErr != nil {
		return 0, fmt.Errorf("write downloaded update: %w", copyErr)
	}
	if closeErr != nil {
		return 0, fmt.Errorf("close downloaded update: %w", closeErr)
	}
	if written > maxSize {
		return 0, errors.New("update package exceeds the size limit")
	}
	if progress != nil {
		progress(written, total)
	}
	return written, nil
}

type downloadProgressReader struct {
	reader     io.Reader
	downloaded int64
	total      int64
	lastEmit   time.Time
	onProgress func(downloaded, total int64)
}

func (r *downloadProgressReader) Read(buffer []byte) (int, error) {
	count, err := r.reader.Read(buffer)
	if count > 0 {
		r.downloaded += int64(count)
		if r.lastEmit.IsZero() || time.Since(r.lastEmit) >= 100*time.Millisecond || err == io.EOF {
			r.onProgress(r.downloaded, r.total)
			r.lastEmit = time.Now()
		}
	}
	return count, err
}

func fileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open downloaded update: %w", err)
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", fmt.Errorf("hash downloaded update: %w", err)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func selectTargetAsset(assets []githubAsset, goos, goarch string) *githubAsset {
	var suffix string
	switch goos {
	case "darwin":
		suffix = "-macos-universal.zip"
	case "windows":
		if goarch == "amd64" {
			if installer := selectAssetBySuffix(assets, "-windows-amd64-setup.exe"); installer != nil {
				return installer
			}
			suffix = "-windows-amd64.zip"
		}
	case "linux":
		if goarch == "amd64" {
			suffix = "-linux-amd64.zip"
		}
	}
	if suffix == "" {
		return nil
	}
	return selectAssetBySuffix(assets, suffix)
}

func selectAssetBySuffix(assets []githubAsset, suffix string) *githubAsset {
	for index := range assets {
		if strings.HasSuffix(strings.ToLower(assets[index].Name), suffix) {
			return &assets[index]
		}
	}
	return nil
}

func findAsset(assets []githubAsset, name string) *githubAsset {
	for index := range assets {
		if strings.EqualFold(assets[index].Name, name) {
			return &assets[index]
		}
	}
	return nil
}

func parseSemanticVersion(value string) (semanticVersion, error) {
	normalized := strings.TrimSpace(value)
	normalized = strings.TrimPrefix(normalized, "v")
	if index := strings.IndexByte(normalized, '+'); index >= 0 {
		normalized = normalized[:index]
	}
	prerelease := []string{}
	if index := strings.IndexByte(normalized, '-'); index >= 0 {
		prerelease = strings.Split(normalized[index+1:], ".")
		normalized = normalized[:index]
	}
	parts := strings.Split(normalized, ".")
	if len(parts) != 3 {
		return semanticVersion{}, errors.New("version must contain major, minor and patch")
	}
	numbers := make([]int, len(parts))
	for index, part := range parts {
		number, err := strconv.Atoi(part)
		if err != nil || number < 0 {
			return semanticVersion{}, fmt.Errorf("invalid version component %q", part)
		}
		numbers[index] = number
	}
	return semanticVersion{
		major:      numbers[0],
		minor:      numbers[1],
		patch:      numbers[2],
		prerelease: prerelease,
	}, nil
}

func compareVersions(left, right semanticVersion) int {
	for _, pair := range [][2]int{
		{left.major, right.major},
		{left.minor, right.minor},
		{left.patch, right.patch},
	} {
		switch {
		case pair[0] > pair[1]:
			return 1
		case pair[0] < pair[1]:
			return -1
		}
	}
	switch {
	case len(left.prerelease) == 0 && len(right.prerelease) > 0:
		return 1
	case len(left.prerelease) > 0 && len(right.prerelease) == 0:
		return -1
	}
	for index := 0; index < len(left.prerelease) && index < len(right.prerelease); index++ {
		if left.prerelease[index] == right.prerelease[index] {
			continue
		}
		if left.prerelease[index] < right.prerelease[index] {
			return -1
		}
		return 1
	}
	switch {
	case len(left.prerelease) < len(right.prerelease):
		return -1
	case len(left.prerelease) > len(right.prerelease):
		return 1
	default:
		return 0
	}
}

func versionString(value semanticVersion) string {
	result := fmt.Sprintf("%d.%d.%d", value.major, value.minor, value.patch)
	if len(value.prerelease) > 0 {
		result += "-" + strings.Join(value.prerelease, ".")
	}
	return result
}

func fallback(value, defaultValue string) string {
	if strings.TrimSpace(value) == "" {
		return defaultValue
	}
	return value
}
