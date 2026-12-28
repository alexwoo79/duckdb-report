package share

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
)

const (
	exportTicketTTL      = 2 * time.Minute
	maxExportTicketBytes = 64 << 20
	maxExportTickets     = 32
	exportDeliveryFile   = "file"
	exportDeliveryTicket = "ticket"
)

var errExportTicketUnavailable = errors.New("下载链接已失效")

type exportArtifact struct {
	filename    string
	contentType string
	data        []byte
}

type exportTicket struct {
	shareID   string
	artifact  exportArtifact
	expiresAt time.Time
}

type exportTicketResponse struct {
	URL      string `json:"url"`
	Filename string `json:"filename"`
}

func normalizeExportDelivery(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", exportDeliveryFile:
		return exportDeliveryFile, nil
	case exportDeliveryTicket:
		return exportDeliveryTicket, nil
	default:
		return "", fmt.Errorf("%w: 不支持的导出方式 %q", errExportInvalid, value)
	}
}

func (m *Manager) buildDatasetExportArtifact(
	ctx context.Context,
	shareID string,
	datasetID string,
	request exportRequest,
	format string,
	layout pdfPageLayout,
) (exportArtifact, error) {
	return m.buildSharedExportArtifact(
		ctx,
		m.streamDatasetExport,
		shareID,
		datasetID,
		request,
		format,
		layout,
	)
}

func (m *Manager) buildSharedExportArtifact(
	ctx context.Context,
	stream exportStreamer,
	shareID string,
	resourceID string,
	request exportRequest,
	format string,
	layout pdfPageLayout,
) (exportArtifact, error) {
	switch format {
	case "pdf":
		return m.buildSharedPDFExportArtifact(
			ctx,
			stream,
			shareID,
			resourceID,
			request,
			layout,
		)
	case "csv":
		var buffer bytes.Buffer
		var selected exportSelection
		err := stream(
			ctx,
			shareID,
			resourceID,
			request,
			func(selection exportSelection, rows *sql.Rows) error {
				selected = selection
				if _, err := buffer.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
					return fmt.Errorf("写入 CSV BOM: %w", err)
				}
				writer := csv.NewWriter(&buffer)
				header := make([]string, len(selection.columns))
				for index, column := range selection.columns {
					header[index] = column.Name
				}
				if err := writer.Write(header); err != nil {
					return fmt.Errorf("写入 CSV 表头: %w", err)
				}
				values := make([]any, len(selection.columns))
				destinations := make([]any, len(selection.columns))
				for index := range values {
					destinations[index] = &values[index]
				}
				for rows.Next() {
					if err := rows.Scan(destinations...); err != nil {
						return fmt.Errorf("读取 CSV 导出数据: %w", err)
					}
					record := make([]string, len(values))
					for index, value := range values {
						record[index] = exportCSVValue(value)
					}
					if err := writer.Write(record); err != nil {
						return fmt.Errorf("写入 CSV 数据: %w", err)
					}
				}
				if err := rows.Err(); err != nil {
					return fmt.Errorf("遍历 CSV 导出数据: %w", err)
				}
				writer.Flush()
				if err := writer.Error(); err != nil {
					return fmt.Errorf("刷新 CSV 数据: %w", err)
				}
				return nil
			},
		)
		if err != nil {
			return exportArtifact{}, err
		}
		return exportArtifact{
			filename: exportFilename(
				selected.shareName,
				selected.datasetLabel,
				".csv",
			),
			contentType: "text/csv; charset=utf-8",
			data:        buffer.Bytes(),
		}, nil
	case "xlsx":
		var selected exportSelection
		var workbook *excelize.File
		err := stream(
			ctx,
			shareID,
			resourceID,
			request,
			func(selection exportSelection, rows *sql.Rows) error {
				selected = selection
				var buildErr error
				workbook, buildErr = buildExportWorkbook(
					selection.columns,
					rows,
					selection.summary,
				)
				return buildErr
			},
		)
		if err != nil {
			return exportArtifact{}, err
		}
		defer workbook.Close()
		var buffer bytes.Buffer
		if err := workbook.Write(&buffer); err != nil {
			return exportArtifact{}, fmt.Errorf("写入 Excel 导出: %w", err)
		}
		return exportArtifact{
			filename: exportFilename(
				selected.shareName,
				selected.datasetLabel,
				".xlsx",
			),
			contentType: "application/vnd.openxmlformats-officedocument." +
				"spreadsheetml.sheet",
			data: buffer.Bytes(),
		}, nil
	default:
		return exportArtifact{}, fmt.Errorf(
			"%w: 不支持的导出格式 %q",
			errExportInvalid,
			format,
		)
	}
}

