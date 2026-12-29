package share

import (
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
)

const (
	maxExportRows = 100000
	exportTimeout = 60 * time.Second
)

var (
	errExportTooLarge = errors.New("导出数据量过大")
	errExportInvalid  = errors.New("导出参数无效")
)

type exportRequest struct {
	Format         string        `json:"format"`
	Delivery       string        `json:"delivery"`
	Search         string        `json:"search"`
	Sort           []querySort   `json:"sort"`
	Filters        []queryFilter `json:"filters"`
	FilterLogic    string        `json:"filterLogic"`
	Columns        []string      `json:"columns"`
	PaperSize      string        `json:"paperSize,omitempty"`
	Orientation    string        `json:"orientation,omitempty"`
	IncludeSummary bool          `json:"includeSummary,omitempty"`
	SummaryUnit    string        `json:"summaryUnit,omitempty"`
}

type exportSelection struct {
	shareName    string
	datasetLabel string
	columns      []model.ShareColumn
	summary      *exportSummary
}

type exportStreamer func(
	context.Context,
	string,
	string,
	exportRequest,
	func(exportSelection, *sql.Rows) error,
) error

func normalizeExportFormat(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "csv":
		return "csv", nil
	case "xlsx", "excel":
		return "xlsx", nil
	case "pdf":
		return "pdf", nil
	default:
		return "", fmt.Errorf("%w: 不支持的导出格式 %q", errExportInvalid, value)
	}
}

func (m *Manager) handleDatasetExport(c *gin.Context) {
	identity := c.MustGet(accessContextKey).(accessIdentity)
	datasetID := strings.TrimSpace(c.Param("datasetId"))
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

	if delivery == exportDeliveryTicket || format == "pdf" {
		artifact, err := m.buildDatasetExportArtifact(
			ctx,
			identity.ShareID,
			datasetID,
			request,
			format,
			layout,
		)
		if err != nil {
			writeExportError(c, err)
			return
		}
		m.deliverExportArtifact(c, identity.ShareID, delivery, artifact)
		return
	}

	if format == "csv" {
		wroteResponse := false
		err := m.streamDatasetExport(
			ctx,
			identity.ShareID,
			datasetID,
			request,
			func(selection exportSelection, rows *sql.Rows) error {
				c.Header("Cache-Control", "no-store")
				c.Header("Content-Type", "text/csv; charset=utf-8")
				c.Header(
					"Content-Disposition",
					mime.FormatMediaType("attachment", map[string]string{
						"filename": exportFilename(
							selection.shareName,
							selection.datasetLabel,
							".csv",
						),
					}),
				)
				c.Status(http.StatusOK)
				wroteResponse = true
				if _, err := c.Writer.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
					return err
				}
				writer := csv.NewWriter(c.Writer)
				header := make([]string, len(selection.columns))
				for index, column := range selection.columns {
					header[index] = column.Name
				}
				if err := writer.Write(header); err != nil {
					return err
				}
				values := make([]any, len(selection.columns))
				destinations := make([]any, len(selection.columns))
				for index := range values {
					destinations[index] = &values[index]
				}
				for rows.Next() {
					if err := rows.Scan(destinations...); err != nil {
						return fmt.Errorf("读取导出数据: %w", err)
					}
					record := make([]string, len(values))
					for index, value := range values {
						record[index] = exportCSVValue(value)
					}
					if err := writer.Write(record); err != nil {
						return err
					}
				}
				if err := rows.Err(); err != nil {
					return err
				}
				writer.Flush()
				return writer.Error()
			},
		)
		if err != nil {
			if wroteResponse {
				slog.Error("stream shared CSV export failed", "error", err)
				c.Abort()
				return
			}
			writeExportError(c, err)
		}
		return
	}
	var workbook *excelize.File
	var selected exportSelection
	err = m.streamDatasetExport(
		ctx,
		identity.ShareID,
		datasetID,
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
		writeExportError(c, err)
		return
	}
	defer workbook.Close()
	c.Header("Cache-Control", "no-store")
	c.Header(
		"Content-Type",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	)
	c.Header(
		"Content-Disposition",
		mime.FormatMediaType("attachment", map[string]string{
			"filename": exportFilename(
				selected.shareName,
				selected.datasetLabel,
				".xlsx",
			),
		}),
	)
	c.Status(http.StatusOK)
	if err := workbook.Write(c.Writer); err != nil {
		slog.Error("write shared Excel export failed", "error", err)
		c.Abort()
	}
}

