package share

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/database"
	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/alexwoo79/duckdb-report/internal/power"
	"github.com/alexwoo79/duckdb-report/internal/workspace"
)

const (
	defaultPort             = 41735
	queryTimeout            = 15 * time.Second
	artifactValidateTimeout = 30 * time.Second
	maxConcurrentSQL        = 4
	defaultShareName        = "未命名分享"
	maxShareNameRunes       = 80
)

func safeIDPattern(value string) bool {
	if value == "" || len(value) > 80 {
		return false
	}
	for _, character := range value {
		if (character >= 'a' && character <= 'z') ||
			(character >= 'A' && character <= 'Z') ||
			(character >= '0' && character <= '9') ||
			character == '-' || character == '_' || character == '.' {
			continue
		}
		return false
	}
	return true
}

// Manager coordinates persisted share definitions, isolated data snapshots,
// recipient access links, and the embedded read-only HTTP server. It is safe
// for concurrent use. If workspace or state initialization fails, the error is
// retained and returned by methods that require the manager to be ready.
type Manager struct {
	mu                    sync.Mutex
	snapshotMu            sync.Mutex
	dataMu                sync.RWMutex
	exportTicketMu        sync.Mutex
	queryResultMu         sync.Mutex
	powerMu               sync.Mutex
	store                 *workspace.Store
	database              *database.Service
	shareRoot             string
	statePath             string
	dataRoot              string
	settings              serviceSettings
	shares                map[string]*persistedShare
	initErr               error
	running               bool
	bindIP                string
	port                  int
	startedAt             string
	lastError             string
	secret                []byte
	tokenKey              []byte
	server                *http.Server
	listener              net.Listener
	serveDone             chan struct{}
	stopCh                chan struct{}
	querySlots            chan struct{}
	limiter               *rateLimiter
	passwordLimiter       *rateLimiter
	exportTickets         map[string]exportTicket
	queryResults          map[string]*sharedQueryResult
	interfacesFn          func() []model.ShareInterface
	stateListener         func(model.ShareState)
	powerAssertion        power.Assertion
	powerActive           bool
	powerError            string
	autoResumeWake        chan struct{}
	autoResumeCancel      context.CancelFunc
	autoResumeDone        chan struct{}
	autoResumeStarted     bool
	interfacePollInterval time.Duration
	autoResumeInterval    time.Duration
}

// New creates a share Manager backed by store and database and loads persisted
// share state and recipient-token encryption material from the workspace. A nil
// store or initialization failure is retained and reported by later operations
// instead of panicking.
func New(store *workspace.Store, database *database.Service) *Manager {
	manager := &Manager{
		store:                 store,
		database:              database,
		shares:                make(map[string]*persistedShare),
		exportTickets:         make(map[string]exportTicket),
		queryResults:          make(map[string]*sharedQueryResult),
		settings:              serviceSettings{Port: defaultPort, KeepAwake: true},
		querySlots:            make(chan struct{}, maxConcurrentSQL),
		limiter:               newRateLimiter(),
		passwordLimiter:       newRateLimiterWithLimit(passwordRateLimit),
		interfacesFn:          discoverLANInterfaces,
		autoResumeWake:        make(chan struct{}, 1),
		interfacePollInterval: 5 * time.Second,
		autoResumeInterval:    2 * time.Second,
	}
	if store == nil {
		manager.initErr = errors.New("工作区尚未就绪")
		return manager
	}
	manager.shareRoot = filepath.Join(store.Root, "shares")
	if err := manager.loadOrCreateTokenKey(); err != nil {
		manager.initErr = err
	} else if err := manager.loadStateLocked(); err != nil {
		manager.initErr = err
	} else if err := os.RemoveAll(filepath.Join(manager.dataRoot, queryResultDirectory)); err != nil {
		manager.initErr = fmt.Errorf("清理过期查询结果: %w", err)
	}
	return manager
}

// SetStateListener replaces the callback invoked when Manager publishes a state
// update, such as after Start, Stop, SaveShare, RefreshShareData, DeleteShare,
// DeleteRecipient, DeleteInactiveRecipients, RestoreRecipient, or
// SetShareEnabled. The callback runs synchronously outside the manager mutex;
// passing nil removes it.
func (m *Manager) SetStateListener(listener func(model.ShareState)) {
	m.mu.Lock()
	m.stateListener = listener
	m.mu.Unlock()
}

// State returns a snapshot of the service status, bound address and port,
// available interfaces, recent error, and configured shares.
func (m *Manager) State() model.ShareState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stateLocked()
}

