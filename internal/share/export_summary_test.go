package share

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"strings"
	"testing"

	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/xuri/excelize/v2"
)

func TestBuildExportSummaryFormatsColumnsLikeSharedTableFooter(t *testing.T) {
	columns := []model.ShareColumn{
		{Name: "id", Type: "INTEGER"},
		{Name: "customer", Type: "VARCHAR"},
		{Name: "amount", Type: "DECIMAL(10, 2)"},
		{Name: "completion_rate", Type: "DOUBLE"},
		{Name: "average_score", Type: "DOUBLE"},
	}
	summaries := []columnSummary{
		{Column: "id", Count: 4, NumericCount: 4, Sum: 10},
		{Column: "customer", Count: 3},
		{Column: "amount", Count: 3, NumericCount: 3, Sum: 1234567.5},
		{Column: "completion_rate", Count: 3, NumericCount: 3, Avg: 98.5},
		{Column: "average_score", Count: 3, NumericCount: 0},
	}

	got := buildExportSummary(
		4,
		columns,
		summaries,
		exportSummaryUnitRaw,
	).formattedRow()
	want := []string{
		"汇总 · 非空 4",
		"非空 3",
		"合计 1,234,567.5",
		"均值 98.5",
		"均值 —",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("summary row = %#v, want %#v", got, want)
	}
}

func TestBuildExportSummaryUsesSelectedUnitForTotals(t *testing.T) {
	columns := []model.ShareColumn{
		{Name: "amount", Type: "DECIMAL(18, 2)"},
		{Name: "completion_rate", Type: "DOUBLE"},
	}
	summaries := []columnSummary{
		{Column: "amount", Count: 3, NumericCount: 3, Sum: 1234567.5},
		{Column: "completion_rate", Count: 3, NumericCount: 3, Avg: 98.5},
	}
	tests := []struct {
		name       string
		unit       exportSummaryUnit
		wantAmount string
	}{
		{
			name:       "raw",
			unit:       exportSummaryUnitRaw,
			wantAmount: "合计 1,234,567.5",
		},
		{
			name:       "wan",
			unit:       exportSummaryUnitWan,
			wantAmount: "合计（万） 123.46",
		},
		{
			name:       "yi",
			unit:       exportSummaryUnitYi,
			wantAmount: "合计（亿） 0.01",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := buildExportSummary(3, columns, summaries, test.unit).formattedRow()
			if len(got) != 2 ||
				got[0] != "汇总 · "+test.wantAmount ||
				got[1] != "均值 98.5" {
				t.Fatalf("summary row = %#v", got)
			}
		})
	}
}

func TestNormalizeExportSummaryUnitRejectsUnknownUnit(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"raw", "原值", "wan", "万", "yi", "亿", ""} {
		if _, err := normalizeExportSummaryUnit(value); err != nil {
			t.Errorf("normalizeExportSummaryUnit(%q) = %v", value, err)
		}
	}
	if _, err := normalizeExportSummaryUnit("million"); err == nil {
		t.Fatal("unknown summary unit must be rejected")
	}
}

