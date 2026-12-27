package share

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

func TestSharedQueryUsesIsolatedSnapshotAndRefresh(t *testing.T) {
	fixture := newShareFixture(t)
	if err := fixture.store.SaveQueryPages([]model.QueryPage{
		{
			ID:   "qry_customers",
			Name: "客户查询",
			SQL: `
				SELECT customer, amount
				FROM orders
				WHERE customer = $customer
				ORDER BY id
			`,
			Parameters: []model.QueryPageParameter{
				{
					Key:      "customer",
					Label:    "客户",
					Type:     model.QueryParamText,
					Required: true,
				},
			},
			MaxRows: 100,
		},
	}); err != nil {
		t.Fatal(err)
	}
	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name:     "穿透查询",
		QueryIDs: []string{"qry_customers"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Queries) != 1 || saved.Queries[0].ID != "qry_customers" ||
		len(saved.Datasets) != 0 {
		t.Fatalf("saved query share = %#v", saved)
	}
	if _, err := fixture.database.Query(
		context.Background(),
		`INSERT INTO orders VALUES (5, 'Dana', 99.00, 'paid', '90%')`,
		10,
	); err != nil {
		t.Fatal(err)
	}

	result, err := fixture.manager.runSharedQuery(
		context.Background(),
		saved.ID,
		"qry_customers",
		shareQueryRequest{Params: map[string]string{"customer": "Dana"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.RowCount != 0 {
		t.Fatalf("shared query unexpectedly read live workspace rows: %#v", result.Rows)
	}
	if _, err := fixture.manager.runSharedQuery(
		context.Background(),
		saved.ID,
		"qry_customers",
		shareQueryRequest{},
	); !errors.Is(err, errInvalidQuery) {
		t.Fatalf("missing parameter error = %v, want invalid query", err)
	}

	refreshed, err := fixture.manager.RefreshShareData(context.Background(), saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if refreshed.DataUpdatedAt == saved.DataUpdatedAt || len(refreshed.Queries) != 1 {
		t.Fatalf("refreshed share = %#v", refreshed)
	}
	result, err = fixture.manager.runSharedQuery(
		context.Background(),
		saved.ID,
		"qry_customers",
		shareQueryRequest{Params: map[string]string{"customer": "Dana"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.RowCount != 1 || fmt.Sprint(result.Rows[0][0]) != "Dana" {
		t.Fatalf("refreshed shared query = %#v", result)
	}
}

func TestSharedQueryMaterializesDistinctOptions(t *testing.T) {
	fixture := newShareFixture(t)
	if err := fixture.store.SaveQueryPages([]model.QueryPage{
		{
			ID:   "qry_status",
			Name: "按状态查询",
			SQL:  `SELECT id, customer FROM orders WHERE status = $status ORDER BY id`,
			Parameters: []model.QueryPageParameter{
				{
					Key:          "status",
					Label:        "状态",
					Type:         model.QueryParamSelect,
					Required:     true,
					DefaultValue: "paid",
					OptionSource: model.QueryParamOptionDistinct,
					OptionColumn: "orders.status",
				},
			},
			MaxRows: 100,
		},
	}); err != nil {
		t.Fatal(err)
	}
	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name:     "状态穿透",
		QueryIDs: []string{"qry_status"},
	})
	if err != nil {
		t.Fatal(err)
	}
	options := saved.Queries[0].Parameters[0].Options
	if fmt.Sprint(options) != "[paid pending]" {
		t.Fatalf("materialized distinct options = %#v", options)
	}
	result, err := fixture.manager.runSharedQuery(
		context.Background(),
		saved.ID,
		"qry_status",
		shareQueryRequest{Params: map[string]string{"status": "pending"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.RowCount != 1 || fmt.Sprint(result.Rows[0][1]) != "Bob" {
		t.Fatalf("shared distinct query result = %#v", result)
	}

	if _, err := fixture.database.Query(
		context.Background(),
		`INSERT INTO orders VALUES (5, 'Dana', 99.00, 'refund', '90%')`,
		10,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.manager.runSharedQuery(
		context.Background(),
		saved.ID,
		"qry_status",
		shareQueryRequest{Params: map[string]string{"status": "refund"}},
	); !errors.Is(err, errInvalidQuery) {
		t.Fatalf("shared snapshot accepted new live option: %v", err)
	}
	refreshed, err := fixture.manager.RefreshShareData(context.Background(), saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(refreshed.Queries[0].Parameters[0].Options) != "[paid pending refund]" {
		t.Fatalf("refreshed distinct options = %#v", refreshed.Queries[0].Parameters[0].Options)
	}
}

func TestSharedQuerySupportsAttachedCatalogAndWorkspaceQualification(t *testing.T) {
	fixture := newShareFixture(t)
	attachExternalOrders(t, fixture)
	if err := fixture.store.SaveQueryPages([]model.QueryPage{
		{
			ID:   "qry_external_join",
			Name: "外部订单关联",
			SQL: `
				SELECT w.customer, e.amount
				FROM workspace.main.orders AS w
				JOIN external_source.main.external_orders AS e USING (id)
				ORDER BY w.id
			`,
			MaxRows: 100,
		},
	}); err != nil {
		t.Fatal(err)
	}
	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name:     "外部 catalog 查询",
		QueryIDs: []string{"qry_external_join"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(queryDatabasePath(fixture.manager.shareDataDir(saved.ID))); err != nil {
		t.Fatalf("workspace query snapshot is missing: %v", err)
	}
	result, err := fixture.manager.runSharedQuery(
		context.Background(),
		saved.ID,
		"qry_external_join",
		shareQueryRequest{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.RowCount != 2 {
		t.Fatalf("shared external join rows = %#v, want 2", result.Rows)
	}

	if _, err := fixture.database.Query(context.Background(), `
		INSERT INTO orders VALUES (5, 'Dana', 99.00, 'paid', '90%');
		INSERT INTO external_source.main.external_orders VALUES (5, 50.5);
	`, 10); err != nil {
		t.Fatal(err)
	}
	result, err = fixture.manager.runSharedQuery(
		context.Background(),
		saved.ID,
		"qry_external_join",
		shareQueryRequest{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.RowCount != 2 {
		t.Fatalf("shared query observed live external changes: %#v", result.Rows)
	}

	if _, err := fixture.manager.RefreshShareData(context.Background(), saved.ID); err != nil {
		t.Fatal(err)
	}
	result, err = fixture.manager.runSharedQuery(
		context.Background(),
		saved.ID,
		"qry_external_join",
		shareQueryRequest{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.RowCount != 3 {
		t.Fatalf("refreshed shared query rows = %#v, want 3", result.Rows)
	}
}

func TestSharedQueryHTTPAPI(t *testing.T) {
	fixture := newShareFixture(t)
	if err := fixture.store.SaveQueryPages([]model.QueryPage{
		{
			ID:   "qry_orders",
			Name: "订单查询",
			SQL:  `SELECT id, customer FROM orders WHERE customer = $customer ORDER BY id`,
			Parameters: []model.QueryPageParameter{
				{
					Key:      "customer",
					Label:    "客户",
					Type:     model.QueryParamText,
					Required: true,
				},
			},
			MaxRows: 50,
		},
	}); err != nil {
		t.Fatal(err)
	}
	fixture.start(t)
	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name:     "订单接口",
		QueryIDs: []string{"qry_orders"},
	})
	if err != nil {
		t.Fatal(err)
	}
	link, err := fixture.manager.AddRecipient(model.AddShareRecipientRequest{
		ShareID: saved.ID,
		Name:    "API 用户",
	})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(link.URL)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(parsed.Fragment, "t=")
	base := "http://" + parsed.Host

	metaRequest, err := http.NewRequest(
		http.MethodGet,
		base+"/api/v1/shares/"+saved.ID+"/meta",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	metaRequest.Header.Set("Authorization", "Bearer "+token)
	metaResponse, err := http.DefaultClient.Do(metaRequest)
	if err != nil {
		t.Fatal(err)
	}
	defer metaResponse.Body.Close()
	var meta shareMeta
	if err := json.NewDecoder(metaResponse.Body).Decode(&meta); err != nil {
		t.Fatal(err)
	}
	if len(meta.Queries) != 1 || meta.Queries[0].Name != "订单查询" ||
		len(meta.Queries[0].Parameters) != 1 {
		t.Fatalf("share query meta = %#v", meta.Queries)
	}

	body, err := json.Marshal(shareQueryRequest{
		Params: map[string]string{"customer": "Alice"},
	})
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(
		http.MethodPost,
		base+"/api/v1/shares/"+saved.ID+"/queries/qry_orders/run",
		bytes.NewReader(body),
	)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("query API status = %d", response.StatusCode)
	}
	var result shareQueryResponse
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.RowCount != 1 || fmt.Sprint(result.Rows[0][1]) != "Alice" {
		t.Fatalf("query API result = %#v", result)
	}
	if result.ResultID == "" {
		t.Fatal("query API did not return a result identifier")
	}
	filterBody, err := json.Marshal(queryRequest{
		Page:     1,
		PageSize: 50,
		Filters: []queryFilter{
			{Column: "customer", Operator: "eq", Value: "Bob"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	filterRequest, err := http.NewRequest(
		http.MethodPost,
		base+"/api/v1/shares/"+saved.ID+"/query-results/"+
			result.ResultID+"/query",
		bytes.NewReader(filterBody),
	)
	if err != nil {
		t.Fatal(err)
	}
	filterRequest.Header.Set("Authorization", "Bearer "+token)
	filterRequest.Header.Set("Content-Type", "application/json")
	filterResponse, err := http.DefaultClient.Do(filterRequest)
	if err != nil {
		t.Fatal(err)
	}
	defer filterResponse.Body.Close()
	if filterResponse.StatusCode != http.StatusOK {
		t.Fatalf("query result filter status = %d", filterResponse.StatusCode)
	}
	var filtered queryResponse
	if err := json.NewDecoder(filterResponse.Body).Decode(&filtered); err != nil {
		t.Fatal(err)
	}
	if filtered.Total != 0 || len(filtered.Rows) != 0 {
		t.Fatalf("server-filtered query API result = %#v", filtered)
	}

	exportBody, err := json.Marshal(exportRequest{
		Format:   "csv",
		Delivery: "file",
		Filters: []queryFilter{
			{Column: "customer", Operator: "eq", Value: "Alice"},
		},
		Columns: []string{"customer"},
	})
	if err != nil {
		t.Fatal(err)
	}
	exportRequestHTTP, err := http.NewRequest(
		http.MethodPost,
		base+"/api/v1/shares/"+saved.ID+"/query-results/"+
			result.ResultID+"/export",
		bytes.NewReader(exportBody),
	)
	if err != nil {
		t.Fatal(err)
	}
	exportRequestHTTP.Header.Set("Authorization", "Bearer "+token)
	exportRequestHTTP.Header.Set("Content-Type", "application/json")
	exportResponse, err := http.DefaultClient.Do(exportRequestHTTP)
	if err != nil {
		t.Fatal(err)
	}
	defer exportResponse.Body.Close()
	if exportResponse.StatusCode != http.StatusOK {
		t.Fatalf("query result export status = %d", exportResponse.StatusCode)
	}
	exportedCSV, err := io.ReadAll(exportResponse.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(exportedCSV), "Alice") ||
		strings.Contains(string(exportedCSV), "Bob") {
		t.Fatalf("query result export CSV = %q", exportedCSV)
	}
}

func TestSharedQueryRejectsUnsafeSQL(t *testing.T) {
	fixture := newShareFixture(t)
	if err := fixture.store.SaveQueryPages([]model.QueryPage{
		{ID: "qry_write", Name: "写入", SQL: "DELETE FROM orders", MaxRows: 50},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name:     "危险查询",
		QueryIDs: []string{"qry_write"},
	}); err == nil {
		t.Fatal("unsafe shared query must be rejected")
	}
}

func TestSharedTableExport(t *testing.T) {
	t.Setenv("DUCKDB_REPORT_SHARE_PDF_FONT", writeTestPDFFont(t))
	fixture := newShareFixture(t)
	fixture.start(t)
	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name: "导出测试",
		Datasets: []model.ShareDatasetSelection{
			{Schema: "main", Name: "orders"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	link, err := fixture.manager.AddRecipient(model.AddShareRecipientRequest{
		ShareID: saved.ID,
		Name:    "导出用户",
	})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(link.URL)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(parsed.Fragment, "t=")
	base := "http://" + parsed.Host

	for _, format := range []string{"csv", "xlsx", "pdf"} {
		body, err := json.Marshal(tableExportRequest{
			Format:  format,
			Label:   "下钻结果",
			Columns: []string{"名称", "金额"},
			Rows: [][]any{
				{"A", 123.45},
				{"B", nil},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		request, err := http.NewRequest(
			http.MethodPost,
			base+"/api/v1/shares/"+saved.ID+"/exports/table",
			bytes.NewReader(body),
		)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("Content-Type", "application/json")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		data, readErr := io.ReadAll(response.Body)
		response.Body.Close()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if response.StatusCode != http.StatusOK || len(data) == 0 {
			t.Fatalf("%s export status=%d length=%d", format, response.StatusCode, len(data))
		}
		switch format {
		case "csv":
			content := strings.TrimPrefix(string(data), "\uFEFF")
			if !strings.Contains(content, "名称,金额") || !strings.Contains(content, "A,123.45") {
				t.Fatalf("CSV export = %q", content)
			}
		case "xlsx":
			if !bytes.HasPrefix(data, []byte("PK")) {
				t.Fatalf("XLSX export did not contain a ZIP header: %q", data[:min(len(data), 8)])
			}
		case "pdf":
			if !bytes.HasPrefix(data, []byte("%PDF-")) {
				t.Fatalf("PDF export did not contain a PDF header: %q", data[:min(len(data), 8)])
			}
		}
	}

	ticketPayload, err := json.Marshal(tableExportRequest{
		Format:      "pdf",
		Delivery:    "ticket",
		PaperSize:   "A3",
		Orientation: "portrait",
		Label:       "下钻结果",
		Columns:     []string{"名称", "金额"},
		Rows: [][]any{
			{"A", 123.45},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ticketRequest, err := http.NewRequest(
		http.MethodPost,
		base+"/api/v1/shares/"+saved.ID+"/exports/table",
		bytes.NewReader(ticketPayload),
	)
	if err != nil {
		t.Fatal(err)
	}
	ticketRequest.Header.Set("Authorization", "Bearer "+token)
	ticketRequest.Header.Set("Content-Type", "application/json")
	ticketResponse, err := http.DefaultClient.Do(ticketRequest)
	if err != nil {
		t.Fatal(err)
	}
	defer ticketResponse.Body.Close()
	if ticketResponse.StatusCode != http.StatusOK {
		t.Fatalf("export ticket status = %d", ticketResponse.StatusCode)
	}
	var ticket exportTicketResponse
	if err := json.NewDecoder(ticketResponse.Body).Decode(&ticket); err != nil {
		t.Fatal(err)
	}
	if ticket.URL == "" || !strings.HasSuffix(ticket.Filename, ".pdf") {
		t.Fatalf("export ticket = %#v", ticket)
	}
	downloadRequest, err := http.NewRequest(
		http.MethodGet,
		base+ticket.URL,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	downloadRequest.Header.Set("Authorization", "Bearer "+token)
	downloadResponse, err := http.DefaultClient.Do(downloadRequest)
	if err != nil {
		t.Fatal(err)
	}
	defer downloadResponse.Body.Close()
	downloadedPDF, err := io.ReadAll(downloadResponse.Body)
	if err != nil {
		t.Fatal(err)
	}
	if downloadResponse.StatusCode != http.StatusOK ||
		downloadResponse.Header.Get("Content-Type") != "application/pdf" ||
		!strings.Contains(downloadResponse.Header.Get("Content-Disposition"), "attachment") ||
		!strings.Contains(downloadResponse.Header.Get("Content-Disposition"), "duckdb-share-export.pdf") ||
		!strings.Contains(downloadResponse.Header.Get("Content-Disposition"), "filename*=utf-8''") ||
		!bytes.HasPrefix(downloadedPDF, []byte("%PDF-")) ||
		!bytes.Contains(downloadedPDF, []byte("/MediaBox [ 0 0 842.00 1191.00 ]")) {
		t.Fatalf(
			"ticketed PDF status=%d type=%q disposition=%q body=%q",
			downloadResponse.StatusCode,
			downloadResponse.Header.Get("Content-Type"),
			downloadResponse.Header.Get("Content-Disposition"),
			downloadedPDF[:min(len(downloadedPDF), 16)],
		)
	}
}
