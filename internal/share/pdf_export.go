package share

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/signintech/gopdf"
)

const (
	pdfPageWidth       = 842.0
	pdfPageHeight      = 595.0
	pdfMarginX         = 24.0
	pdfFirstTableTop   = 70.0
	pdfNextTableTop    = 46.0
	pdfBottomMargin    = 34.0
	pdfTableBottom     = pdfPageHeight - pdfBottomMargin
	pdfCellPaddingX    = 4.0
	pdfCellPaddingY    = 3.0
	pdfMaximumCellRows = 24
	pdfFontFamily      = "share-cjk"
)

var errPDFFontUnavailable = errors.New("PDF 中文字体不可用")

type pdfRGB struct {
	R uint8
	G uint8
	B uint8
}

type pdfMeasuredRow struct {
	lines   [][]string
	height  float64
	summary bool
}

type pdfPageLayout struct {
	paperSize   string
	orientation string
	width       float64
	height      float64
}

type pdfTableRenderOptions struct {
	shareName    string
	label        string
	generatedAt  time.Time
	columns      []string
	rows         [][]string
	pageWidth    float64
	pageHeight   float64
	marginX      float64
	firstTableY  float64
	nextTableY   float64
	tableBottomY float64
	summary      []string
}

func buildTablePDF(
	shareName string,
	label string,
	columns []string,
	rows [][]any,
) ([]byte, error) {
	return buildTablePDFWithLayout(
		shareName,
		label,
		columns,
		rows,
		defaultPDFPageLayout(),
	)
}

func buildTablePDFWithLayout(
	shareName string,
	label string,
	columns []string,
	rows [][]any,
	layout pdfPageLayout,
) ([]byte, error) {
	return buildTablePDFWithLayoutAndSummary(
		shareName,
		label,
		columns,
		rows,
		layout,
		nil,
	)
}

func buildTablePDFWithLayoutAndSummary(
	shareName string,
	label string,
	columns []string,
	rows [][]any,
	layout pdfPageLayout,
	summary []string,
) ([]byte, error) {
	if len(columns) == 0 {
		return nil, fmt.Errorf("%w: 没有可导出的列", errExportInvalid)
	}
	if len(summary) > 0 && len(summary) != len(columns) {
		return nil, fmt.Errorf("%w: 汇总行列数与表头不一致", errExportInvalid)
	}
	textRows := make([][]string, len(rows))
	for rowIndex, row := range rows {
		if len(row) != len(columns) {
			return nil, fmt.Errorf(
				"%w: 第 %d 行列数与表头不一致",
				errExportInvalid,
				rowIndex+1,
			)
		}
		record := make([]string, len(row))
		for columnIndex, value := range row {
			record[columnIndex] = exportCSVValue(flattenTableExportValue(value))
		}
		textRows[rowIndex] = record
	}
	return renderStockTablePDF(pdfTableRenderOptions{
		shareName:    shareName,
		label:        label,
		generatedAt:  time.Now(),
		columns:      columns,
		rows:         textRows,
		pageWidth:    layout.width,
		pageHeight:   layout.height,
		marginX:      pdfMarginX,
		firstTableY:  pdfFirstTableTop,
		nextTableY:   pdfNextTableTop,
		tableBottomY: layout.height - pdfBottomMargin,
		summary:      summary,
	})
}

func defaultPDFPageLayout() pdfPageLayout {
	return pdfPageLayout{
		paperSize:   "A4",
		orientation: "landscape",
		width:       pdfPageWidth,
		height:      pdfPageHeight,
	}
}