func (m *Manager) stateLocked() model.ShareState {
	interfaces := []model.ShareInterface{}
	if m.interfacesFn != nil {
		interfaces = m.interfacesFn()
	}
	shares := make([]model.Share, 0, len(m.shares))
	for _, record := range m.shares {
		shares = append(shares, m.shareViewLocked(record))
	}
	sort.SliceStable(shares, func(i, j int) bool {
		if shares[i].UpdatedAt != shares[j].UpdatedAt {
			return shares[i].UpdatedAt > shares[j].UpdatedAt
		}
		return shares[i].Name < shares[j].Name
	})
	state := model.ShareState{
		Running:          m.running,
		DesiredRunning:   m.settings.DesiredRunning,
		KeepAwake:        m.settings.KeepAwake,
		SleepPrevented:   m.powerActive,
		PowerError:       m.powerError,
		BindIP:           m.bindIP,
		Port:             m.settings.Port,
		InterfaceAddress: m.settings.InterfaceAddress,
		StartedAt:        m.startedAt,
		LastError:        m.lastError,
		QueryTimeoutSecs: int(queryTimeout.Seconds()),
		Interfaces:       interfaces,
		Shares:           shares,
	}
	if m.running {
		state.Port = m.port
		state.BaseURL = "http://" + net.JoinHostPort(m.bindIP, strconv.Itoa(m.port))
	}
	if m.initErr != nil {
		state.LastError = m.initErr.Error()
	}
	return state
}

func (m *Manager) emitState() {
	m.mu.Lock()
	listener := m.stateListener
	if listener == nil {
		m.mu.Unlock()
		return
	}
	state := m.stateLocked()
	m.mu.Unlock()
	listener(state)
}

