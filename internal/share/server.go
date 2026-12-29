package share

import (
	"context"
	"crypto/subtle"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/gin-gonic/gin"
)

//go:embed all:webdist
var webAssets embed.FS

const accessContextKey = "shareAccess"

type accessIdentity struct {
	ShareID string
	GrantID string
}

type sessionRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

const (
	sessionCodePasswordRequired = "password_required"
	sessionCodeInvalidPassword  = "invalid_password"
)

type shareMeta struct {
	Name          string               `json:"name"`
	ReportFile    string               `json:"reportFile"`
	DataUpdatedAt string               `json:"dataUpdatedAt"`
	Datasets      []model.ShareDataset `json:"datasets"`
	Queries       []model.ShareQuery   `json:"queries"`
}

func (m *Manager) router() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()
	engine.Use(gin.Recovery())
	engine.Use(func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Referrer-Policy", "no-referrer")
		c.Header("X-Frame-Options", "SAMEORIGIN")
		c.Next()
	})

	engine.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	engine.GET("/share-ui/*filepath", m.handleShareUIAsset)
	engine.GET("/s/:shareId", m.handleSharePage)
	engine.GET("/s/:shareId/report/*filepath", m.requireAccess, m.handleReportFile)

	api := engine.Group("/api/v1/shares/:shareId")
	api.POST("/session", m.handleCreateSession)
	api.DELETE("/session", m.handleDeleteSession)
	api.Use(m.requireAccess)
	api.GET("/meta", m.handleShareMeta)
	api.GET("/datasets/:datasetId/schema", m.handleDatasetSchema)
	api.POST("/datasets/:datasetId/query", m.handleDatasetQuery)
	api.POST("/datasets/:datasetId/export", m.handleDatasetExport)
	api.POST("/queries/:queryId/run", m.handleQueryRun)
	api.POST("/query-results/:resultId/query", m.handleQueryResultQuery)
	api.POST("/query-results/:resultId/export", m.handleQueryResultExport)
	api.POST("/exports/table", m.handleTableExport)
	api.GET("/exports/:ticketId", m.handleExportTicket)
	return engine
}