func normalizePDFPageLayout(
	paperSize string,
	orientation string,
) (pdfPageLayout, error) {
	paper := strings.ToUpper(strings.TrimSpace(paperSize))
	if paper == "" {
		paper = "A4"
	}
	width, height := 0.0, 0.0
	switch paper {
	case "A4":
		width, height = 595, 842
	case "A3":
		width, height = 842, 1191
	default:
		return pdfPageLayout{}, fmt.Errorf(
			"%w: 不支持的纸张尺寸 %q",
			errExportInvalid,
			paperSize,
		)
	}
	direction := strings.ToLower(strings.TrimSpace(orientation))
	if direction == "" {
		direction = "landscape"
	}
	switch direction {
	case "landscape":
		width, height = height, width
	case "portrait":
	default:
		return pdfPageLayout{}, fmt.Errorf(
			"%w: 不支持的纸张方向 %q",
			errExportInvalid,
			orientation,
		)
	}
	return pdfPageLayout{
		paperSize:   paper,
		orientation: direction,
		width:       width,
		height:      height,
	}, nil
}

func (m *Manager) buildSharedPDFExportArtifact(
	ctx context.Context,
	stream exportStreamer,
	shareID string,
	resourceID string,
	request exportRequest,
	layout pdfPageLayout,
) (exportArtifact, error) {
	var selected exportSelection
	var summary []string
	rows := make([][]any, 0)
	err := stream(
		ctx,
		shareID,
		resourceID,
		request,
		func(selection exportSelection, queryRows *sql.Rows) error {
			selected = selection
			summary = selection.summary.formattedRow()
			values := make([]any, len(selection.columns))
			destinations := make([]any, len(values))
			for index := range values {
				destinations[index] = &values[index]
			}
			for queryRows.Next() {
				if len(rows) >= maxQueryExportRows {
					return fmt.Errorf(
						"%w: PDF 单次最多导出 %d 行，请缩小筛选范围",
						errExportTooLarge,
						maxQueryExportRows,
					)
				}
				if err := queryRows.Scan(destinations...); err != nil {
					return fmt.Errorf("读取 PDF 导出数据: %w", err)
				}
				record := make([]any, len(values))
				for index, value := range values {
					record[index] = exportCSVValue(value)
				}
				rows = append(rows, record)
			}
			return queryRows.Err()
		},
	)
	if err != nil {
		return exportArtifact{}, err
	}
	columns := make([]string, len(selected.columns))
	for index, column := range selected.columns {
		columns[index] = column.Name
	}
	data, err := buildTablePDFWithLayoutAndSummary(
		selected.shareName,
		selected.datasetLabel,
		columns,
		rows,
		layout,
		summary,
	)
	if err != nil {
		return exportArtifact{}, err
	}
	return exportArtifact{
		filename: exportFilename(
			selected.shareName,
			selected.datasetLabel,
			".pdf",
		),
		contentType: "application/pdf",
		data:        data,
	}, nil
}

func renderStockTablePDF(options pdfTableRenderOptions) ([]byte, error) {
	fontData, err := loadSharePDFFont()
	if err != nil {
		return nil, err
	}
	return renderTablePDFWithFont(options, fontData)
}