// Start binds the sharing server to a currently available LAN interface and
// begins serving read-only content. A zero port uses the default 41735, and
// explicit ports must be between 1024 and 65535. Start rejects an already
// running service, persists the selected bind settings, and monitors the
// interface so the server stops if the address disappears.
func (m *Manager) Start(ctx context.Context, request model.ShareServiceStartRequest) (model.ShareState, error) {
	m.snapshotMu.Lock()
	snapshotLocked := true
	defer func() {
		if snapshotLocked {
			m.snapshotMu.Unlock()
		}
	}()

	m.mu.Lock()
	if m.initErr != nil {
		err := m.initErr
		m.mu.Unlock()
		return model.ShareState{}, err
	}
	if m.running {
		m.mu.Unlock()
		return model.ShareState{}, errors.New("局域网分享服务已经启动")
	}
	m.mu.Unlock()

	validationCtx, cancelValidation := context.WithTimeout(
		ctx,
		artifactValidateTimeout,
	)
	if err := m.validateEnabledShareArtifacts(validationCtx); err != nil {
		cancelValidation()
		return model.ShareState{}, err
	}
	cancelValidation()

	m.mu.Lock()
	if m.initErr != nil {
		err := m.initErr
		m.mu.Unlock()
		return model.ShareState{}, err
	}
	if m.running {
		m.mu.Unlock()
		return model.ShareState{}, errors.New("局域网分享服务已经启动")
	}
	address := strings.TrimSpace(request.InterfaceAddress)
	interfaces := m.interfacesFn()
	var selectedInterface model.ShareInterface
	validAddress := false
	for _, candidate := range interfaces {
		if candidate.Address == address {
			selectedInterface = candidate
			validAddress = true
			break
		}
	}
	if !validAddress {
		m.mu.Unlock()
		return model.ShareState{}, errors.New("请选择当前可用的局域网网卡地址")
	}
	port := request.Port
	if port == 0 {
		port = defaultPort
	}
	if port < 1024 || port > 65535 {
		m.mu.Unlock()
		return model.ShareState{}, errors.New("端口必须在 1024 到 65535 之间")
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		m.mu.Unlock()
		return model.ShareState{}, fmt.Errorf("初始化分享会话密钥: %w", err)
	}
	listener, err := net.Listen("tcp4", net.JoinHostPort(address, strconv.Itoa(port)))
	if err != nil {
		m.lastError = fmt.Sprintf("无法监听 %s:%d：%v", address, port, err)
		m.mu.Unlock()
		return model.ShareState{}, fmt.Errorf("启动局域网分享服务: %w", err)
	}
	actualPort := listener.Addr().(*net.TCPAddr).Port
	server := &http.Server{
		Handler:           m.router(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	serveDone := make(chan struct{})
	stopCh := make(chan struct{})
	previousSettings := m.settings
	m.running = true
	m.bindIP = address
	m.port = actualPort
	m.startedAt = time.Now().UTC().Format(time.RFC3339)
	m.lastError = ""
	m.secret = secret
	m.server = server
	m.listener = listener
	m.serveDone = serveDone
	m.stopCh = stopCh
	m.settings = serviceSettings{
		InterfaceAddress: address,
		InterfaceName:    selectedInterface.Name,
		Port:             actualPort,
		DesiredRunning:   true,
		KeepAwake:        previousSettings.KeepAwake,
	}
	if err := m.persistLocked(); err != nil {
		m.running = false
		m.settings = previousSettings
		m.server = nil
		m.listener = nil
		m.secret = nil
		m.lastError = err.Error()
		_ = listener.Close()
		m.mu.Unlock()
		return model.ShareState{}, err
	}
	m.mu.Unlock()
	m.snapshotMu.Unlock()
	snapshotLocked = false

	go func() {
		err := server.Serve(listener)
		close(serveDone)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			reason := fmt.Sprintf("分享服务异常停止：%v", err)
			if stopErr := m.stop(ctx, reason, false); stopErr != nil {
				m.mu.Lock()
				m.lastError = fmt.Sprintf("%s；清理失败：%v", reason, stopErr)
				m.mu.Unlock()
				m.emitState()
			}
			m.signalAutoResume()
		}
	}()
	go m.monitorInterface(address, stopCh)
	m.syncPowerAssertion()
	m.emitState()
	return m.State(), nil
}

// Stop gracefully shuts down the sharing server, waiting for active requests
// until ctx is done. It is a no-op when the service is already stopped and
// returns the shutdown error if the listener does not stop cleanly.
func (m *Manager) Stop(ctx context.Context) error {
	err := m.stop(ctx, "", true)
	m.signalAutoResume()
	return err
}

// Close stops the sharing server using a background shutdown timeout of three
// seconds, releases any sleep assertion, and stops automatic recovery while
// preserving the desired running state for the next application launch.
func (m *Manager) Close() {
	m.mu.Lock()
	cancel := m.autoResumeCancel
	done := m.autoResumeDone
	m.autoResumeCancel = nil
	m.autoResumeDone = nil
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := m.stop(ctx, "", false); err != nil {
		slog.Error("close share service", "error", err)
	}
}

func (m *Manager) stop(ctx context.Context, reason string, clearDesired bool) error {
	m.mu.Lock()
	var persistErr error
	if clearDesired && m.settings.DesiredRunning {
		m.settings.DesiredRunning = false
		if err := m.persistLocked(); err != nil {
			persistErr = fmt.Errorf("clear desired share service state: %w", err)
		}
	}
	server := m.server
	stopCh := m.stopCh
	serveDone := m.serveDone
	if !m.running && server == nil {
		if reason != "" {
			m.lastError = reason
		}
		m.mu.Unlock()
		m.syncPowerAssertion()
		m.emitState()
		return persistErr
	}
	m.running = false
	m.bindIP = ""
	m.port = 0
	m.startedAt = ""
	m.lastError = reason
	m.secret = nil
	m.server = nil
	m.listener = nil
	m.serveDone = nil
	m.stopCh = nil
	if stopCh != nil {
		close(stopCh)
	}
	m.mu.Unlock()

	var shutdownErr error
	if server != nil {
		shutdownErr = server.Shutdown(ctx)
		if shutdownErr != nil {
			if closeErr := server.Close(); closeErr != nil {
				shutdownErr = errors.Join(shutdownErr, closeErr)
			}
		}
	}
	if serveDone != nil {
		select {
		case <-serveDone:
		case <-ctx.Done():
		}
	}
	m.syncPowerAssertion()
	m.emitState()
	return errors.Join(persistErr, shutdownErr)
}

func (m *Manager) monitorInterface(address string, stopCh <-chan struct{}) {
	interval := m.interfacePollInterval
	if interval <= 0 {
		interval = 5 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
			available := false
			for _, candidate := range m.interfacesFn() {
				if candidate.Address == address {
					available = true
					break
				}
			}
			if !available {
				m.mu.Lock()
				stillRunning := m.running && m.bindIP == address
				m.mu.Unlock()
				if !stillRunning {
					return
				}
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				stopErr := m.stop(ctx, waitingForNetworkMessage, false)
				cancel()
				if stopErr != nil {
					m.mu.Lock()
					m.lastError = fmt.Sprintf("%s；清理失败：%v", waitingForNetworkMessage, stopErr)
					m.mu.Unlock()
					m.emitState()
				}
				m.signalAutoResume()
				return
			}
		}
	}
}

