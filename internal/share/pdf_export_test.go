package share

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"golang.org/x/image/font/gofont/goregular"
)

func TestRenderTablePDFWithFontPaginatesRows(t *testing.T) {
	t.Parallel()
	rows := make([][]string, 140)
	for index := range rows {
		rows[index] = []string{
			"CRCCRE-JT-JTZB-G-2023-0001",
			"研究业务",
			"A long project name that wraps onto more than one line inside the PDF table cell",
		}
	}
	data, err := renderTablePDFWithFont(
		pdfTableRenderOptions{
			shareName:    "Contract Share",
			label:        "Contract Detail",
			generatedAt:  time.Date(2026, 12, 26, 10, 30, 0, 0, time.UTC),
			columns:      []string{"Contract", "Business", "Project"},
			rows:         rows,
			pageWidth:    pdfPageWidth,
			pageHeight:   pdfPageHeight,
			marginX:      pdfMarginX,
			firstTableY:  pdfFirstTableTop,
			nextTableY:   pdfNextTableTop,
			tableBottomY: pdfTableBottom,
		},
		goregular.TTF,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatalf("PDF header = %q", data[:min(len(data), 8)])
	}
	pages := regexp.MustCompile(`/Type\s*/Page(?:[^s]|$)`).FindAll(data, -1)
	if len(pages) < 2 {
		t.Fatalf("PDF page count = %d, want multiple pages", len(pages))
	}
}

func TestBuildTablePDFUsesSystemCJKFont(t *testing.T) {
	if _, err := loadSharePDFFont(); err != nil {
		t.Skipf("no system CJK PDF font: %v", err)
	}
	data, err := buildTablePDF(
		"合同分享",
		"合同分类查询",
		[]string{"合同编号", "业务类型", "项目名称"},
		[][]any{
			{"CRCCRE-JT-JTZB-G-2023-0001", "研究业务", "重点城市更新项目"},
			{"CRCCRE-SJ-YJ-2024-0026", "施工业务", "低碳建筑示范项目"},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatalf("PDF header = %q", data[:min(len(data), 8)])
	}
}

func TestBuildTablePDFValidatesRows(t *testing.T) {
	t.Parallel()
	if _, err := buildTablePDF("share", "label", nil, nil); err == nil {
		t.Fatal("PDF export accepted empty columns")
	}
	if _, err := buildTablePDF(
		"share",
		"label",
		[]string{"a", "b"},
		[][]any{{"only-one"}},
	); err == nil {
		t.Fatal("PDF export accepted a row with the wrong column count")
	}
	if _, err := buildTablePDFWithLayoutAndSummary(
		"share",
		"label",
		[]string{"a", "b"},
		nil,
		defaultPDFPageLayout(),
		[]string{"summary"},
	); err == nil {
		t.Fatal("PDF export accepted a summary row with the wrong column count")
	}
}

func TestRenderTablePDFWithFontDrawsSummaryRow(t *testing.T) {
	t.Parallel()
	data, err := renderTablePDFWithFont(
		pdfTableRenderOptions{
			shareName:    "Contract Share",
			label:        "Contract Detail",
			generatedAt:  time.Date(2026, 12, 28, 10, 30, 0, 0, time.UTC),
			columns:      []string{"Customer", "Amount"},
			rows:         [][]string{{"Alice", "125.5"}},
			summary:      []string{"汇总 · 非空 1", "合计 125.5"},
			pageWidth:    pdfPageWidth,
			pageHeight:   pdfPageHeight,
			marginX:      pdfMarginX,
			firstTableY:  pdfFirstTableTop,
			nextTableY:   pdfNextTableTop,
			tableBottomY: pdfTableBottom,
		},
		goregular.TTF,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatalf("PDF header = %q", data[:min(len(data), 8)])
	}
}

func TestNormalizePDFPageLayout(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		paperSize   string
		orientation string
		wantWidth   float64
		wantHeight  float64
		wantErr     bool
	}{
		{
			name:       "defaults to A4 landscape",
			wantWidth:  pdfPageWidth,
			wantHeight: pdfPageHeight,
		},
		{
			name:        "A4 portrait",
			paperSize:   "a4",
			orientation: "portrait",
			wantWidth:   595,
			wantHeight:  842,
		},
		{
			name:        "A3 landscape",
			paperSize:   "A3",
			orientation: "landscape",
			wantWidth:   1191,
			wantHeight:  842,
		},
		{
			name:        "A3 portrait",
			paperSize:   "A3",
			orientation: "portrait",
			wantWidth:   842,
			wantHeight:  1191,
		},
		{
			name:        "invalid paper",
			paperSize:   "A5",
			orientation: "landscape",
			wantErr:     true,
		},
		{
			name:        "invalid orientation",
			paperSize:   "A4",
			orientation: "diagonal",
			wantErr:     true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			layout, err := normalizePDFPageLayout(
				test.paperSize,
				test.orientation,
			)
			if test.wantErr {
				if err == nil {
					t.Fatalf("normalizePDFPageLayout() = %#v, want error", layout)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if layout.width != test.wantWidth || layout.height != test.wantHeight {
				t.Fatalf(
					"page size = %.0fx%.0f, want %.0fx%.0f",
					layout.width,
					layout.height,
					test.wantWidth,
					test.wantHeight,
				)
			}
		})
	}
}

func writeTestPDFFont(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test-font.ttf")
	if err := os.WriteFile(path, goregular.TTF, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