func (m *Manager) handleSharePage(c *gin.Context) {
	data, err := webAssets.ReadFile("webdist/share.html")
	if err != nil {
		c.String(http.StatusInternalServerError, "share viewer is unavailable")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Header(
		"Content-Security-Policy",
		"default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; frame-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'self'",
	)
	c.Data(http.StatusOK, "text/html; charset=utf-8", data)
}

func (m *Manager) handleShareUIAsset(c *gin.Context) {
	name := strings.TrimPrefix(c.Param("filepath"), "/")
	if name == "" || !fs.ValidPath(name) {
		c.Status(http.StatusNotFound)
		return
	}
	data, err := webAssets.ReadFile("webdist/" + name)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	contentType := contentTypeForExtension(filepath.Ext(name))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	c.Header("Cache-Control", "public, max-age=3600")
	c.Data(http.StatusOK, contentType, data)
}

func (m *Manager) handleCreateSession(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	remote := remoteIP(c.Request)
	if !m.limiter.allow(remote) {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "会话请求过于频繁，请稍后再试"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	var request sessionRequest
	if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.Token) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式无效"})
		return
	}
	shareID := strings.TrimSpace(c.Param("shareId"))
	token := strings.TrimSpace(request.Token)
	hash := tokenHash(token)

	m.mu.Lock()
	if !m.running {
		m.mu.Unlock()
		c.JSON(http.StatusUnauthorized, gin.H{"error": "分享链接无效或已停止"})
		return
	}
	record, ok := m.shares[shareID]
	if !ok || record.Disabled {
		m.mu.Unlock()
		c.JSON(http.StatusUnauthorized, gin.H{"error": "分享链接无效或已停止"})
		return
	}
	grantID := ""
	recipientName := ""
	maxAge := 0
	for index := range record.Grants {
		grant := &record.Grants[index]
		if subtle.ConstantTimeCompare([]byte(grant.TokenHash), []byte(hash)) == 1 {
			if !grantActive(*grant, time.Now()) || !addressAllowed(remote, grant.AllowedCIDRs) {
				break
			}
			grantID = grant.ID
			recipientName = grant.Name
			maxAge = m.sessionCookieMaxAge(*grant)
			break
		}
	}
	if grantID == "" {
		m.mu.Unlock()
		c.JSON(http.StatusUnauthorized, gin.H{"error": "分享链接无效或已停止"})
		return
	}
	if maxAge <= 0 {
		m.mu.Unlock()
		c.JSON(http.StatusUnauthorized, gin.H{"error": "分享链接已过期"})
		return
	}
	passwordHash := record.PasswordHash
	passwordRevision := record.PasswordRevision
	m.mu.Unlock()

	if passwordHash != "" {
		if request.Password == "" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "该分享已启用访问密码，请输入密码后继续",
				"code":  sessionCodePasswordRequired,
			})
			return
		}
		limitKey := remote + "\x00" + shareID + "\x00" + grantID
		if !m.passwordLimiter.allow(limitKey) {
			c.JSON(http.StatusTooManyRequests, gin.H{"error": "访问密码尝试次数过多，请稍后再试"})
			return
		}
		if !verifySharePassword(passwordHash, request.Password) {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "访问密码不正确，请重新输入",
				"code":  sessionCodeInvalidPassword,
			})
			return
		}
	}

	m.mu.Lock()
	if !m.running {
		m.mu.Unlock()
		c.JSON(http.StatusUnauthorized, gin.H{"error": "分享链接无效或已停止"})
		return
	}
	record, ok = m.shares[shareID]
	if !ok || record.Disabled {
		m.mu.Unlock()
		c.JSON(http.StatusUnauthorized, gin.H{"error": "分享链接无效或已停止"})
		return
	}
	var matched *persistedGrant
	for index := range record.Grants {
		if record.Grants[index].ID == grantID {
			matched = &record.Grants[index]
			break
		}
	}
	if matched == nil || !grantActive(*matched, time.Now()) || !addressAllowed(remote, matched.AllowedCIDRs) {
		m.mu.Unlock()
		c.JSON(http.StatusUnauthorized, gin.H{"error": "分享链接无效或已停止"})
		return
	}
	if record.PasswordHash != passwordHash || record.PasswordRevision != passwordRevision {
		m.mu.Unlock()
		c.JSON(http.StatusConflict, gin.H{
			"error": "分享密码设置已更新，请重新验证",
			"code":  sessionCodePasswordRequired,
		})
		return
	}
	maxAge = m.sessionCookieMaxAge(*matched)
	if maxAge <= 0 {
		m.mu.Unlock()
		c.JSON(http.StatusUnauthorized, gin.H{"error": "分享链接已过期"})
		return
	}
	expires := time.Now().Add(time.Duration(maxAge) * time.Second).Unix()
	value, err := m.signSession(sessionPayload{
		ShareID:          shareID,
		GrantID:          matched.ID,
		PasswordRevision: record.PasswordRevision,
		Expires:          expires,
	})
	m.mu.Unlock()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建分享会话失败"})
		return
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     sessionCookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	c.JSON(http.StatusOK, gin.H{
		"shareId":   shareID,
		"recipient": recipientName,
	})
}

func (m *Manager) handleDeleteSession(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	c.Status(http.StatusNoContent)
}

func (m *Manager) requireAccess(c *gin.Context) {
	identity, ok := m.authenticateRequest(c.Request, c.Param("shareId"))
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "分享会话无效或权限已撤销"})
		return
	}
	c.Set(accessContextKey, identity)
	c.Header("Cache-Control", "no-store")
	c.Next()
}

func (m *Manager) authenticateRequest(request *http.Request, requestedShareID string) (accessIdentity, bool) {
	shareID := strings.TrimSpace(requestedShareID)
	remote := remoteIP(request)

	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.running {
		return accessIdentity{}, false
	}
	record, ok := m.shares[shareID]
	if !ok || record.Disabled {
		return accessIdentity{}, false
	}

	if header := strings.TrimSpace(request.Header.Get("Authorization")); header != "" {
		scheme, token, found := strings.Cut(header, " ")
		if !found || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(token) == "" {
			return accessIdentity{}, false
		}
		hash := tokenHash(strings.TrimSpace(token))
		for _, grant := range record.Grants {
			if subtle.ConstantTimeCompare([]byte(grant.TokenHash), []byte(hash)) != 1 {
				continue
			}
			if !grantActive(grant, time.Now()) || !addressAllowed(remote, grant.AllowedCIDRs) {
				return accessIdentity{}, false
			}
			if strings.TrimSpace(record.PasswordHash) != "" {
				return accessIdentity{}, false
			}
			return accessIdentity{ShareID: shareID, GrantID: grant.ID}, true
		}
		return accessIdentity{}, false
	}

	cookie, err := request.Cookie(sessionCookieName)
	if err != nil {
		return accessIdentity{}, false
	}
	payload, valid := m.verifySession(cookie.Value)
	if !valid || payload.ShareID != shareID {
		return accessIdentity{}, false
	}
	if payload.PasswordRevision != record.PasswordRevision {
		return accessIdentity{}, false
	}
	for _, grant := range record.Grants {
		if grant.ID != payload.GrantID {
			continue
		}
		if !grantActive(grant, time.Now()) || !addressAllowed(remote, grant.AllowedCIDRs) {
			return accessIdentity{}, false
		}
		return accessIdentity{ShareID: shareID, GrantID: grant.ID}, true
	}
	return accessIdentity{}, false
}