func (m *Manager) streamDatasetExport(
	ctx context.Context,
	shareID string,
	datasetID string,
	request exportRequest,
	consume func(exportSelection, *sql.Rows) error,
) error {
	select {
	case m.querySlots <- struct{}{}:
		defer func() { <-m.querySlots }()
	case <-ctx.Done():
		return ctx.Err()
	}

	m.dataMu.RLock()
	defer m.dataMu.RUnlock()

	m.mu.Lock()
	record, ok := m.shares[shareID]
	if !ok {
		m.mu.Unlock()
		return errShareNotFound
	}
	var dataset model.ShareDataset
	found := false
	for _, candidate := range record.Datasets {
		if candidate.ID == datasetID {
			dataset = candidate
			dataset.Columns = append([]model.ShareColumn{}, candidate.Columns...)
			found = true
			break
		}
	}
	shareName := record.Name
	m.mu.Unlock()
	if !found {
		return errDatasetNotFound
	}

	db, err := sql.Open(
		"duckdb",
		readOnlyDSN(shareDatabasePath(m.shareDataDir(shareID))),
	)
	if err != nil {
		return fmt.Errorf("打开分享数据: %w", err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("连接分享数据: %w", err)
	}
	return streamPreparedDatasetExport(
		ctx,
		db,
		dataset,
		shareName,
		"",
		request,
		consume,
	)
}

func streamPreparedDatasetExport(
	ctx context.Context,
	db *sql.DB,
	dataset model.ShareDataset,
	shareName string,
	defaultOrderColumn string,
	request exportRequest,
	consume func(exportSelection, *sql.Rows) error,
) error {
	scope, err := prepareQueryScopeWithDefaultOrder(
		dataset,
		queryRequest{
			Page:        1,
			PageSize:    defaultPageSize,
			Search:      request.Search,
			Sort:        request.Sort,
			Filters:     request.Filters,
			FilterLogic: request.FilterLogic,
		},
		defaultOrderColumn,
	)
	if err != nil {
		return fmt.Errorf("%w: %v", errInvalidQuery, err)
	}
	columns, err := selectExportColumns(dataset, scope.columns, request.Columns)
	if err != nil {
		return err
	}
	var total int64
	var summary *exportSummary
	if request.IncludeSummary {
		unit, unitErr := normalizeExportSummaryUnit(request.SummaryUnit)
		if unitErr != nil {
			return fmt.Errorf("%w: %v", errExportInvalid, unitErr)
		}
		aggregateParts, summaryColumns := buildColumnSummarySelect(
			scope.tableAlias,
			columns,
		)
		aggregateSQL := "SELECT " + strings.Join(aggregateParts, ", ") +
			" FROM " + scope.tableAlias + scope.where
		var summaries []columnSummary
		total, summaries, err = queryColumnSummaries(
			ctx,
			db,
			aggregateSQL,
			scope.args,
			summaryColumns,
		)
		if err != nil {
			return fmt.Errorf("统计导出汇总行: %w", err)
		}
		summary = buildExportSummary(total, columns, summaries, unit)
	} else {
		countSQL := "SELECT COUNT(*) FROM " + scope.tableAlias + scope.where
		if err := db.QueryRowContext(ctx, countSQL, scope.args...).Scan(&total); err != nil {
			return fmt.Errorf("统计导出数据: %w", err)
		}
	}
	if total > maxExportRows {
		return fmt.Errorf(
			"%w: 当前筛选结果共有 %d 行，单次最多导出 %d 行，请缩小筛选范围",
			errExportTooLarge,
			total,
			maxExportRows,
		)
	}
	orderBy, err := scope.orderBySQL()
	if err != nil {
		return fmt.Errorf("%w: %v", errInvalidQuery, err)
	}
	selected := make([]string, len(columns))
	for index, column := range columns {
		selected[index] = scope.tableAlias + "." + quoteIdentifier(column.Name)
	}
	exportSQL := "SELECT " + strings.Join(selected, ", ") +
		" FROM " + scope.tableAlias + scope.where + orderBy
	rows, err := db.QueryContext(ctx, exportSQL, scope.args...)
	if err != nil {
		return fmt.Errorf("查询导出数据: %w", err)
	}
	defer rows.Close()
	return consume(exportSelection{
		shareName:    shareName,
		datasetLabel: dataset.Label,
		columns:      columns,
		summary:      summary,
	}, rows)
}

func selectExportColumns(
	dataset model.ShareDataset,
	available map[string]model.ShareColumn,
	requested []string,
) ([]model.ShareColumn, error) {
	if len(requested) == 0 {
		return append([]model.ShareColumn{}, dataset.Columns...), nil
	}
	selected := make([]model.ShareColumn, 0, len(requested))
	seen := make(map[string]struct{}, len(requested))
	for _, raw := range requested {
		name := strings.TrimSpace(raw)
		column, ok := available[name]
		if !ok {
			return nil, fmt.Errorf("%w: 未知导出列 %q", errExportInvalid, raw)
		}
		if _, exists := seen[name]; exists {
			continue
		}
		seen[name] = struct{}{}
		selected = append(selected, column)
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("%w: 没有可导出的列", errExportInvalid)
	}
	return selected, nil
}

func buildExportWorkbook(
	columns []model.ShareColumn,
	rows *sql.Rows,
	summary *exportSummary,
) (*excelize.File, error) {
	file := excelize.NewFile()
	closeOnError := func(err error) (*excelize.File, error) {
		_ = file.Close()
		return nil, err
	}
	const sheet = "数据"
	if err := file.SetSheetName("Sheet1", sheet); err != nil {
		return closeOnError(fmt.Errorf("创建导出工作表: %w", err))
	}
	stream, err := file.NewStreamWriter(sheet)
	if err != nil {
		return closeOnError(fmt.Errorf("初始化 Excel 导出: %w", err))
	}
	if err := stream.SetPanes(&excelize.Panes{
		Freeze:      true,
		YSplit:      1,
		TopLeftCell: "A2",
		ActivePane:  "bottomLeft",
	}); err != nil {
		return closeOnError(fmt.Errorf("冻结 Excel 表头: %w", err))
	}
	headerStyle, err := file.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill: excelize.Fill{
			Type:    "pattern",
			Pattern: 1,
			Color:   []string{"#087F75"},
		},
	})
	if err != nil {
		return closeOnError(fmt.Errorf("创建 Excel 表头样式: %w", err))
	}
	header := make([]any, len(columns))
	for index, column := range columns {
		header[index] = column.Name
		width := float64(len([]rune(column.Name))*2 + 4)
		if width < 12 {
			width = 12
		}
		if width > 32 {
			width = 32
		}
		if err := stream.SetColWidth(index+1, index+1, width); err != nil {
			return closeOnError(fmt.Errorf("设置 Excel 列宽: %w", err))
		}
	}
	if err := stream.SetRow(
		"A1",
		header,
		excelize.RowOpts{StyleID: headerStyle, Height: 22},
	); err != nil {
		return closeOnError(fmt.Errorf("写入 Excel 表头: %w", err))
	}
	var summaryStyle int
	if summary != nil {
		summaryStyle, err = file.NewStyle(&excelize.Style{
			Font: &excelize.Font{
				Bold:  true,
				Color: "18242B",
			},
			Fill: excelize.Fill{
				Type:    "pattern",
				Pattern: 1,
				Color:   []string{"#EEF3F6"},
			},
			Alignment: &excelize.Alignment{
				Vertical: "center",
				WrapText: true,
			},
			Border: []excelize.Border{{
				Type:  "top",
				Color: "8FA2AC",
				Style: 1,
			}},
		})
		if err != nil {
			return closeOnError(fmt.Errorf("创建 Excel 汇总行样式: %w", err))
		}
	}
	rawValues := make([]any, len(columns))
	destinations := make([]any, len(columns))
	for index := range rawValues {
		destinations[index] = &rawValues[index]
	}
	rowIndex := 2
	for rows.Next() {
		if err := rows.Scan(destinations...); err != nil {
			return closeOnError(fmt.Errorf("读取 Excel 导出数据: %w", err))
		}
		record := make([]any, len(rawValues))
		for index, value := range rawValues {
			record[index] = exportExcelValue(value)
		}
		cell, err := excelize.CoordinatesToCellName(1, rowIndex)
		if err != nil {
			return closeOnError(err)
		}
		if err := stream.SetRow(cell, record); err != nil {
			return closeOnError(fmt.Errorf("写入 Excel 数据: %w", err))
		}
		rowIndex++
	}
	if err := rows.Err(); err != nil {
		return closeOnError(fmt.Errorf("遍历 Excel 导出数据: %w", err))
	}
	if summary != nil {
		formatted := summary.formattedRow()
		record := make([]any, len(formatted))
		for index, value := range formatted {
			record[index] = value
		}
		cell, err := excelize.CoordinatesToCellName(1, rowIndex)
		if err != nil {
			return closeOnError(err)
		}
		if err := stream.SetRow(
			cell,
			record,
			excelize.RowOpts{StyleID: summaryStyle, Height: 32},
		); err != nil {
			return closeOnError(fmt.Errorf("写入 Excel 汇总行: %w", err))
		}
	}
	if err := stream.Flush(); err != nil {
		return closeOnError(fmt.Errorf("保存 Excel 数据: %w", err))
	}
	return file, nil
}