func renderTablePDFWithFont(
	options pdfTableRenderOptions,
	fontData []byte,
) ([]byte, error) {
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{
		Unit: gopdf.UnitPT,
		PageSize: gopdf.Rect{
			W: options.pageWidth,
			H: options.pageHeight,
		},
	})
	pdf.AddPage()
	if err := pdf.AddTTFFontData(pdfFontFamily, fontData); err != nil {
		return nil, fmt.Errorf("%w: %w", errPDFFontUnavailable, err)
	}
	title := strings.TrimSpace(options.label)
	if title == "" {
		title = strings.TrimSpace(options.shareName)
	}
	if title == "" {
		title = "数据导出"
	}
	pdf.SetInfo(gopdf.PdfInfo{
		Title:        title,
		Author:       "DuckDB Report",
		Subject:      "局域网分享表格导出",
		Creator:      "DuckDB Report",
		Producer:     "gopdf",
		CreationDate: options.generatedAt,
	})

	bodySize := pdfBodyFontSize(len(options.columns))
	headerSize := bodySize
	lineHeight := bodySize * 1.32
	headerLineHeight := headerSize * 1.32
	availableWidth := options.pageWidth - 2*options.marginX
	widthRows := options.rows
	if len(options.summary) > 0 {
		widthRows = make([][]string, 0, len(options.rows)+1)
		widthRows = append(widthRows, options.rows...)
		widthRows = append(widthRows, options.summary)
	}
	widths := pdfColumnWidths(
		pdf,
		options.columns,
		widthRows,
		availableWidth,
		bodySize,
	)
	headerLines, err := measurePDFRow(
		pdf,
		options.columns,
		widths,
		headerSize,
		headerLineHeight,
		pdfCellPaddingX,
		pdfCellPaddingY,
		4,
	)
	if err != nil {
		return nil, fmt.Errorf("测量 PDF 表头: %w", err)
	}
	bodyRows := make([]pdfMeasuredRow, 0, len(options.rows))
	if len(options.rows) == 0 {
		emptyRow := make([]string, len(options.columns))
		emptyRow[0] = "没有符合条件的数据"
		measured, measureErr := measurePDFRow(
			pdf,
			emptyRow,
			widths,
			bodySize,
			lineHeight,
			pdfCellPaddingX,
			pdfCellPaddingY,
			pdfMaximumCellRows,
		)
		if measureErr != nil {
			return nil, fmt.Errorf("测量 PDF 空结果行: %w", measureErr)
		}
		bodyRows = append(bodyRows, measured)
	} else {
		for _, row := range options.rows {
			measured, measureErr := measurePDFRow(
				pdf,
				row,
				widths,
				bodySize,
				lineHeight,
				pdfCellPaddingX,
				pdfCellPaddingY,
				pdfMaximumCellRows,
			)
			if measureErr != nil {
				return nil, fmt.Errorf("测量 PDF 数据行: %w", measureErr)
			}
			bodyRows = append(bodyRows, measured)
		}
	}
	if len(options.summary) > 0 {
		measured, measureErr := measurePDFRow(
			pdf,
			options.summary,
			widths,
			bodySize,
			lineHeight,
			pdfCellPaddingX,
			pdfCellPaddingY,
			pdfMaximumCellRows,
		)
		if measureErr != nil {
			return nil, fmt.Errorf("测量 PDF 汇总行: %w", measureErr)
		}
		measured.summary = true
		bodyRows = append(bodyRows, measured)
	}
	pages := paginatePDFRows(
		bodyRows,
		headerLines.height,
		options.firstTableY,
		options.nextTableY,
		options.tableBottomY,
	)
	if err := drawPDFPages(
		pdf,
		options,
		title,
		widths,
		headerLines,
		pages,
		bodySize,
		headerSize,
		lineHeight,
		headerLineHeight,
	); err != nil {
		return nil, err
	}
	data, err := pdf.GetBytesPdfReturnErr()
	if err != nil {
		return nil, fmt.Errorf("写入 PDF: %w", err)
	}
	return data, nil
}

func pdfBodyFontSize(columnCount int) float64 {
	switch {
	case columnCount <= 4:
		return 9
	case columnCount <= 7:
		return 8.5
	case columnCount <= 10:
		return 8
	default:
		return 7
	}
}

func pdfColumnWidths(
	pdf *gopdf.GoPdf,
	columns []string,
	rows [][]string,
	availableWidth float64,
	fontSize float64,
) []float64 {
	if err := pdf.SetFont(pdfFontFamily, "", fontSize); err != nil {
		return equalPDFColumnWidths(len(columns), availableWidth)
	}
	weights := make([]float64, len(columns))
	totalWeight := 0.0
	sampleStep := max(1, len(rows)/200)
	for columnIndex, column := range columns {
		weight := pdfTextWeight(pdf, column, fontSize)
		for rowIndex := 0; rowIndex < len(rows); rowIndex += sampleStep {
			if len(rows[rowIndex]) <= columnIndex {
				continue
			}
			weight = max(weight, pdfTextWeight(pdf, rows[rowIndex][columnIndex], fontSize))
		}
		if len(rows) > 0 && len(rows[len(rows)-1]) > columnIndex {
			weight = max(
				weight,
				pdfTextWeight(pdf, rows[len(rows)-1][columnIndex], fontSize),
			)
		}
		weight = min(max(weight, 12), 180)
		weights[columnIndex] = weight
		totalWeight += weight
	}
	if totalWeight <= 0 {
		return equalPDFColumnWidths(len(columns), availableWidth)
	}
	minWidth := math.Min(36, availableWidth/float64(len(columns)))
	remaining := availableWidth - minWidth*float64(len(columns))
	widths := make([]float64, len(columns))
	for index, weight := range weights {
		widths[index] = minWidth + remaining*weight/totalWeight
	}
	return widths
}