func (m *Manager) deliverExportArtifact(
	c *gin.Context,
	shareID string,
	delivery string,
	artifact exportArtifact,
) {
	if delivery != exportDeliveryTicket {
		writeExportArtifact(c, artifact)
		return
	}
	if len(artifact.data) > maxExportTicketBytes {
		writeExportError(c, fmt.Errorf(
			"%w: 导出文件超过 %d MB，请缩小筛选范围",
			errExportTooLarge,
			maxExportTicketBytes>>20,
		))
		return
	}
	ticketID, err := newIdentifier("exp_")
	if err != nil {
		writeExportError(c, err)
		return
	}
	now := time.Now()
	m.exportTicketMu.Lock()
	for key, ticket := range m.exportTickets {
		if now.After(ticket.expiresAt) {
			delete(m.exportTickets, key)
		}
	}
	for len(m.exportTickets) >= maxExportTickets {
		oldestKey := ""
		var oldestExpiry time.Time
		for key, ticket := range m.exportTickets {
			if oldestKey == "" || ticket.expiresAt.Before(oldestExpiry) {
				oldestKey = key
				oldestExpiry = ticket.expiresAt
			}
		}
		delete(m.exportTickets, oldestKey)
	}
	m.exportTickets[ticketID] = exportTicket{
		shareID:   shareID,
		artifact:  artifact,
		expiresAt: now.Add(exportTicketTTL),
	}
	m.exportTicketMu.Unlock()
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, exportTicketResponse{
		URL: "/api/v1/shares/" + url.PathEscape(shareID) +
			"/exports/" + url.PathEscape(ticketID),
		Filename: artifact.filename,
	})
}

func (m *Manager) handleExportTicket(c *gin.Context) {
	identity := c.MustGet(accessContextKey).(accessIdentity)
	ticketID := strings.TrimSpace(c.Param("ticketId"))
	now := time.Now()
	m.exportTicketMu.Lock()
	ticket, ok := m.exportTickets[ticketID]
	if ok && (ticket.shareID != identity.ShareID || now.After(ticket.expiresAt)) {
		delete(m.exportTickets, ticketID)
		ok = false
	}
	m.exportTicketMu.Unlock()
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": errExportTicketUnavailable.Error()})
		return
	}
	writeExportArtifact(c, ticket.artifact)
}

func writeExportArtifact(c *gin.Context, artifact exportArtifact) {
	c.Header("Cache-Control", "no-store")
	c.Header("Content-Type", artifact.contentType)
	c.Header("Content-Length", strconv.Itoa(len(artifact.data)))
	c.Header(
		"Content-Disposition",
		exportContentDisposition(artifact.filename),
	)
	c.Status(http.StatusOK)
	if _, err := c.Writer.Write(artifact.data); err != nil {
		slog.Error("write shared export failed", "error", err)
		c.Abort()
	}
}

func exportContentDisposition(filename string) string {
	encoded := mime.FormatMediaType("attachment", map[string]string{
		"filename": filename,
	})
	if !strings.Contains(encoded, "filename*=") {
		return encoded
	}
	fallback := "duckdb-share-export" + filepath.Ext(filename)
	return `attachment; filename="` + fallback + `"; ` +
		strings.TrimPrefix(encoded, "attachment; ")
}