func TestShareDatasetExcelExportIncludesOptionalSummaryRow(t *testing.T) {
	fixture := newShareFixture(t)
	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name:  "汇总导出",
		RunID: fixture.runID,
		Datasets: []model.ShareDatasetSelection{
			{Schema: "main", Name: "orders"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	request := exportRequest{
		Format:         "xlsx",
		Search:         "ali",
		Columns:        []string{"customer", "amount", "completion_rate"},
		IncludeSummary: false,
	}

	artifact, err := fixture.manager.buildDatasetExportArtifact(
		context.Background(),
		saved.ID,
		saved.Datasets[0].ID,
		request,
		"xlsx",
		defaultPDFPageLayout(),
	)
	if err != nil {
		t.Fatal(err)
	}
	rows := readTestWorkbookRows(t, artifact.data)
	if len(rows) != 3 {
		t.Fatalf("Excel rows without summary = %#v", rows)
	}

	request.IncludeSummary = true
	artifact, err = fixture.manager.buildDatasetExportArtifact(
		context.Background(),
		saved.ID,
		saved.Datasets[0].ID,
		request,
		"xlsx",
		defaultPDFPageLayout(),
	)
	if err != nil {
		t.Fatal(err)
	}
	rows = readTestWorkbookRows(t, artifact.data)
	wantSummary := []string{
		"汇总 · 非空 2",
		"合计 167.5",
		"均值 87.75",
	}
	if len(rows) != 4 || strings.Join(rows[3], ",") != strings.Join(wantSummary, ",") {
		t.Fatalf("Excel rows with summary = %#v", rows)
	}

	request.SummaryUnit = "wan"
	artifact, err = fixture.manager.buildDatasetExportArtifact(
		context.Background(),
		saved.ID,
		saved.Datasets[0].ID,
		request,
		"xlsx",
		defaultPDFPageLayout(),
	)
	if err != nil {
		t.Fatal(err)
	}
	rows = readTestWorkbookRows(t, artifact.data)
	if rows[3][1] != "合计（万） 0.02" || rows[3][2] != "均值 87.75" {
		t.Fatalf("Excel summary with wan unit = %#v", rows[3])
	}

	request.Format = "csv"
	artifact, err = fixture.manager.buildDatasetExportArtifact(
		context.Background(),
		saved.ID,
		saved.Datasets[0].ID,
		request,
		"csv",
		defaultPDFPageLayout(),
	)
	if err != nil {
		t.Fatal(err)
	}
	csvRows, err := csv.NewReader(bytes.NewReader(
		bytes.TrimPrefix(artifact.data, []byte{0xEF, 0xBB, 0xBF}),
	)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(csvRows) != 3 {
		t.Fatalf("CSV export must not include the optional summary row: %#v", csvRows)
	}
}

func TestShareQueryResultExcelExportIncludesOptionalSummaryRow(t *testing.T) {
	fixture := newShareFixture(t)
	if err := fixture.store.SaveQueryPages([]model.QueryPage{{
		ID:      "qry_summary_export",
		Name:    "汇总查询",
		SQL:     `SELECT id, customer, amount, completion_rate FROM orders ORDER BY id`,
		MaxRows: 20,
	}}); err != nil {
		t.Fatal(err)
	}
	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name:     "查询汇总导出",
		QueryIDs: []string{"qry_summary_export"},
	})
	if err != nil {
		t.Fatal(err)
	}
	initial, err := fixture.manager.runSharedQuery(
		context.Background(),
		saved.ID,
		"qry_summary_export",
		shareQueryRequest{},
	)
	if err != nil {
		t.Fatal(err)
	}
	identity := accessIdentity{ShareID: saved.ID}
	artifact, err := fixture.manager.buildSharedExportArtifact(
		context.Background(),
		func(
			ctx context.Context,
			_ string,
			resourceID string,
			request exportRequest,
			consume func(exportSelection, *sql.Rows) error,
		) error {
			return fixture.manager.streamQueryResultExport(
				ctx,
				identity,
				resourceID,
				request,
				consume,
			)
		},
		saved.ID,
		initial.ResultID,
		exportRequest{
			Format:         "xlsx",
			Columns:        []string{"id", "customer", "amount", "completion_rate"},
			IncludeSummary: true,
		},
		"xlsx",
		defaultPDFPageLayout(),
	)
	if err != nil {
		t.Fatal(err)
	}
	rows := readTestWorkbookRows(t, artifact.data)
	wantSummary := []string{
		"汇总 · 非空 4",
		"非空 4",
		"合计 547.5",
		"均值 98.5",
	}
	if len(rows) != 6 || strings.Join(rows[5], ",") != strings.Join(wantSummary, ",") {
		t.Fatalf("query result Excel rows with summary = %#v", rows)
	}
}

func readTestWorkbookRows(t *testing.T, data []byte) [][]string {
	t.Helper()
	workbook, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer workbook.Close()
	rows, err := workbook.GetRows("数据")
	if err != nil {
		t.Fatal(err)
	}
	return rows
}