func pdfTextWeight(pdf *gopdf.GoPdf, value string, fontSize float64) float64 {
	longest := 0.0
	for _, line := range strings.Split(strings.ReplaceAll(value, "\r\n", "\n"), "\n") {
		width, err := pdf.MeasureTextWidth(line)
		if err != nil {
			width = float64(utf8.RuneCountInString(line)) * fontSize
		}
		longest = max(longest, width)
	}
	return longest
}

func equalPDFColumnWidths(columnCount int, availableWidth float64) []float64 {
	widths := make([]float64, columnCount)
	if columnCount == 0 {
		return widths
	}
	width := availableWidth / float64(columnCount)
	for index := range widths {
		widths[index] = width
	}
	return widths
}

func measurePDFRow(
	pdf *gopdf.GoPdf,
	values []string,
	widths []float64,
	fontSize float64,
	lineHeight float64,
	paddingX float64,
	paddingY float64,
	maxLines int,
) (pdfMeasuredRow, error) {
	if err := pdf.SetFont(pdfFontFamily, "", fontSize); err != nil {
		return pdfMeasuredRow{}, err
	}
	row := pdfMeasuredRow{lines: make([][]string, len(widths))}
	if len(values) < len(widths) {
		values = append(values, make([]string, len(widths)-len(values))...)
	}
	maxLineCount := 1
	for index, width := range widths {
		lines, err := wrapPDFText(
			pdf,
			values[index],
			max(1, width-2*paddingX),
			maxLines,
		)
		if err != nil {
			return pdfMeasuredRow{}, err
		}
		row.lines[index] = lines
		maxLineCount = max(maxLineCount, len(lines))
	}
	row.height = max(
		16,
		float64(maxLineCount)*lineHeight+2*paddingY,
	)
	return row, nil
}

func wrapPDFText(
	pdf *gopdf.GoPdf,
	value string,
	width float64,
	maxLines int,
) ([]string, error) {
	normalized := strings.ReplaceAll(strings.ReplaceAll(value, "\r\n", "\n"), "\r", "\n")
	lines := make([]string, 0)
	for _, paragraph := range strings.Split(normalized, "\n") {
		if paragraph == "" {
			lines = append(lines, "")
			continue
		}
		wrapped, err := pdf.SplitText(paragraph, width)
		if errors.Is(err, gopdf.ErrEmptyString) {
			wrapped = []string{""}
		} else if err != nil {
			return nil, err
		}
		if len(wrapped) == 0 {
			wrapped = []string{""}
		}
		lines = append(lines, wrapped...)
	}
	if len(lines) == 0 {
		return []string{""}, nil
	}
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		lines[maxLines-1] = "…"
	}
	return lines, nil
}

func paginatePDFRows(
	rows []pdfMeasuredRow,
	headerHeight float64,
	firstTableY float64,
	nextTableY float64,
	tableBottomY float64,
) [][]pdfMeasuredRow {
	firstAvailable := tableBottomY - firstTableY - headerHeight
	nextAvailable := tableBottomY - nextTableY - headerHeight
	pages := [][]pdfMeasuredRow{{}}
	used := 0.0
	available := firstAvailable
	for _, row := range rows {
		if len(pages[len(pages)-1]) > 0 && used+row.height > available {
			pages = append(pages, []pdfMeasuredRow{})
			used = 0
			available = nextAvailable
		}
		pages[len(pages)-1] = append(pages[len(pages)-1], row)
		used += row.height
	}
	return pages
}