func (m *Manager) handleShareMeta(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	identity := c.MustGet(accessContextKey).(accessIdentity)
	m.mu.Lock()
	record, ok := m.shares[identity.ShareID]
	if !ok {
		m.mu.Unlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "分享不存在"})
		return
	}
	datasets := make([]model.ShareDataset, 0, len(record.Datasets))
	for _, dataset := range record.Datasets {
		datasets = append(datasets, model.ShareDataset{
			ID:      dataset.ID,
			Label:   dataset.Label,
			Catalog: dataset.Catalog,
			Schema:  dataset.Schema,
			Name:    dataset.Name,
			Columns: append([]model.ShareColumn{}, dataset.Columns...),
		})
	}
	queries := make([]model.ShareQuery, 0, len(record.Queries))
	for _, query := range record.Queries {
		queries = append(queries, model.ShareQuery{
			ID:          query.ID,
			Name:        query.Name,
			Description: query.Description,
			Parameters:  append([]model.QueryPageParameter{}, query.Parameters...),
			MaxRows:     query.MaxRows,
		})
	}
	meta := shareMeta{
		Name:          record.Name,
		ReportFile:    record.ReportFile,
		DataUpdatedAt: record.DataUpdatedAt,
		Datasets:      datasets,
		Queries:       queries,
	}
	m.mu.Unlock()
	c.JSON(http.StatusOK, meta)
}

func (m *Manager) handleDatasetSchema(c *gin.Context) {
	identity := c.MustGet(accessContextKey).(accessIdentity)
	datasetID := strings.TrimSpace(c.Param("datasetId"))
	m.mu.Lock()
	defer m.mu.Unlock()
	record, ok := m.shares[identity.ShareID]
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "分享不存在"})
		return
	}
	for _, dataset := range record.Datasets {
		if dataset.ID != datasetID {
			continue
		}
		c.JSON(http.StatusOK, gin.H{
			"id":      dataset.ID,
			"label":   dataset.Label,
			"catalog": dataset.Catalog,
			"schema":  dataset.Schema,
			"name":    dataset.Name,
			"columns": append([]model.ShareColumn{}, dataset.Columns...),
		})
		return
	}
	c.JSON(http.StatusNotFound, gin.H{"error": "数据集不存在"})
}

func (m *Manager) handleDatasetQuery(c *gin.Context) {
	identity := c.MustGet(accessContextKey).(accessIdentity)
	datasetID := strings.TrimSpace(c.Param("datasetId"))
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	var request queryRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "查询参数格式无效"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), queryTimeout)
	defer cancel()
	result, err := m.queryDataset(ctx, identity.ShareID, datasetID, request)
	if err == nil {
		c.JSON(http.StatusOK, result)
		return
	}
	switch {
	case errors.Is(err, errShareNotFound), errors.Is(err, errDatasetNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "数据集不存在"})
	case errors.Is(err, errInvalidQuery):
		message := strings.TrimPrefix(err.Error(), errInvalidQuery.Error()+": ")
		c.JSON(http.StatusBadRequest, gin.H{"error": message})
	case errors.Is(err, context.DeadlineExceeded):
		c.JSON(http.StatusGatewayTimeout, gin.H{"error": "查询超时，请缩小筛选范围后重试"})
	default:
		slog.Error("shared dataset query failed", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败，请稍后重试"})
	}
}

func (m *Manager) handleQueryRun(c *gin.Context) {
	identity := c.MustGet(accessContextKey).(accessIdentity)
	queryID := strings.TrimSpace(c.Param("queryId"))
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	var request shareQueryRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "查询参数格式无效"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), queryTimeout)
	defer cancel()
	result, err := m.runSharedQueryForIdentity(ctx, identity, queryID, request)
	if err == nil {
		c.JSON(http.StatusOK, result)
		return
	}
	switch {
	case errors.Is(err, errShareNotFound), errors.Is(err, errDatasetNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "查询页面不存在"})
	case errors.Is(err, errInvalidQuery):
		message := strings.TrimPrefix(err.Error(), errInvalidQuery.Error()+": ")
		c.JSON(http.StatusBadRequest, gin.H{"error": message})
	case errors.Is(err, context.DeadlineExceeded):
		c.JSON(http.StatusGatewayTimeout, gin.H{"error": "查询超时，请调整参数后重试"})
	default:
		slog.Error("shared query page failed", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败，请稍后重试"})
	}
}

