package share

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
)

const maxQueryExportRows = 5000

type tableExportRequest struct {
	Format      string   `json:"format"`
	Delivery    string   `json:"delivery"`
	Label       string   `json:"label"`
	Columns     []string `json:"columns"`
	Rows        [][]any  `json:"rows"`
	PaperSize   string   `json:"paperSize,omitempty"`
	Orientation string   `json:"orientation,omitempty"`
}

func (m *Manager) handleTableExport(c *gin.Context) {
	identity := c.MustGet(accessContextKey).(accessIdentity)
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<20)
	var request tableExportRequest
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
	columns := make([]string, 0, len(request.Columns))
	seen := make(map[string]struct{}, len(request.Columns))
	for _, value := range request.Columns {
		name := strings.TrimSpace(value)
		if name == "" {
			writeExportError(c, fmt.Errorf("%w: 导出列名不能为空", errExportInvalid))
			return
		}
		if _, exists := seen[name]; exists {
			continue
		}
		seen[name] = struct{}{}
		columns = append(columns, name)
	}
	if len(columns) == 0 {
		writeExportError(c, fmt.Errorf("%w: 没有可导出的列", errExportInvalid))
		return
	}
	if len(request.Rows) > maxQueryExportRows {
		writeExportError(c, fmt.Errorf(
			"%w: 当前结果共有 %d 行，单次最多导出 %d 行，请先缩小筛选范围",
			errExportTooLarge,
			len(request.Rows),
			maxQueryExportRows,
		))
		return
	}
	for index, row := range request.Rows {
		if len(row) != len(columns) {
			writeExportError(c, fmt.Errorf(
				"%w: 第 %d 行列数与表头不一致",
				errExportInvalid,
				index+1,
			))
			return
		}
	}

	m.mu.Lock()
	record, ok := m.shares[identity.ShareID]
	shareName := ""
	if ok {
		shareName = record.Name
	}
	m.mu.Unlock()
	if !ok {
		writeExportError(c, errShareNotFound)
		return
	}

	artifact, err := buildTableExportArtifact(
		format,
		shareName,
		request.Label,
		columns,
		request.Rows,
		layout,
	)
	if err != nil {
		writeExportError(c, err)
		return
	}
	m.deliverExportArtifact(c, identity.ShareID, delivery, artifact)
}

func buildTableExportArtifact(
	format string,
	shareName string,
	label string,
	columns []string,
	rows [][]any,
	layout pdfPageLayout,
) (exportArtifact, error) {
	switch format {
	case "csv":
		data, err := buildTableCSV(columns, rows)
		if err != nil {
			return exportArtifact{}, err
		}
		return exportArtifact{
			filename:    exportFilename(shareName, label, ".csv"),
			contentType: "text/csv; charset=utf-8",
			data:        data,
		}, nil
	case "pdf":
		data, err := buildTablePDFWithLayout(
			shareName,
			label,
			columns,
			rows,
			layout,
		)
		if err != nil {
			return exportArtifact{}, err
		}
		return exportArtifact{
			filename:    exportFilename(shareName, label, ".pdf"),
			contentType: "application/pdf",
			data:        data,
		}, nil
	case "xlsx":
		workbook, err := buildTableExportWorkbook(columns, rows)
		if err != nil {
			return exportArtifact{}, err
		}
		defer workbook.Close()
		var buffer bytes.Buffer
		if err := workbook.Write(&buffer); err != nil {
			return exportArtifact{}, fmt.Errorf("写入 Excel 导出: %w", err)
		}
		return exportArtifact{
			filename: exportFilename(shareName, label, ".xlsx"),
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

func buildTableCSV(columns []string, rows [][]any) ([]byte, error) {
	var buffer bytes.Buffer
	if _, err := buffer.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return nil, fmt.Errorf("写入 CSV BOM: %w", err)
	}
	writer := csv.NewWriter(&buffer)
	if err := writer.Write(columns); err != nil {
		return nil, fmt.Errorf("写入 CSV 表头: %w", err)
	}
	for _, row := range rows {
		record := make([]string, len(row))
		for index, value := range row {
			record[index] = exportCSVValue(flattenTableExportValue(value))
		}
		if err := writer.Write(record); err != nil {
			return nil, fmt.Errorf("写入 CSV 数据: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, fmt.Errorf("刷新 CSV 数据: %w", err)
	}
	return buffer.Bytes(), nil
}

func buildTableExportWorkbook(columns []string, rows [][]any) (*excelize.File, error) {
	file := excelize.NewFile()
	closeOnError := func(err error) (*excelize.File, error) {
		_ = file.Close()
		return nil, err
	}
	const sheet = "查询结果"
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
		header[index] = column
		width := float64(len([]rune(column))*2 + 4)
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
	for rowIndex, row := range rows {
		record := make([]any, len(row))
		for index, value := range row {
			record[index] = exportExcelValue(flattenTableExportValue(value))
		}
		cell, err := excelize.CoordinatesToCellName(1, rowIndex+2)
		if err != nil {
			return closeOnError(err)
		}
		if err := stream.SetRow(cell, record); err != nil {
			return closeOnError(fmt.Errorf("写入 Excel 数据: %w", err))
		}
	}
	if err := stream.Flush(); err != nil {
		return closeOnError(fmt.Errorf("保存 Excel 数据: %w", err))
	}
	return file, nil
}

func flattenTableExportValue(value any) any {
	switch value.(type) {
	case map[string]any, []any:
		data, err := json.Marshal(value)
		if err != nil {
			return fmt.Sprint(value)
		}
		return string(data)
	default:
		return value
	}
}