func drawPDFPages(
	pdf *gopdf.GoPdf,
	options pdfTableRenderOptions,
	title string,
	widths []float64,
	header pdfMeasuredRow,
	pages [][]pdfMeasuredRow,
	bodySize float64,
	headerSize float64,
	lineHeight float64,
	headerLineHeight float64,
) error {
	availableWidth := options.pageWidth - 2*options.marginX
	shareName := strings.TrimSpace(options.shareName)
	if shareName == "" {
		shareName = "数据分享"
	}
	metadata := fmt.Sprintf(
		"分享：%s · 共 %d 行 · 生成时间：%s",
		shareName,
		len(options.rows),
		options.generatedAt.Format("2006-01-02 15:04"),
	)
	for pageIndex, rows := range pages {
		if pageIndex > 0 {
			pdf.AddPage()
		}
		tableTop := options.firstTableY
		if err := pdf.SetFont(pdfFontFamily, "", 15); err != nil {
			return fmt.Errorf("设置 PDF 标题字体: %w", err)
		}
		pdf.SetTextColor(24, 36, 43)
		pdf.SetXY(options.marginX, 20)
		if err := pdf.CellWithOption(
			&gopdf.Rect{W: availableWidth, H: 22},
			title,
			gopdf.CellOption{Align: gopdf.Left | gopdf.Top},
		); err != nil {
			return fmt.Errorf("写入 PDF 标题: %w", err)
		}
		if pageIndex == 0 {
			if err := pdf.SetFont(pdfFontFamily, "", 8); err != nil {
				return fmt.Errorf("设置 PDF 元数据字体: %w", err)
			}
			pdf.SetTextColor(99, 113, 122)
			pdf.SetXY(options.marginX, 45)
			if err := pdf.CellWithOption(
				&gopdf.Rect{W: availableWidth, H: 14},
				metadata,
				gopdf.CellOption{Align: gopdf.Left | gopdf.Top},
			); err != nil {
				return fmt.Errorf("写入 PDF 元数据: %w", err)
			}
		} else {
			tableTop = options.nextTableY
			if err := pdf.SetFont(pdfFontFamily, "", 8); err != nil {
				return fmt.Errorf("设置 PDF 续页字体: %w", err)
			}
			pdf.SetTextColor(99, 113, 122)
			pdf.SetXY(options.pageWidth-options.marginX-80, 24)
			if err := pdf.CellWithOption(
				&gopdf.Rect{W: 80, H: 12},
				"续页",
				gopdf.CellOption{Align: gopdf.Right | gopdf.Top},
			); err != nil {
				return fmt.Errorf("写入 PDF 续页标记: %w", err)
			}
		}
		y := tableTop
		if err := drawPDFTableRow(
			pdf,
			options.marginX,
			y,
			widths,
			header,
			pdfFontFamily,
			headerSize,
			headerLineHeight,
			pdfRGB{R: 8, G: 127, B: 117},
			pdfRGB{R: 255, G: 255, B: 255},
			pdfRGB{R: 8, G: 127, B: 117},
		); err != nil {
			return fmt.Errorf("绘制 PDF 表头: %w", err)
		}
		y += header.height
		for rowIndex, row := range rows {
			background := pdfRGB{R: 255, G: 255, B: 255}
			if rowIndex%2 == 1 {
				background = pdfRGB{R: 247, G: 249, B: 250}
			}
			border := pdfRGB{R: 220, G: 228, B: 232}
			if row.summary {
				background = pdfRGB{R: 238, G: 243, B: 246}
				border = pdfRGB{R: 143, G: 162, B: 172}
			}
			if err := drawPDFTableRow(
				pdf,
				options.marginX,
				y,
				widths,
				row,
				pdfFontFamily,
				bodySize,
				lineHeight,
				background,
				pdfRGB{R: 24, G: 36, B: 43},
				border,
			); err != nil {
				return fmt.Errorf("绘制 PDF 数据行: %w", err)
			}
			y += row.height
		}
		if err := pdf.SetFont(pdfFontFamily, "", 7.5); err != nil {
			return fmt.Errorf("设置 PDF 页脚字体: %w", err)
		}
		pdf.SetTextColor(139, 151, 159)
		pdf.SetXY(options.marginX, options.pageHeight-24)
		footer := fmt.Sprintf(
			"第 %d / %d 页 · DuckDB Report 只读分享",
			pageIndex+1,
			len(pages),
		)
		if err := pdf.CellWithOption(
			&gopdf.Rect{W: availableWidth, H: 12},
			footer,
			gopdf.CellOption{Align: gopdf.Left | gopdf.Top},
		); err != nil {
			return fmt.Errorf("写入 PDF 页脚: %w", err)
		}
	}
	return nil
}