func (m *Manager) handleQueryResultQuery(c *gin.Context) {
	identity := c.MustGet(accessContextKey).(accessIdentity)
	resultID := strings.TrimSpace(c.Param("resultId"))
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	var request queryRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "查询参数格式无效"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), queryTimeout)
	defer cancel()
	result, err := m.querySharedResult(ctx, identity, resultID, request)
	if err == nil {
		c.JSON(http.StatusOK, result)
		return
	}
	switch {
	case errors.Is(err, errQueryResultNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "查询结果已失效，请重新执行查询"})
	case errors.Is(err, errInvalidQuery):
		message := strings.TrimPrefix(err.Error(), errInvalidQuery.Error()+": ")
		c.JSON(http.StatusBadRequest, gin.H{"error": message})
	case errors.Is(err, context.DeadlineExceeded):
		c.JSON(http.StatusGatewayTimeout, gin.H{"error": "查询超时，请缩小筛选范围后重试"})
	default:
		slog.Error("shared query result filtering failed", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "筛选失败，请稍后重试"})
	}
}

func (m *Manager) handleReportFile(c *gin.Context) {
	identity := c.MustGet(accessContextKey).(accessIdentity)
	m.mu.Lock()
	record, ok := m.shares[identity.ShareID]
	if !ok {
		m.mu.Unlock()
		c.Status(http.StatusNotFound)
		return
	}
	runID := record.RunID
	reportFile := record.ReportFile
	store := m.store
	m.mu.Unlock()

	runDir, err := store.RunDir(runID)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	requested := strings.TrimPrefix(c.Param("filepath"), "/")
	if requested == "" {
		requested = reportFile
	}
	requested = filepath.Clean(filepath.FromSlash(requested))
	if requested == "." || filepath.IsAbs(requested) ||
		requested == ".." || strings.HasPrefix(requested, ".."+string(filepath.Separator)) {
		c.Status(http.StatusNotFound)
		return
	}
	extension := strings.ToLower(filepath.Ext(requested))
	allowedAsset := map[string]bool{
		".css": true, ".js": true, ".mjs": true,
		".png": true, ".jpg": true, ".jpeg": true, ".gif": true,
		".svg": true, ".webp": true, ".ico": true,
		".woff": true, ".woff2": true, ".ttf": true, ".otf": true,
		".wasm": true,
	}
	if extension == ".html" || extension == ".htm" {
		if requested != reportFile {
			c.Status(http.StatusNotFound)
			return
		}
	} else if !allowedAsset[extension] {
		c.Status(http.StatusNotFound)
		return
	}
	path := filepath.Join(runDir, requested)
	relative, err := filepath.Rel(runDir, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		c.Status(http.StatusNotFound)
		return
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		c.Status(http.StatusNotFound)
		return
	}
	realRunDir, err := filepath.EvalSymlinks(runDir)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	realPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	if resolvedRelative, err := filepath.Rel(realRunDir, realPath); err != nil ||
		resolvedRelative == ".." ||
		strings.HasPrefix(resolvedRelative, ".."+string(filepath.Separator)) {
		c.Status(http.StatusNotFound)
		return
	}
	if extension == ".html" || extension == ".htm" {
		// Report documents are opened inside the share viewer. Some mobile
		// browsers turn an iframe response without an explicit disposition
		// into a download, so keep report HTML inline even when the report is
		// opened directly.
		c.Header("Content-Disposition", "inline")
		c.Header(
			"Content-Security-Policy",
			"sandbox allow-scripts allow-forms allow-popups allow-downloads",
		)
	}
	if contentType := contentTypeForExtension(extension); contentType != "" {
		c.Header("Content-Type", contentType)
	}
	http.ServeFile(c.Writer, c.Request, realPath)
}

func contentTypeForExtension(extension string) string {
	switch strings.ToLower(extension) {
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".woff2":
		return "font/woff2"
	}
	return mime.TypeByExtension(extension)
}

func remoteIP(request *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(request.RemoteAddr))
	if err == nil {
		return strings.Trim(host, "[]")
	}
	value := strings.TrimSpace(request.RemoteAddr)
	if parsed := net.ParseIP(strings.Trim(value, "[]")); parsed != nil {
		return parsed.String()
	}
	return value
}