func exportCSVValue(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case []byte:
		return string(typed)
	case time.Time:
		return typed.Format(time.RFC3339)
	case bool:
		return strconv.FormatBool(typed)
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) {
			return fmt.Sprint(typed)
		}
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case float32:
		converted := float64(typed)
		if math.IsNaN(converted) || math.IsInf(converted, 0) {
			return fmt.Sprint(typed)
		}
		return strconv.FormatFloat(converted, 'f', -1, 32)
	default:
		return fmt.Sprint(value)
	}
}

func exportExcelValue(value any) any {
	switch typed := value.(type) {
	case nil:
		return nil
	case []byte:
		return string(typed)
	case time.Time:
		return typed.Format(time.RFC3339)
	case string, bool, int, int8, int16, int32, int64,
		uint, uint8, uint16, uint32, uint64:
		return typed
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) {
			return fmt.Sprint(typed)
		}
		return typed
	case float32:
		converted := float64(typed)
		if math.IsNaN(converted) || math.IsInf(converted, 0) {
			return fmt.Sprint(typed)
		}
		return converted
	case fmt.Stringer:
		return typed.String()
	default:
		return fmt.Sprint(value)
	}
}

func exportFilename(shareName, datasetLabel, extension string) string {
	base := strings.TrimSpace(shareName + "-" + datasetLabel)
	replacer := strings.NewReplacer(
		"/", "_",
		"\\", "_",
		":", "_",
		"*", "_",
		"?", "_",
		"\"", "_",
		"<", "_",
		">", "_",
		"|", "_",
		"\n", "_",
		"\r", "_",
		"\t", "_",
	)
	base = strings.Trim(replacer.Replace(base), " ._")
	runes := []rune(base)
	if len(runes) > 80 {
		base = string(runes[:80])
	}
	if base == "" {
		base = "duckdb-share-export"
	}
	return base + "-" + time.Now().Format("20060102-150405") + extension
}

func writeExportError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, errQueryResultNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "查询结果已失效，请重新执行查询"})
	case errors.Is(err, errShareNotFound), errors.Is(err, errDatasetNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "数据集不存在"})
	case errors.Is(err, errExportTooLarge):
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{
			"error": strings.TrimPrefix(err.Error(), errExportTooLarge.Error()+": "),
		})
	case errors.Is(err, errExportInvalid):
		c.JSON(http.StatusBadRequest, gin.H{
			"error": strings.TrimPrefix(err.Error(), errExportInvalid.Error()+": "),
		})
	case errors.Is(err, errPDFFontUnavailable):
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "服务器未找到可用于 PDF 导出的中文字体，请安装中文字体后重试",
		})
	case errors.Is(err, errInvalidQuery):
		c.JSON(http.StatusBadRequest, gin.H{
			"error": strings.TrimPrefix(err.Error(), errInvalidQuery.Error()+": "),
		})
	case errors.Is(err, context.DeadlineExceeded):
		c.JSON(http.StatusGatewayTimeout, gin.H{"error": "导出超时，请缩小筛选范围后重试"})
	default:
		slog.Error("shared dataset export failed", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "导出失败，请稍后重试"})
	}
}
