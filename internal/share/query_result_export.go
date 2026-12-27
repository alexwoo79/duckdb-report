package share

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strings"

	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/gin-gonic/gin"
)

func (m *Manager) handleQueryResultExport(c *gin.Context) {
	identity := c.MustGet(accessContextKey).(accessIdentity)
	resultID := strings.TrimSpace(c.Param("resultId"))
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	var request exportRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "导出参数格式无效"})
		return
	}
	format, err := normalizeExportFormat(request.Format)
	if err != nil {
		writeExportError(c, err)
		return
	}
	delivery, err := normalizeExportDelivery(request.Delivery)
	if err != nil {
		writeExportError(c, err)
		return
	}
	layout := defaultPDFPageLayout()
	if format == "pdf" {
		layout, err = normalizePDFPageLayout(
			request.PaperSize,
			request.Orientation,
		)
		if err != nil {
			writeExportError(c, err)
			return
		}
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), exportTimeout)
	defer cancel()

	stream := func(
		ctx context.Context,
		_ string,
		resourceID string,
		request exportRequest,
		consume func(exportSelection, *sql.Rows) error,
	) error {
		return m.streamQueryResultExport(
			ctx,
			identity,
			resourceID,
			request,
			consume,
		)
	}
	artifact, err := m.buildSharedExportArtifact(
		ctx,
		stream,
		identity.ShareID,
		resultID,
		request,
		format,
		layout,
	)
	if err != nil {
		writeExportError(c, err)
		return
	}
	m.deliverExportArtifact(c, identity.ShareID, delivery, artifact)
}

func (m *Manager) streamQueryResultExport(
	ctx context.Context,
	identity accessIdentity,
	resultID string,
	request exportRequest,
	consume func(exportSelection, *sql.Rows) error,
) error {
	m.cleanupQueryResults()

	select {
	case m.querySlots <- struct{}{}:
		defer func() { <-m.querySlots }()
	case <-ctx.Done():
		return ctx.Err()
	}

	m.dataMu.RLock()
	defer m.dataMu.RUnlock()

	result, ok := m.lookupQueryResult(identity, resultID)
	if !ok {
		return errQueryResultNotFound
	}
	m.mu.Lock()
	record, found := m.shares[identity.ShareID]
	if !found {
		m.mu.Unlock()
		return errShareNotFound
	}
	shareName := record.Name
	label := "查询结果"
	for _, query := range record.Queries {
		if query.ID == result.QueryID {
			if strings.TrimSpace(query.Name) != "" {
				label = query.Name
			}
			break
		}
	}
	m.mu.Unlock()

	db, err := sql.Open("duckdb", readOnlyDSN(result.File))
	if err != nil {
		return fmt.Errorf("打开查询结果: %w", err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("连接查询结果: %w", err)
	}
	return streamPreparedDatasetExport(
		ctx,
		db,
		model.ShareDataset{
			ID:      queryResultTableName,
			Label:   label,
			Columns: result.Columns,
		},
		shareName,
		queryResultOrderColumn,
		request,
		consume,
	)
}