func drawPDFTableRow(
	pdf *gopdf.GoPdf,
	x float64,
	y float64,
	widths []float64,
	row pdfMeasuredRow,
	fontFamily string,
	fontSize float64,
	lineHeight float64,
	background pdfRGB,
	textColor pdfRGB,
	border pdfRGB,
) error {
	if err := pdf.SetFont(fontFamily, "", fontSize); err != nil {
		return err
	}
	currentX := x
	for columnIndex, width := range widths {
		pdf.SetFillColor(background.R, background.G, background.B)
		pdf.SetStrokeColor(border.R, border.G, border.B)
		pdf.SetLineWidth(0.45)
		pdf.RectFromUpperLeftWithStyle(currentX, y, width, row.height, "FD")
		pdf.SetTextColor(textColor.R, textColor.G, textColor.B)
		lines := []string{""}
		if columnIndex < len(row.lines) {
			lines = row.lines[columnIndex]
		}
		for lineIndex, line := range lines {
			pdf.SetXY(
				currentX+pdfCellPaddingX,
				y+pdfCellPaddingY+float64(lineIndex)*lineHeight,
			)
			if line == "" {
				continue
			}
			if err := pdf.CellWithOption(
				&gopdf.Rect{
					W: max(1, width-2*pdfCellPaddingX),
					H: lineHeight,
				},
				line,
				gopdf.CellOption{Align: gopdf.Left | gopdf.Top},
			); err != nil {
				return err
			}
		}
		currentX += width
	}
	return nil
}

func loadSharePDFFont() ([]byte, error) {
	explicit := strings.TrimSpace(os.Getenv("DUCKDB_REPORT_SHARE_PDF_FONT"))
	if explicit != "" {
		data, err := readSharePDFFontFile(explicit)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errPDFFontUnavailable, err)
		}
		return data, nil
	}
	for _, candidate := range sharePDFFontCandidates() {
		data, err := readSharePDFFontFile(candidate)
		if err == nil {
			return data, nil
		}
	}
	return nil, fmt.Errorf(
		"%w: 未找到可用的 TrueType 中文字体，可通过 DUCKDB_REPORT_SHARE_PDF_FONT 指定字体文件",
		errPDFFontUnavailable,
	)
}

func sharePDFFontCandidates() []string {
	candidates := []string{
		"/System/Library/Fonts/Supplemental/Arial Unicode.ttf",
		"/Library/Fonts/Arial Unicode.ttf",
		`C:\Windows\Fonts\simhei.ttf`,
		`C:\Windows\Fonts\simsun.ttf`,
		`C:\Windows\Fonts\Deng.ttf`,
		"/usr/share/fonts/truetype/droid/DroidSansFallbackFull.ttf",
		"/usr/share/fonts/truetype/arphic/uming.ttf",
	}
	switch runtime.GOOS {
	case "darwin":
		candidates = append(candidates,
			"/System/Library/Fonts/Hiragino Sans GB.ttc",
			"/System/Library/Fonts/STHeiti Light.ttc",
		)
	case "windows":
		candidates = append(candidates,
			`C:\Windows\Fonts\msyh.ttc`,
			`C:\Windows\Fonts\simsun.ttc`,
		)
	case "linux":
		candidates = append(candidates,
			"/usr/share/fonts/truetype/wqy/wqy-microhei.ttc",
			"/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc",
			"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
		)
	}
	return candidates
}