// SaveShare creates or updates a share. A share must include a rendered report
// run, at least one dataset, or at least one saved query. When data is selected,
// SaveShare snapshots the active workspace database and materializes an
// isolated copy for the share. Setting PasswordEnabled to false removes any
// password; enabling it with an empty password preserves an existing password,
// while a non-empty value replaces the stored hash. An empty ID creates a new
// share.
func (m *Manager) SaveShare(ctx context.Context, request model.SaveShareRequest) (model.Share, error) {
	m.snapshotMu.Lock()
	snapshotLocked := true
	defer func() {
		if snapshotLocked {
			m.snapshotMu.Unlock()
		}
	}()

	m.mu.Lock()
	if m.initErr != nil {
		err := m.initErr
		m.mu.Unlock()
		return model.Share{}, err
	}
	name := strings.TrimSpace(request.Name)
	if name == "" {
		name = defaultShareName
	}
	if len([]rune(name)) > maxShareNameRunes {
		m.mu.Unlock()
		return model.Share{}, fmt.Errorf("分享名称不能超过 %d 个字符", maxShareNameRunes)
	}
	runID := strings.TrimSpace(request.RunID)
	hasQueries := false
	for _, queryID := range request.QueryIDs {
		if strings.TrimSpace(queryID) != "" {
			hasQueries = true
			break
		}
	}
	if runID == "" && len(request.Datasets) == 0 && !hasQueries {
		m.mu.Unlock()
		return model.Share{}, errors.New("请选择报告、查询页面或至少一个数据表")
	}
	id := strings.TrimSpace(request.ID)
	creating := id == ""
	existingPasswordHash := ""
	if id == "" {
		var err error
		id, err = newIdentifier("shr_")
		if err != nil {
			m.mu.Unlock()
			return model.Share{}, err
		}
	} else {
		existing, ok := m.shares[id]
		if !ok {
			m.mu.Unlock()
			return model.Share{}, errors.New("分享不存在")
		}
		existingPasswordHash = existing.PasswordHash
	}
	store := m.store
	database := m.database
	m.mu.Unlock()

	passwordHash, passwordChanged, err := resolveSharePassword(
		request.PasswordEnabled,
		request.Password,
		existingPasswordHash,
	)
	if err != nil {
		return model.Share{}, err
	}
	nextPasswordRevision := ""
	if creating || passwordChanged {
		nextPasswordRevision, err = newIdentifier("pwr_")
		if err != nil {
			return model.Share{}, err
		}
	}
	selectedQueries, err := m.loadSelectedShareQueries(store, request.QueryIDs)
	if err != nil {
		return model.Share{}, err
	}

	var reportFile string
	var reportRenderedAt string
	if runID != "" {
		runDir, err := store.RunDir(runID)
		if err != nil {
			return model.Share{}, err
		}
		reportFile, err = reportFileInRun(runDir)
		if err != nil {
			return model.Share{}, err
		}
		reportRenderedAt = fileModifiedAt(filepath.Join(runDir, reportFile))
	}
	if (len(request.Datasets) > 0 || len(selectedQueries) > 0) && database == nil {
		return model.Share{}, errors.New("DuckDB 服务不可用")
	}

	datasets := []model.ShareDataset{}
	sourceSnapshots := []persistedShareSource{}
	targetDir := m.shareDataDir(id)
	needsSnapshot := len(request.Datasets) > 0 || len(selectedQueries) > 0
	if needsSnapshot {
		stage, err := stageShareData(
			ctx,
			targetDir,
			database,
			request.Datasets,
			len(selectedQueries) > 0,
		)
		if err != nil {
			return model.Share{}, fmt.Errorf("创建分享数据: %w", err)
		}
		defer stage.cleanup()
		if len(selectedQueries) > 0 {
			selectedQueries, err = resolveStagedShareQueryOptions(
				ctx,
				stage,
				selectedQueries,
			)
			if err != nil {
				return model.Share{}, fmt.Errorf("解析分享查询下拉选项: %w", err)
			}
		}
		m.dataMu.Lock()
		if err := commitStagedShareData(stage, targetDir); err != nil {
			m.dataMu.Unlock()
			return model.Share{}, err
		}
		m.dataMu.Unlock()
		datasets = stage.datasets
		sourceSnapshots = stage.sourceSnapshots
	} else {
		m.dataMu.Lock()
		err := commitStagedShareData(stagedShareData{}, targetDir)
		m.dataMu.Unlock()
		if err != nil {
			return model.Share{}, err
		}
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	m.mu.Lock()
	record, exists := m.shares[id]
	if !creating && !exists {
		m.mu.Unlock()
		return model.Share{}, errors.New("分享不存在")
	}
	var previous persistedShare
	if exists {
		previous = *record
		previous.Datasets = append([]model.ShareDataset{}, record.Datasets...)
		previous.Queries = append([]persistedShareQuery{}, record.Queries...)
		previous.SourceSnapshots = append(
			[]persistedShareSource{},
			record.SourceSnapshots...,
		)
		previous.Grants = append([]persistedGrant{}, record.Grants...)
	}
	if !exists {
		record = &persistedShare{
			ID:               id,
			PasswordRevision: nextPasswordRevision,
			CreatedAt:        now,
			Grants:           []persistedGrant{},
		}
	} else if passwordChanged {
		record.PasswordRevision = nextPasswordRevision
	}
	record.Name = name
	record.RunID = runID
	record.ReportFile = reportFile
	record.ReportRenderedAt = reportRenderedAt
	record.PasswordHash = passwordHash
	record.Datasets = datasets
	record.Queries = selectedQueries
	record.SourceSnapshots = sourceSnapshots
	record.UpdatedAt = now
	record.DataUpdatedAt = now
	m.shares[id] = record
	if err := m.persistLocked(); err != nil {
		if exists {
			m.shares[id] = &previous
		} else {
			delete(m.shares, id)
		}
		m.mu.Unlock()
		return model.Share{}, err
	}
	view := m.shareViewLocked(record)
	m.mu.Unlock()
	m.snapshotMu.Unlock()
	snapshotLocked = false
	m.emitState()
	return view, nil
}

// RefreshShareData snapshots the active workspace database and rebuilds the
// share's selected datasets and query snapshot, preserving the share's report,
// name, password, and recipient records. The updated share is returned.
func (m *Manager) RefreshShareData(ctx context.Context, id string) (model.Share, error) {
	if err := m.refreshShare(ctx, strings.TrimSpace(id)); err != nil {
		return model.Share{}, err
	}
	m.emitState()
	m.mu.Lock()
	defer m.mu.Unlock()
	record, ok := m.shares[id]
	if !ok {
		return model.Share{}, errors.New("分享不存在")
	}
	return m.shareViewLocked(record), nil
}

// DeleteShare removes a share definition and deletes its generated snapshot
// data. It returns an error when the share does not exist.
func (m *Manager) DeleteShare(id string) error {
	id = strings.TrimSpace(id)
	m.snapshotMu.Lock()
	snapshotLocked := true
	defer func() {
		if snapshotLocked {
			m.snapshotMu.Unlock()
		}
	}()
	m.dataMu.Lock()
	dataLocked := true
	defer func() {
		if dataLocked {
			m.dataMu.Unlock()
		}
	}()
	m.mu.Lock()
	record, ok := m.shares[id]
	if !ok {
		m.mu.Unlock()
		return errors.New("分享不存在")
	}
	delete(m.shares, id)
	if err := m.persistLocked(); err != nil {
		m.shares[id] = record
		m.mu.Unlock()
		return err
	}
	dataDir := m.shareDataDir(id)
	m.mu.Unlock()
	if err := os.RemoveAll(dataDir); err != nil {
		m.dataMu.Unlock()
		dataLocked = false
		m.snapshotMu.Unlock()
		snapshotLocked = false
		m.emitState()
		return fmt.Errorf("删除分享数据: %w", err)
	}
	m.dataMu.Unlock()
	dataLocked = false
	m.snapshotMu.Unlock()
	snapshotLocked = false
	m.emitState()
	return nil
}

// AddRecipient creates a personal access link for a share and returns its URL
// and restrictions. The sharing service must be running. Names are limited to
// 60 characters, ExpiresAt must be an RFC3339 timestamp more than one minute in
// the future, and AllowedCIDRs must contain valid network ranges.
func (m *Manager) AddRecipient(request model.AddShareRecipientRequest) (model.ShareRecipientLink, error) {
	name := strings.TrimSpace(request.Name)
	if name == "" {
		return model.ShareRecipientLink{}, errors.New("请输入接收人名称")
	}
	if len([]rune(name)) > 60 {
		return model.ShareRecipientLink{}, errors.New("接收人名称不能超过 60 个字符")
	}
	expiresAt := strings.TrimSpace(request.ExpiresAt)
	if expiresAt != "" {
		parsed, err := time.Parse(time.RFC3339, expiresAt)
		if err != nil {
			return model.ShareRecipientLink{}, errors.New("访问有效期格式无效")
		}
		if !parsed.After(time.Now().UTC().Add(time.Minute)) {
			return model.ShareRecipientLink{}, errors.New("访问有效期必须晚于当前时间")
		}
		expiresAt = parsed.UTC().Format(time.RFC3339)
	}
	allowed, err := parseAllowedCIDRs(request.AllowedCIDRs)
	if err != nil {
		return model.ShareRecipientLink{}, err
	}
	token, err := newToken()
	if err != nil {
		return model.ShareRecipientLink{}, err
	}
	sealedToken, err := sealToken(m.tokenKey, token)
	if err != nil {
		return model.ShareRecipientLink{}, err
	}
	recipientID, err := newIdentifier("rcp_")
	if err != nil {
		return model.ShareRecipientLink{}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.running {
		return model.ShareRecipientLink{}, errors.New("请先启动局域网分享服务，再生成接收人链接")
	}
	record, ok := m.shares[strings.TrimSpace(request.ShareID)]
	if !ok {
		return model.ShareRecipientLink{}, errors.New("分享不存在")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	grant := persistedGrant{
		ID:           recipientID,
		Name:         name,
		TokenHash:    tokenHash(token),
		TokenSealed:  sealedToken,
		CreatedAt:    now,
		ExpiresAt:    expiresAt,
		AllowedCIDRs: allowed,
	}
	record.Grants = append(record.Grants, grant)
	if err := m.persistLocked(); err != nil {
		record.Grants = record.Grants[:len(record.Grants)-1]
		return model.ShareRecipientLink{}, err
	}
	baseURL := "http://" + net.JoinHostPort(m.bindIP, strconv.Itoa(m.port))
	return publicRecipientLink(baseURL, record.ID, recipientID, name, token, expiresAt, allowed), nil
}

// GetRecipientLink returns the personal access URL for a recipient, using the
// live bind address when running or the last configured interface and port
// otherwise. It returns an error for missing, revoked, expired, or unrecoverable
// links.
func (m *Manager) GetRecipientLink(shareID, recipientID string) (model.ShareRecipientLink, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	record, ok := m.shares[strings.TrimSpace(shareID)]
	if !ok {
		return model.ShareRecipientLink{}, errors.New("分享不存在")
	}
	for _, grant := range record.Grants {
		if grant.ID != strings.TrimSpace(recipientID) {
			continue
		}
		switch grantStatus(grant, time.Now()) {
		case "revoked":
			return model.ShareRecipientLink{}, errors.New("该接收人链接已停止")
		case "expired":
			return model.ShareRecipientLink{}, errors.New("该接收人链接已过期")
		}
		if strings.TrimSpace(grant.TokenSealed) == "" {
			return model.ShareRecipientLink{}, errors.New("该链接由旧版本生成，无法恢复；请停止后重新生成")
		}
		token, err := openToken(m.tokenKey, grant.TokenSealed)
		if err != nil {
			return model.ShareRecipientLink{}, errors.New("本机保存的分享链接密钥不匹配，请重新生成链接")
		}
		address := m.bindIP
		port := m.port
		if !m.running {
			address = m.settings.InterfaceAddress
			port = m.settings.Port
		}
		if address == "" || port == 0 {
			return model.ShareRecipientLink{}, errors.New("尚未配置局域网地址，请先启动一次分享服务")
		}
		baseURL := "http://" + net.JoinHostPort(address, strconv.Itoa(port))
		return publicRecipientLink(
			baseURL,
			record.ID,
			grant.ID,
			grant.Name,
			token,
			grant.ExpiresAt,
			grant.AllowedCIDRs,
		), nil
	}
	return model.ShareRecipientLink{}, errors.New("接收人链接不存在")
}

// RotateRecipientToken replaces an active recipient's access token and returns
// the new personal URL. The previous URL stops working. Revoked, expired, or
// missing recipients return an error.
func (m *Manager) RotateRecipientToken(shareID, recipientID string) (model.ShareRecipientLink, error) {
	token, err := newToken()
	if err != nil {
		return model.ShareRecipientLink{}, err
	}
	sealedToken, err := sealToken(m.tokenKey, token)
	if err != nil {
		return model.ShareRecipientLink{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	record, ok := m.shares[strings.TrimSpace(shareID)]
	if !ok {
		return model.ShareRecipientLink{}, errors.New("分享不存在")
	}
	for index := range record.Grants {
		grant := &record.Grants[index]
		if grant.ID != strings.TrimSpace(recipientID) {
			continue
		}
		switch grantStatus(*grant, time.Now()) {
		case "revoked":
			return model.ShareRecipientLink{}, errors.New("该接收人链接已停止，请重新添加接收人")
		case "expired":
			return model.ShareRecipientLink{}, errors.New("该接收人链接已过期，请重新添加接收人")
		}
		address := m.bindIP
		port := m.port
		if !m.running {
			address = m.settings.InterfaceAddress
			port = m.settings.Port
		}
		if address == "" || port == 0 {
			return model.ShareRecipientLink{}, errors.New("尚未配置局域网地址，请先启动一次分享服务")
		}
		previousHash := grant.TokenHash
		previousSealed := grant.TokenSealed
		grant.TokenHash = tokenHash(token)
		grant.TokenSealed = sealedToken
		if err := m.persistLocked(); err != nil {
			grant.TokenHash = previousHash
			grant.TokenSealed = previousSealed
			return model.ShareRecipientLink{}, err
		}
		baseURL := "http://" + net.JoinHostPort(address, strconv.Itoa(port))
		return publicRecipientLink(
			baseURL,
			record.ID,
			grant.ID,
			grant.Name,
			token,
			grant.ExpiresAt,
			grant.AllowedCIDRs,
		), nil
	}
	return model.ShareRecipientLink{}, errors.New("接收人链接不存在")
}

// DeleteRecipient removes a revoked or expired recipient record. Active links
// must be revoked before deletion.
func (m *Manager) DeleteRecipient(shareID, recipientID string) error {
	shareID = strings.TrimSpace(shareID)
	recipientID = strings.TrimSpace(recipientID)
	m.mu.Lock()
	record, ok := m.shares[shareID]
	if !ok {
		m.mu.Unlock()
		return errors.New("分享不存在")
	}
	index := -1
	for candidate := range record.Grants {
		if record.Grants[candidate].ID == recipientID {
			index = candidate
			break
		}
	}
	if index < 0 {
		m.mu.Unlock()
		return errors.New("接收人链接不存在")
	}
	if grantStatus(record.Grants[index], time.Now()) == "active" {
		m.mu.Unlock()
		return errors.New("请先停止该链接，再删除记录")
	}
	previous := append([]persistedGrant{}, record.Grants...)
	record.Grants = append(record.Grants[:index], record.Grants[index+1:]...)
	if err := m.persistLocked(); err != nil {
		record.Grants = previous
		m.mu.Unlock()
		return err
	}
	m.mu.Unlock()
	m.emitState()
	return nil
}

// DeleteInactiveRecipients removes all revoked and expired recipients from a
// share and returns the number of records removed.
func (m *Manager) DeleteInactiveRecipients(shareID string) (int, error) {
	shareID = strings.TrimSpace(shareID)
	m.mu.Lock()
	record, ok := m.shares[shareID]
	if !ok {
		m.mu.Unlock()
		return 0, errors.New("分享不存在")
	}
	now := time.Now()
	kept := make([]persistedGrant, 0, len(record.Grants))
	removed := 0
	for _, grant := range record.Grants {
		if grantActive(grant, now) {
			kept = append(kept, grant)
		} else {
			removed++
		}
	}
	if removed == 0 {
		m.mu.Unlock()
		return 0, nil
	}
	previous := append([]persistedGrant{}, record.Grants...)
	record.Grants = kept
	if err := m.persistLocked(); err != nil {
		record.Grants = previous
		m.mu.Unlock()
		return 0, err
	}
	m.mu.Unlock()
	m.emitState()
	return removed, nil
}

// RestoreRecipient clears the revocation state of an unexpired recipient link.
// Restoring an active link is a no-op; expired or missing links return an
// error.
func (m *Manager) RestoreRecipient(shareID, recipientID string) error {
	shareID = strings.TrimSpace(shareID)
	recipientID = strings.TrimSpace(recipientID)
	m.mu.Lock()
	record, ok := m.shares[shareID]
	if !ok {
		m.mu.Unlock()
		return errors.New("分享不存在")
	}
	now := time.Now()
	for index := range record.Grants {
		grant := &record.Grants[index]
		if grant.ID != recipientID {
			continue
		}
		status := grantStatus(*grant, now)
		if status == "active" {
			m.mu.Unlock()
			return nil
		}
		if status == "expired" {
			m.mu.Unlock()
			return errors.New("该个人链接已过期，无法恢复；请删除后重新生成")
		}
		if expiresAt, ok := parseTimestamp(grant.ExpiresAt); ok && !now.Before(expiresAt) {
			m.mu.Unlock()
			return errors.New("该个人链接已过期，无法恢复；请删除后重新生成")
		}
		previousRevokedAt := grant.RevokedAt
		grant.RevokedAt = ""
		if err := m.persistLocked(); err != nil {
			grant.RevokedAt = previousRevokedAt
			m.mu.Unlock()
			return err
		}
		m.mu.Unlock()
		m.emitState()
		return nil
	}
	m.mu.Unlock()
	return errors.New("接收人链接不存在")
}

// SetShareEnabled enables or disables access to a share without deleting its
// report, datasets, queries, or recipient records. Calling it with the current
// state is a no-op.
func (m *Manager) SetShareEnabled(shareID string, enabled bool) error {
	shareID = strings.TrimSpace(shareID)
	m.snapshotMu.Lock()
	snapshotLocked := true
	defer func() {
		if snapshotLocked {
			m.snapshotMu.Unlock()
		}
	}()

	m.mu.Lock()
	record, ok := m.shares[shareID]
	if !ok {
		m.mu.Unlock()
		return errors.New("分享不存在")
	}
	if record.Disabled == !enabled {
		m.mu.Unlock()
		return nil
	}
	copied := persistedShare{
		ID:              record.ID,
		Name:            record.Name,
		Datasets:        append([]model.ShareDataset{}, record.Datasets...),
		Queries:         append([]persistedShareQuery{}, record.Queries...),
		SourceSnapshots: append([]persistedShareSource{}, record.SourceSnapshots...),
	}
	m.mu.Unlock()

	if enabled {
		ctx, cancel := context.WithTimeout(
			context.Background(),
			artifactValidateTimeout,
		)
		err := m.validateShareArtifacts(ctx, &copied)
		cancel()
		if err != nil {
			return fmt.Errorf("无法启用分享“%s”：%w", copied.Name, err)
		}
	}

	m.mu.Lock()
	record, ok = m.shares[shareID]
	if !ok {
		m.mu.Unlock()
		return errors.New("分享不存在")
	}
	previousDisabled := record.Disabled
	previousUpdatedAt := record.UpdatedAt
	record.Disabled = !enabled
	record.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	if err := m.persistLocked(); err != nil {
		record.Disabled = previousDisabled
		record.UpdatedAt = previousUpdatedAt
		m.mu.Unlock()
		return err
	}
	m.mu.Unlock()
	m.snapshotMu.Unlock()
	snapshotLocked = false
	m.emitState()
	return nil
}

// RevokeRecipient revokes a recipient link without deleting its records. The
// operation is idempotent and returns an error only when the share or recipient
// does not exist or persistence fails.
func (m *Manager) RevokeRecipient(request model.RevokeShareRecipientRequest) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	record, ok := m.shares[strings.TrimSpace(request.ShareID)]
	if !ok {
		return errors.New("分享不存在")
	}
	for index := range record.Grants {
		if record.Grants[index].ID != request.RecipientID {
			continue
		}
		if strings.TrimSpace(record.Grants[index].RevokedAt) != "" {
			return nil
		}
		record.Grants[index].RevokedAt = time.Now().UTC().Format(time.RFC3339)
		if err := m.persistLocked(); err != nil {
			record.Grants[index].RevokedAt = ""
			return err
		}
		return nil
	}
	return errors.New("接收人链接不存在")
}

func (m *Manager) shareDataDir(shareID string) string {
	return filepath.Join(m.dataRoot, shareID)
}

func discoverLANInterfaces() []model.ShareInterface {
	interfaces, err := net.Interfaces()
	if err != nil {
		return []model.ShareInterface{}
	}
	result := []model.ShareInterface{}
	seen := make(map[string]struct{})
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addresses, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, address := range addresses {
			var ip net.IP
			switch value := address.(type) {
			case *net.IPNet:
				ip = value.IP
			case *net.IPAddr:
				ip = value.IP
			}
			ipv4 := ip.To4()
			if ipv4 == nil || !isPrivateIPv4(ipv4) {
				continue
			}
			text := ipv4.String()
			key := iface.Name + "\x00" + text
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			result = append(result, model.ShareInterface{
				Name:    iface.Name,
				Address: text,
				Label:   iface.Name + " · " + text,
			})
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Name != result[j].Name {
			return result[i].Name < result[j].Name
		}
		return result[i].Address < result[j].Address
	})
	return result
}

func isPrivateIPv4(ip net.IP) bool {
	ipv4 := ip.To4()
	if ipv4 == nil {
		return false
	}
	if ipv4[0] == 10 {
		return true
	}
	if ipv4[0] == 172 && ipv4[1] >= 16 && ipv4[1] <= 31 {
		return true
	}
	return ipv4[0] == 192 && ipv4[1] == 168
}