func readSharePDFFontFile(path string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	if len(data) >= 4 && string(data[:4]) == "ttcf" {
		return extractTrueTypeFromCollection(data)
	}
	if len(data) >= 4 && string(data[:4]) == "OTTO" {
		return nil, errors.New("不支持 CFF/OpenType 字体，请指定 TrueType 字体")
	}
	if len(data) < 12 {
		return nil, errors.New("字体文件无效")
	}
	return data, nil
}

func extractTrueTypeFromCollection(data []byte) ([]byte, error) {
	if len(data) < 16 || string(data[:4]) != "ttcf" {
		return nil, errors.New("TTC 字体文件无效")
	}
	fontCount := binary.BigEndian.Uint32(data[8:12])
	if fontCount == 0 {
		return nil, errors.New("TTC 字体集合为空")
	}
	fontOffset := int(binary.BigEndian.Uint32(data[12:16]))
	if fontOffset < 0 || fontOffset+12 > len(data) {
		return nil, errors.New("TTC 字体偏移无效")
	}
	sfntVersion := data[fontOffset : fontOffset+4]
	if string(sfntVersion) == "OTTO" {
		return nil, errors.New("不支持 CFF/OpenType 字体，请指定 TrueType 字体")
	}
	tableCount := int(binary.BigEndian.Uint16(data[fontOffset+4 : fontOffset+6]))
	if tableCount <= 0 || fontOffset+12+tableCount*16 > len(data) {
		return nil, errors.New("TTC 字体表目录无效")
	}
	directorySize := 12 + tableCount*16
	result := make([]byte, directorySize)
	copy(result[:4], sfntVersion)
	entrySelector := uint16(math.Floor(math.Log2(float64(tableCount))))
	searchRange := uint16(1<<entrySelector) * 16
	rangeShift := uint16(tableCount)*16 - searchRange
	binary.BigEndian.PutUint16(result[4:6], uint16(tableCount))
	binary.BigEndian.PutUint16(result[6:8], searchRange)
	binary.BigEndian.PutUint16(result[8:10], entrySelector)
	binary.BigEndian.PutUint16(result[10:12], rangeShift)
	for index := 0; index < tableCount; index++ {
		recordSource := fontOffset + 12 + index*16
		tableOffset := int(binary.BigEndian.Uint32(
			data[recordSource+8 : recordSource+12],
		))
		tableLength := int(binary.BigEndian.Uint32(
			data[recordSource+12 : recordSource+16],
		))
		if tableOffset < 0 || tableLength < 0 ||
			tableOffset+tableLength > len(data) {
			return nil, errors.New("TTC 字体表超出文件范围")
		}
		for len(result)%4 != 0 {
			result = append(result, 0)
		}
		outputOffset := len(result)
		result = append(result, data[tableOffset:tableOffset+tableLength]...)
		recordTarget := 12 + index*16
		copy(result[recordTarget:recordTarget+4], data[recordSource:recordSource+4])
		copy(result[recordTarget+4:recordTarget+8], data[recordSource+4:recordSource+8])
		copy(result[recordTarget+8:recordTarget+12], data[recordSource+8:recordSource+12])
		binary.BigEndian.PutUint32(
			result[recordTarget+8:recordTarget+12],
			uint32(outputOffset),
		)
		binary.BigEndian.PutUint32(
			result[recordTarget+12:recordTarget+16],
			uint32(tableLength),
		)
	}
	return result, nil
}
