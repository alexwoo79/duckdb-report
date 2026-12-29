package share

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/database"
	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/alexwoo79/duckdb-report/internal/workspace"
	"github.com/xuri/excelize/v2"
)

type shareFixture struct {
	store    *workspace.Store
	database *database.Service
	manager  *Manager
	runID    string
}

func newShareFixture(t *testing.T) shareFixture {
	t.Helper()
	root := t.TempDir()
	store, err := workspace.New(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.OpenWithBaseDir(context.Background(), store.Database, store.Root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Query(context.Background(), `
		CREATE TABLE orders (
			id INTEGER,
			customer VARCHAR,
			amount DECIMAL(10, 2),
			status VARCHAR,
			completion_rate VARCHAR
		);
		INSERT INTO orders VALUES
			(1, 'Alice', 125.50, 'paid', '80%'),
			(2, 'Bob', 80.00, 'pending', '120%'),
			(3, 'Alicia', 42.00, 'paid', '95.5%'),
			(4, 'Carol', 300.00, 'paid', NULL);
		CREATE TABLE secrets (
			id INTEGER,
			value VARCHAR
		);
		INSERT INTO secrets VALUES (1, 'must-not-share');
	`, 100); err != nil {
		t.Fatal(err)
	}
	runID, runDir, err := store.NewRun("share test")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(runDir, "report.html"),
		[]byte("<!doctype html><html><body><h1>Quarterly report</h1></body></html>"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := db.Snapshot(context.Background(), filepath.Join(runDir, "analysis.duckdb")); err != nil {
		t.Fatal(err)
	}
	manager := New(store, db)
	return shareFixture{
		store:    store,
		database: db,
		manager:  manager,
		runID:    runID,
	}
}

func (f shareFixture) start(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	f.manager.interfacesFn = func() []model.ShareInterface {
		return []model.ShareInterface{{
			Name:    "test-lan",
			Address: "127.0.0.1",
			Label:   "test-lan · 127.0.0.1",
		}}
	}
	if _, err := f.manager.Start(context.Background(), model.ShareServiceStartRequest{
		InterfaceAddress: "127.0.0.1",
		Port:             port,
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = f.manager.Stop(ctx)
	})
	return port
}

func TestLANInterfaceDiscoveryFiltersPrivateIPv4(t *testing.T) {
	t.Parallel()
	cases := []struct {
		address string
		want    bool
	}{
		{"10.1.2.3", true},
		{"172.16.0.1", true},
		{"172.31.255.254", true},
		{"192.168.50.4", true},
		{"172.32.0.1", false},
		{"8.8.8.8", false},
		{"127.0.0.1", false},
		{"169.254.1.2", false},
	}
	for _, test := range cases {
		if got := isPrivateIPv4(net.ParseIP(test.address)); got != test.want {
			t.Errorf("isPrivateIPv4(%s) = %v, want %v", test.address, got, test.want)
		}
	}
}

func TestSaveShareMaterializesOnlySelectedDatasets(t *testing.T) {
	fixture := newShareFixture(t)
	info, err := fixture.manager.InspectShareSource(context.Background(), fixture.runID)
	if err != nil {
		t.Fatal(err)
	}
	if info.ReportFile != "report.html" {
		t.Fatalf("ReportFile = %q", info.ReportFile)
	}
	foundOrders := false
	for _, candidate := range info.Datasets {
		if candidate.Name == "orders" {
			foundOrders = len(candidate.Columns) == 5
		}
	}
	if !foundOrders {
		t.Fatalf("orders table was not inspected: %#v", info.Datasets)
	}

	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name:  "销售报表",
		RunID: fixture.runID,
		Datasets: []model.ShareDatasetSelection{
			{Schema: "main", Name: "orders"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Name != "销售报表" || len(saved.Datasets) != 1 || saved.Datasets[0].Label != "orders" {
		t.Fatalf("saved share = %#v", saved)
	}

	db, err := sql.Open("duckdb", readOnlyDSN(shareDatabasePath(fixture.manager.shareDataDir(saved.ID))))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`
		SELECT table_name
		FROM information_schema.tables
		WHERE table_catalog = current_database()
	`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	if len(tables) != 1 || tables[0] != saved.Datasets[0].ID {
		t.Fatalf("share database tables = %#v, want only %q", tables, saved.Datasets[0].ID)
	}
	if _, err := db.Exec(`SELECT * FROM secrets`); err == nil {
		t.Fatal("non-shared table must not exist in the dedicated share database")
	}

	result, err := fixture.manager.queryDataset(
		context.Background(),
		saved.ID,
		saved.Datasets[0].ID,
		queryRequest{
			Page:     1,
			PageSize: 2,
			Search:   "ali",
			Sort:     []querySort{{Column: "amount", Direction: "desc"}},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 2 || len(result.Rows) != 2 {
		t.Fatalf("query result total=%d rows=%d", result.Total, len(result.Rows))
	}
	if result.Rows[0][1] != "Alice" || result.Rows[1][1] != "Alicia" {
		t.Fatalf("unexpected sorted rows: %#v", result.Rows)
	}
	summaryByColumn := make(map[string]columnSummary)
	for _, summary := range result.Summary {
		summaryByColumn[summary.Column] = summary
	}
	if len(summaryByColumn) != 5 {
		t.Fatalf("summary columns = %d, want all 5 columns", len(summaryByColumn))
	}
	amountSummary, ok := summaryByColumn["amount"]
	if !ok || amountSummary.Count != 2 || amountSummary.NumericCount != 2 ||
		amountSummary.Sum != 167.5 || amountSummary.Avg != 83.75 ||
		amountSummary.Min != 42.0 || amountSummary.Max != 125.5 {
		t.Fatalf("amount summary = %#v", amountSummary)
	}
	rateSummary, ok := summaryByColumn["completion_rate"]
	if !ok || rateSummary.Count != 2 || rateSummary.NumericCount != 2 ||
		rateSummary.Sum != 175.5 || rateSummary.Avg != 87.75 {
		t.Fatalf("completion_rate summary = %#v", rateSummary)
	}
	statusSummary, ok := summaryByColumn["status"]
	if !ok || statusSummary.Count != 2 || statusSummary.NumericCount != 0 ||
		statusSummary.Sum != nil {
		t.Fatalf("status summary = %#v", statusSummary)
	}
	filtered, err := fixture.manager.queryDataset(
		context.Background(),
		saved.ID,
		saved.Datasets[0].ID,
		queryRequest{
			Page:     1,
			PageSize: 50,
			Sort:     []querySort{{Column: "amount", Direction: "desc"}},
			Filters: []queryFilter{
				{Column: "status", Operator: "eq", Value: "paid"},
				{Column: "amount", Operator: "gte", Value: "100"},
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if filtered.Total != 2 || filtered.Rows[0][1] != "Carol" || filtered.Rows[1][1] != "Alice" {
		t.Fatalf("filtered result = %#v", filtered.Rows)
	}
	for _, summary := range filtered.Summary {
		if summary.Column == "amount" && (summary.Sum != 425.5 || summary.Avg != 212.75) {
			t.Fatalf("filtered amount summary = %#v", summary)
		}
		if summary.Column == "completion_rate" &&
			(summary.Count != 1 || summary.NumericCount != 1 || summary.Avg != 80.0) {
			t.Fatalf("filtered completion_rate summary = %#v", summary)
		}
	}
	literalWildcard, err := fixture.manager.queryDataset(
		context.Background(),
		saved.ID,
		saved.Datasets[0].ID,
		queryRequest{Page: 1, PageSize: 50, Search: "_"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if literalWildcard.Total != 0 {
		t.Fatalf("LIKE wildcard was not escaped: total=%d", literalWildcard.Total)
	}
	for _, summary := range literalWildcard.Summary {
		if (summary.Column == "amount" || summary.Column == "status") &&
			(summary.Count != 0 || summary.NumericCount != 0 || summary.Sum != nil) {
			t.Fatalf("empty result summary = %#v", summary)
		}
	}
	if _, err := fixture.manager.queryDataset(
		context.Background(),
		saved.ID,
		saved.Datasets[0].ID,
		queryRequest{Page: 1, PageSize: 500},
	); !errors.Is(err, errInvalidQuery) {
		t.Fatalf("oversized page error = %v, want invalid query", err)
	}
	if _, err := fixture.manager.queryDataset(
		context.Background(),
		saved.ID,
		saved.Datasets[0].ID,
		queryRequest{Sort: []querySort{{Column: "id; DROP TABLE orders", Direction: "asc"}}},
	); err == nil {
		t.Fatal("unknown sort column must be rejected")
	}
}

func TestReportShareUsesLiveWorkspaceDatasets(t *testing.T) {
	fixture := newShareFixture(t)
	if _, err := fixture.database.Query(
		context.Background(),
		`
			CREATE TABLE latest_metrics (id INTEGER, metric VARCHAR);
			INSERT INTO latest_metrics VALUES (1, 'fresh'), (2, 'current');
		`,
		100,
	); err != nil {
		t.Fatal(err)
	}
	runDir, err := fixture.store.RunDir(fixture.runID)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := sql.Open("duckdb", readOnlyDSN(filepath.Join(runDir, "analysis.duckdb")))
	if err != nil {
		t.Fatal(err)
	}
	var snapshotTables int
	if err := snapshot.QueryRow(
		`SELECT count(*) FROM information_schema.tables WHERE table_name = 'latest_metrics'`,
	).Scan(&snapshotTables); err != nil {
		snapshot.Close()
		t.Fatal(err)
	}
	snapshot.Close()
	if snapshotTables != 0 {
		t.Fatal("fixture report snapshot unexpectedly contains the table created afterward")
	}

	info, err := fixture.manager.InspectShareSource(context.Background(), fixture.runID)
	if err != nil {
		t.Fatal(err)
	}
	foundLatest := false
	for _, candidate := range info.Datasets {
		if candidate.Name == "latest_metrics" {
			foundLatest = len(candidate.Columns) == 2
		}
	}
	if !foundLatest {
		t.Fatalf("latest workspace table was not offered when a report is selected: %#v", info.Datasets)
	}
	if _, err := time.Parse(time.RFC3339, info.ReportRenderedAt); err != nil {
		t.Fatalf("reportRenderedAt = %q: %v", info.ReportRenderedAt, err)
	}
	if _, err := time.Parse(time.RFC3339, info.DataSnapshotAt); err != nil {
		t.Fatalf("dataSnapshotAt = %q: %v", info.DataSnapshotAt, err)
	}

	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name:  "报告与最新数据",
		RunID: fixture.runID,
		Datasets: []model.ShareDatasetSelection{
			{Schema: "main", Name: "latest_metrics"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.ReportFile != "report.html" || saved.ReportRenderedAt == "" ||
		saved.DataUpdatedAt == "" || len(saved.Datasets) != 1 {
		t.Fatalf("saved share = %#v", saved)
	}
	result, err := fixture.manager.queryDataset(
		context.Background(),
		saved.ID,
		saved.Datasets[0].ID,
		queryRequest{Page: 1, PageSize: 50},
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 2 {
		t.Fatalf("saved report share data total = %d, want 2", result.Total)
	}
}

func TestDataOnlyShareWithoutReport(t *testing.T) {
	fixture := newShareFixture(t)
	fixture.start(t)
	source, err := fixture.manager.InspectWorkspaceShareSource(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if source.ReportFile != "" || len(source.Datasets) < 2 {
		t.Fatalf("workspace source = %#v", source)
	}
	if _, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name: "空分享",
	}); err == nil {
		t.Fatal("share without report or datasets must be rejected")
	}
	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name: "纯数据表分享",
		Datasets: []model.ShareDatasetSelection{
			{Schema: "main", Name: "orders"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.RunID != "" || saved.ReportFile != "" ||
		len(saved.Datasets) != 1 || saved.Datasets[0].Label != "orders" {
		t.Fatalf("saved data-only share = %#v", saved)
	}
	link, err := fixture.manager.AddRecipient(model.AddShareRecipientRequest{
		ShareID: saved.ID,
		Name:    "数据用户",
	})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(link.URL)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(parsed.Fragment, "t=")
	request, err := http.NewRequest(
		http.MethodGet,
		"http://"+parsed.Host+"/api/v1/shares/"+saved.ID+"/meta",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("data-only meta status = %d", response.StatusCode)
	}
	var meta shareMeta
	if err := json.NewDecoder(response.Body).Decode(&meta); err != nil {
		t.Fatal(err)
	}
	if meta.ReportFile != "" || len(meta.Datasets) != 1 ||
		meta.Datasets[0].Label != "orders" {
		t.Fatalf("data-only meta = %#v", meta)
	}
}

func TestShareHTTPFlowAndRevocation(t *testing.T) {
	fixture := newShareFixture(t)
	port := fixture.start(t)
	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name:  "局域网分享",
		RunID: fixture.runID,
		Datasets: []model.ShareDatasetSelection{
			{Schema: "main", Name: "orders"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	link, err := fixture.manager.AddRecipient(model.AddShareRecipientRequest{
		ShareID: saved.ID,
		Name:    "Alice",
	})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(link.URL)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(parsed.Fragment, "t=")
	if parsed.Host != "127.0.0.1:"+strconv.Itoa(port) || token == "" {
		t.Fatalf("unexpected share URL %q", link.URL)
	}
	stateFile, err := os.ReadFile(filepath.Join(fixture.store.Root, "shares", "shares.json"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(stateFile, []byte(token)) {
		t.Fatal("raw share token must not be persisted")
	}
	retrieved, err := fixture.manager.GetRecipientLink(saved.ID, link.RecipientID)
	if err != nil {
		t.Fatal(err)
	}
	if retrieved.URL != link.URL {
		t.Fatalf("retrieved URL = %q, want %q", retrieved.URL, link.URL)
	}
	reloaded := New(fixture.store, fixture.database)
	reloadedLink, err := reloaded.GetRecipientLink(saved.ID, link.RecipientID)
	if err != nil {
		t.Fatal(err)
	}
	if reloadedLink.URL != link.URL {
		t.Fatalf("reloaded URL = %q, want %q", reloadedLink.URL, link.URL)
	}

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	base := "http://" + parsed.Host
	sessionBody := bytes.NewBufferString(`{"token":"` + token + `"}`)
	response, err := client.Post(
		base+"/api/v1/shares/"+saved.ID+"/session",
		"application/json",
		sessionBody,
	)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("session status = %d", response.StatusCode)
	}

	pageResponse, err := client.Get(base + "/s/" + saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	pageHTML, _ := io.ReadAll(pageResponse.Body)
	pageResponse.Body.Close()
	if pageResponse.StatusCode != http.StatusOK || !bytes.Contains(pageHTML, []byte("/share-ui/assets/")) {
		t.Fatalf("share page status=%d body=%q", pageResponse.StatusCode, pageHTML)
	}
	assetEntries, err := fs.ReadDir(webAssets, "webdist/assets")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range assetEntries {
		if !strings.HasSuffix(entry.Name(), ".js") {
			continue
		}
		assetResponse, err := client.Get(base + "/share-ui/assets/" + entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, assetResponse.Body)
		assetResponse.Body.Close()
		if assetResponse.StatusCode != http.StatusOK {
			t.Fatalf("share UI asset status = %d", assetResponse.StatusCode)
		}
		break
	}

	metaResponse, err := client.Get(base + "/api/v1/shares/" + saved.ID + "/meta")
	if err != nil {
		t.Fatal(err)
	}
	defer metaResponse.Body.Close()
	if metaResponse.StatusCode != http.StatusOK {
		t.Fatalf("meta status = %d", metaResponse.StatusCode)
	}
	if cacheControl := metaResponse.Header.Get("Cache-Control"); cacheControl != "no-store" {
		t.Fatalf("meta Cache-Control = %q, want no-store", cacheControl)
	}
	var meta shareMeta
	if err := json.NewDecoder(metaResponse.Body).Decode(&meta); err != nil {
		t.Fatal(err)
	}
	if len(meta.Datasets) != 1 || meta.ReportFile != "report.html" {
		t.Fatalf("meta = %#v", meta)
	}

	queryBody := []byte(`{"page":1,"pageSize":50,"search":"alice","sort":[{"column":"id","direction":"asc"}]}`)
	request, err := http.NewRequest(
		http.MethodPost,
		base+"/api/v1/shares/"+saved.ID+"/datasets/"+meta.Datasets[0].ID+"/query",
		bytes.NewReader(queryBody),
	)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	queryHTTPResponse, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer queryHTTPResponse.Body.Close()
	if queryHTTPResponse.StatusCode != http.StatusOK {
		t.Fatalf("query status = %d", queryHTTPResponse.StatusCode)
	}
	var queryResult queryResponse
	if err := json.NewDecoder(queryHTTPResponse.Body).Decode(&queryResult); err != nil {
		t.Fatal(err)
	}
	if queryResult.Total != 1 || len(queryResult.Rows) != 1 || queryResult.Rows[0][1] != "Alice" {
		t.Fatalf("query result = %#v", queryResult)
	}

	bearerRequest, err := http.NewRequest(
		http.MethodPost,
		base+"/api/v1/shares/"+saved.ID+"/datasets/"+meta.Datasets[0].ID+"/query",
		bytes.NewReader([]byte(`{"page":1,"pageSize":10}`)),
	)
	if err != nil {
		t.Fatal(err)
	}
	bearerRequest.Header.Set("Content-Type", "application/json")
	bearerRequest.Header.Set("Authorization", "Bearer "+token)
	bearerResponse, err := http.DefaultClient.Do(bearerRequest)
	if err != nil {
		t.Fatal(err)
	}
	bearerResponse.Body.Close()
	if bearerResponse.StatusCode != http.StatusOK {
		t.Fatalf("bearer query status = %d", bearerResponse.StatusCode)
	}

	reportResponse, err := client.Get(base + "/s/" + saved.ID + "/report/report.html")
	if err != nil {
		t.Fatal(err)
	}
	reportHTML, _ := io.ReadAll(reportResponse.Body)
	reportResponse.Body.Close()
	if reportResponse.StatusCode != http.StatusOK || !bytes.Contains(reportHTML, []byte("Quarterly report")) {
		t.Fatalf("report status=%d body=%q", reportResponse.StatusCode, reportHTML)
	}
	if disposition := reportResponse.Header.Get("Content-Disposition"); disposition != "inline" {
		t.Fatalf("report Content-Disposition = %q, want inline", disposition)
	}
	databaseResponse, err := client.Get(base + "/s/" + saved.ID + "/report/analysis.duckdb")
	if err != nil {
		t.Fatal(err)
	}
	databaseResponse.Body.Close()
	if databaseResponse.StatusCode != http.StatusNotFound {
		t.Fatalf("snapshot download status = %d, want 404", databaseResponse.StatusCode)
	}
	rawSQLResponse, err := client.Post(
		base+"/api/v1/shares/"+saved.ID+"/query",
		"application/json",
		strings.NewReader(`{"sql":"SELECT * FROM secrets"}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	rawSQLResponse.Body.Close()
	if rawSQLResponse.StatusCode != http.StatusNotFound {
		t.Fatalf("raw SQL endpoint status = %d, want 404", rawSQLResponse.StatusCode)
	}

	if err := fixture.manager.RevokeRecipient(model.RevokeShareRecipientRequest{
		ShareID:     saved.ID,
		RecipientID: link.RecipientID,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.manager.GetRecipientLink(saved.ID, link.RecipientID); err == nil {
		t.Fatal("revoked recipient link must not be readable")
	}
	revokedRequest, err := http.NewRequest(
		http.MethodPost,
		base+"/api/v1/shares/"+saved.ID+"/datasets/"+meta.Datasets[0].ID+"/query",
		bytes.NewReader([]byte(`{"page":1,"pageSize":10}`)),
	)
	if err != nil {
		t.Fatal(err)
	}
	revokedRequest.Header.Set("Content-Type", "application/json")
	revokedRequest.Header.Set("Authorization", "Bearer "+token)
	revokedResponse, err := http.DefaultClient.Do(revokedRequest)
	if err != nil {
		t.Fatal(err)
	}
	revokedResponse.Body.Close()
	if revokedResponse.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked bearer status = %d", revokedResponse.StatusCode)
	}
	cookieRevoked, err := client.Get(base + "/api/v1/shares/" + saved.ID + "/meta")
	if err != nil {
		t.Fatal(err)
	}
	cookieRevoked.Body.Close()
	if cookieRevoked.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked cookie status = %d", cookieRevoked.StatusCode)
	}
	if err := fixture.manager.RestoreRecipient(saved.ID, link.RecipientID); err != nil {
		t.Fatalf("restore recipient: %v", err)
	}
	restoredResponse, err := client.Get(base + "/api/v1/shares/" + saved.ID + "/meta")
	if err != nil {
		t.Fatal(err)
	}
	restoredResponse.Body.Close()
	if restoredResponse.StatusCode != http.StatusOK {
		t.Fatalf("restored cookie status = %d, want 200", restoredResponse.StatusCode)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := fixture.manager.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := http.Get(base + "/healthz"); err == nil {
		t.Fatal("server must stop listening after Stop")
	}
}

func TestSharePasswordProtection(t *testing.T) {
	fixture := newShareFixture(t)
	port := fixture.start(t)
	datasets := []model.ShareDatasetSelection{{Schema: "main", Name: "orders"}}
	const initialPassword = "Sales-2026!"
	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name:            "密码分享",
		RunID:           fixture.runID,
		Datasets:        datasets,
		PasswordEnabled: true,
		Password:        initialPassword,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !saved.PasswordProtected {
		t.Fatal("saved share must report password protection")
	}
	stateFile, err := os.ReadFile(filepath.Join(fixture.store.Root, "shares", "shares.json"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(stateFile, []byte(initialPassword)) {
		t.Fatal("share password must not be persisted in plaintext")
	}
	if !bytes.Contains(stateFile, []byte(`"passwordHash": "pbkdf2-sha256$`)) {
		t.Fatal("share password hash was not persisted")
	}

	link, err := fixture.manager.AddRecipient(model.AddShareRecipientRequest{
		ShareID: saved.ID,
		Name:    "Alice",
	})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(link.URL)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Host != "127.0.0.1:"+strconv.Itoa(port) {
		t.Fatalf("unexpected share host %q", parsed.Host)
	}
	token := strings.TrimPrefix(parsed.Fragment, "t=")
	base := "http://" + parsed.Host
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}

	postSession := func(password string) (int, string, bool) {
		t.Helper()
		body, err := json.Marshal(map[string]string{
			"token":    token,
			"password": password,
		})
		if err != nil {
			t.Fatal(err)
		}
		response, err := client.Post(
			base+"/api/v1/shares/"+saved.ID+"/session",
			"application/json",
			bytes.NewReader(body),
		)
		if err != nil {
			t.Fatal(err)
		}
		payload, readErr := io.ReadAll(response.Body)
		response.Body.Close()
		if readErr != nil {
			t.Fatal(readErr)
		}
		var result struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(payload, &result)
		return response.StatusCode, result.Code, len(response.Cookies()) > 0
	}

	metaStatus := func() int {
		t.Helper()
		response, err := client.Get(base + "/api/v1/shares/" + saved.ID + "/meta")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, response.Body)
		response.Body.Close()
		return response.StatusCode
	}

	if status := metaStatus(); status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated meta status = %d, want 401", status)
	}
	bearerRequest, err := http.NewRequest(
		http.MethodGet,
		base+"/api/v1/shares/"+saved.ID+"/meta",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	bearerRequest.Header.Set("Authorization", "Bearer "+token)
	bearerResponse, err := http.DefaultClient.Do(bearerRequest)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, bearerResponse.Body)
	bearerResponse.Body.Close()
	if bearerResponse.StatusCode != http.StatusUnauthorized {
		t.Fatalf("password-protected bearer status = %d, want 401", bearerResponse.StatusCode)
	}

	if status, code, cookie := postSession(""); status != http.StatusUnauthorized ||
		code != sessionCodePasswordRequired || cookie {
		t.Fatalf("missing password session = status %d code %q cookie %v", status, code, cookie)
	}
	if status, code, cookie := postSession("wrong-password"); status != http.StatusUnauthorized ||
		code != sessionCodeInvalidPassword || cookie {
		t.Fatalf("wrong password session = status %d code %q cookie %v", status, code, cookie)
	}
	if status, _, cookie := postSession(initialPassword); status != http.StatusOK || !cookie {
		t.Fatalf("correct password session = status %d cookie %v", status, cookie)
	}
	if status := metaStatus(); status != http.StatusOK {
		t.Fatalf("meta after password session = %d, want 200", status)
	}
	reportResponse, err := client.Get(base + "/s/" + saved.ID + "/report/report.html")
	if err != nil {
		t.Fatal(err)
	}
	reportHTML, err := io.ReadAll(reportResponse.Body)
	reportResponse.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if reportResponse.StatusCode != http.StatusOK || !bytes.Contains(reportHTML, []byte("Quarterly report")) {
		t.Fatalf("protected report status=%d body=%q", reportResponse.StatusCode, reportHTML)
	}

	if _, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		ID:              saved.ID,
		Name:            saved.Name,
		RunID:           fixture.runID,
		Datasets:        datasets,
		PasswordEnabled: true,
	}); err != nil {
		t.Fatalf("preserve password update: %v", err)
	}
	if status := metaStatus(); status != http.StatusOK {
		t.Fatalf("meta after blank password update = %d, want 200", status)
	}

	const changedPassword = "Sales-2027!"
	updated, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		ID:              saved.ID,
		Name:            saved.Name,
		RunID:           fixture.runID,
		Datasets:        datasets,
		PasswordEnabled: true,
		Password:        changedPassword,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !updated.PasswordProtected {
		t.Fatal("updated share must remain password protected")
	}
	if status := metaStatus(); status != http.StatusUnauthorized {
		t.Fatalf("old session after password change = %d, want 401", status)
	}
	if status, code, cookie := postSession(initialPassword); status != http.StatusUnauthorized ||
		code != sessionCodeInvalidPassword || cookie {
		t.Fatalf("old password session = status %d code %q cookie %v", status, code, cookie)
	}
	if status, _, cookie := postSession(changedPassword); status != http.StatusOK || !cookie {
		t.Fatalf("changed password session = status %d cookie %v", status, cookie)
	}
	if status := metaStatus(); status != http.StatusOK {
		t.Fatalf("meta after changed password session = %d, want 200", status)
	}

	unprotected, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		ID:              saved.ID,
		Name:            saved.Name,
		RunID:           fixture.runID,
		Datasets:        datasets,
		PasswordEnabled: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if unprotected.PasswordProtected {
		t.Fatal("disabled password must clear protection")
	}
	if status := metaStatus(); status != http.StatusUnauthorized {
		t.Fatalf("old session after disabling password = %d, want 401", status)
	}
	if status, _, cookie := postSession(""); status != http.StatusOK || !cookie {
		t.Fatalf("token-only session after disabling password = status %d cookie %v", status, cookie)
	}
	if status := metaStatus(); status != http.StatusOK {
		t.Fatalf("meta after disabled password session = %d, want 200", status)
	}
}

func TestShareDatasetExportCSVExcelAndPDF(t *testing.T) {
	t.Setenv("DUCKDB_REPORT_SHARE_PDF_FONT", writeTestPDFFont(t))
	fixture := newShareFixture(t)
	fixture.start(t)
	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name:  "合同台账",
		RunID: fixture.runID,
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
	export := func(format, columns string) *http.Response {
		t.Helper()
		request, err := http.NewRequest(
			http.MethodPost,
			"http://"+parsed.Host+"/api/v1/shares/"+saved.ID+"/datasets/"+
				saved.Datasets[0].ID+"/export",
			strings.NewReader(`{"format":"`+format+`","search":"ali","sort":[{"column":"amount","direction":"desc"}],"columns":`+columns+`}`),
		)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer "+token)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}

	csvResponse := export("csv", `["customer","amount","completion_rate"]`)
	csvBody, err := io.ReadAll(csvResponse.Body)
	csvResponse.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if csvResponse.StatusCode != http.StatusOK ||
		!strings.HasPrefix(csvResponse.Header.Get("Content-Type"), "text/csv") {
		t.Fatalf("CSV export status=%d type=%q body=%q", csvResponse.StatusCode, csvResponse.Header.Get("Content-Type"), csvBody)
	}
	if !bytes.HasPrefix(csvBody, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("CSV export is missing UTF-8 BOM")
	}
	csvReader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(csvBody, []byte{0xEF, 0xBB, 0xBF})))
	csvRows, err := csvReader.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(csvRows) != 3 ||
		strings.Join(csvRows[0], ",") != "customer,amount,completion_rate" ||
		csvRows[1][0] != "Alice" || csvRows[2][0] != "Alicia" ||
		csvRows[1][2] != "80%" || csvRows[2][2] != "95.5%" {
		t.Fatalf("CSV export rows = %#v", csvRows)
	}

	excelResponse := export("xlsx", `["customer","amount"]`)
	excelBody, err := io.ReadAll(excelResponse.Body)
	excelResponse.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if excelResponse.StatusCode != http.StatusOK ||
		!strings.Contains(excelResponse.Header.Get("Content-Type"), "spreadsheetml") {
		t.Fatalf("Excel export status=%d type=%q", excelResponse.StatusCode, excelResponse.Header.Get("Content-Type"))
	}
	workbook, err := excelize.OpenReader(bytes.NewReader(excelBody))
	if err != nil {
		t.Fatal(err)
	}
	defer workbook.Close()
	excelRows, err := workbook.GetRows("数据")
	if err != nil {
		t.Fatal(err)
	}
	if len(excelRows) != 3 ||
		strings.Join(excelRows[0], ",") != "customer,amount" ||
		excelRows[1][0] != "Alice" || excelRows[2][0] != "Alicia" {
		t.Fatalf("Excel export rows = %#v", excelRows)
	}

	pdfResponse := export("pdf", `["customer","amount"]`)
	pdfBody, err := io.ReadAll(pdfResponse.Body)
	pdfResponse.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if pdfResponse.StatusCode != http.StatusOK ||
		pdfResponse.Header.Get("Content-Type") != "application/pdf" ||
		!bytes.HasPrefix(pdfBody, []byte("%PDF-")) ||
		!bytes.Contains(pdfBody, []byte("/MediaBox [ 0 0 842.00 595.00 ]")) {
		t.Fatalf(
			"PDF export status=%d type=%q body=%q",
			pdfResponse.StatusCode,
			pdfResponse.Header.Get("Content-Type"),
			pdfBody[:min(len(pdfBody), 24)],
		)
	}

	ticketPayload, err := json.Marshal(exportRequest{
		Format:      "pdf",
		Delivery:    "ticket",
		PaperSize:   "A3",
		Orientation: "portrait",
		Search:      "ali",
		Columns:     []string{"customer", "amount"},
	})
	if err != nil {
		t.Fatal(err)
	}
	ticketRequest, err := http.NewRequest(
		http.MethodPost,
		"http://"+parsed.Host+"/api/v1/shares/"+saved.ID+"/datasets/"+
			saved.Datasets[0].ID+"/export",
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
	var ticket exportTicketResponse
	if err := json.NewDecoder(ticketResponse.Body).Decode(&ticket); err != nil {
		t.Fatal(err)
	}
	if ticketResponse.StatusCode != http.StatusOK ||
		ticket.URL == "" ||
		!strings.HasSuffix(ticket.Filename, ".pdf") {
		t.Fatalf("dataset export ticket = %#v", ticket)
	}
	downloadRequest, err := http.NewRequest(
		http.MethodGet,
		"http://"+parsed.Host+ticket.URL,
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
			"dataset ticket download status=%d type=%q disposition=%q",
			downloadResponse.StatusCode,
			downloadResponse.Header.Get("Content-Type"),
			downloadResponse.Header.Get("Content-Disposition"),
		)
	}

	invalidResponse := export("docx", `["customer"]`)
	invalidResponse.Body.Close()
	if invalidResponse.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid export format status = %d, want 400", invalidResponse.StatusCode)
	}
}

func TestRefreshShareDataUsesLiveWorkspaceSnapshot(t *testing.T) {
	fixture := newShareFixture(t)
	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name:  "刷新测试",
		RunID: fixture.runID,
		Datasets: []model.ShareDatasetSelection{
			{Schema: "main", Name: "orders"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.database.Query(
		context.Background(),
		`
			INSERT INTO orders VALUES (5, 'Dana', 99.00, 'paid', '90%');
			CREATE TABLE added_after_publish AS SELECT 1 AS id;
		`,
		10,
	); err != nil {
		t.Fatal(err)
	}
	refreshed, err := fixture.manager.RefreshShareData(context.Background(), saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if refreshed.DataUpdatedAt == saved.DataUpdatedAt {
		t.Fatal("refresh did not update DataUpdatedAt")
	}
	if len(refreshed.Datasets) != 1 || refreshed.Datasets[0].Name != "orders" {
		t.Fatalf("refresh changed authorized datasets: %#v", refreshed.Datasets)
	}
	result, err := fixture.manager.queryDataset(
		context.Background(),
		saved.ID,
		saved.Datasets[0].ID,
		queryRequest{Page: 1, PageSize: 50},
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 5 {
		t.Fatalf("refreshed total = %d, want 5", result.Total)
	}
}

func TestDisableSingleShareKeepsOtherSharesAvailable(t *testing.T) {
	fixture := newShareFixture(t)
	fixture.start(t)
	first, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name:  "分享 A",
		RunID: fixture.runID,
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name:  "分享 B",
		RunID: fixture.runID,
	})
	if err != nil {
		t.Fatal(err)
	}
	firstLink, err := fixture.manager.AddRecipient(model.AddShareRecipientRequest{
		ShareID: first.ID,
		Name:    "A 接收人",
	})
	if err != nil {
		t.Fatal(err)
	}
	secondLink, err := fixture.manager.AddRecipient(model.AddShareRecipientRequest{
		ShareID: second.ID,
		Name:    "B 接收人",
	})
	if err != nil {
		t.Fatal(err)
	}
	sessionStatus := func(link model.ShareRecipientLink) int {
		t.Helper()
		parsed, err := url.Parse(link.URL)
		if err != nil {
			t.Fatal(err)
		}
		token := strings.TrimPrefix(parsed.Fragment, "t=")
		response, err := http.Post(
			"http://"+parsed.Host+"/api/v1/shares/"+link.ShareID+"/session",
			"application/json",
			strings.NewReader(`{"token":"`+token+`"}`),
		)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		return response.StatusCode
	}

	if err := fixture.manager.SetShareEnabled(first.ID, false); err != nil {
		t.Fatal(err)
	}
	if status := sessionStatus(firstLink); status != http.StatusUnauthorized {
		t.Fatalf("disabled share session status = %d, want 401", status)
	}
	if status := sessionStatus(secondLink); status != http.StatusOK {
		t.Fatalf("other share session status = %d, want 200", status)
	}
	if _, err := fixture.manager.GetRecipientLink(first.ID, firstLink.RecipientID); err != nil {
		t.Fatalf("disabled share link should still be readable by owner: %v", err)
	}
	reloaded := New(fixture.store, fixture.database)
	for _, share := range reloaded.State().Shares {
		if share.ID == first.ID && !share.Disabled {
			t.Fatal("disabled share state was not persisted")
		}
	}
	if err := fixture.manager.SetShareEnabled(first.ID, true); err != nil {
		t.Fatal(err)
	}
	if status := sessionStatus(firstLink); status != http.StatusOK {
		t.Fatalf("re-enabled share session status = %d, want 200", status)
	}
	if err := fixture.manager.SetShareEnabled(first.ID, false); err != nil {
		t.Fatal(err)
	}
	dataDir := fixture.manager.shareDataDir(first.ID)
	if err := fixture.manager.DeleteShare(first.ID); err != nil {
		t.Fatalf("delete disabled share: %v", err)
	}
	for _, share := range fixture.manager.State().Shares {
		if share.ID == first.ID {
			t.Fatal("deleted share is still present in state")
		}
	}
	if _, err := os.Stat(dataDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted share data directory still exists: %v", err)
	}
	if status := sessionStatus(firstLink); status != http.StatusUnauthorized {
		t.Fatalf("deleted share session status = %d, want 401", status)
	}
}

func TestRotateLegacyRecipientLink(t *testing.T) {
	fixture := newShareFixture(t)
	fixture.start(t)
	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name:  "旧链接迁移",
		RunID: fixture.runID,
	})
	if err != nil {
		t.Fatal(err)
	}
	original, err := fixture.manager.AddRecipient(model.AddShareRecipientRequest{
		ShareID: saved.ID,
		Name:    "旧版本接收人",
	})
	if err != nil {
		t.Fatal(err)
	}
	fixture.manager.mu.Lock()
	fixture.manager.shares[saved.ID].Grants[0].TokenSealed = ""
	fixture.manager.mu.Unlock()
	if _, err := fixture.manager.GetRecipientLink(saved.ID, original.RecipientID); err == nil {
		t.Fatal("legacy hash-only recipient link must not be recoverable")
	}
	rotated, err := fixture.manager.RotateRecipientToken(saved.ID, original.RecipientID)
	if err != nil {
		t.Fatal(err)
	}
	if rotated.URL == original.URL || rotated.RecipientID != original.RecipientID {
		t.Fatalf("unexpected rotated link: %#v", rotated)
	}
	sessionStatus := func(link model.ShareRecipientLink) int {
		t.Helper()
		parsed, err := url.Parse(link.URL)
		if err != nil {
			t.Fatal(err)
		}
		token := strings.TrimPrefix(parsed.Fragment, "t=")
		response, err := http.Post(
			"http://"+parsed.Host+"/api/v1/shares/"+link.ShareID+"/session",
			"application/json",
			strings.NewReader(`{"token":"`+token+`"}`),
		)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		return response.StatusCode
	}
	if status := sessionStatus(original); status != http.StatusUnauthorized {
		t.Fatalf("old token status = %d, want 401", status)
	}
	if status := sessionStatus(rotated); status != http.StatusOK {
		t.Fatalf("rotated token status = %d, want 200", status)
	}
	reloaded := New(fixture.store, fixture.database)
	retrieved, err := reloaded.GetRecipientLink(saved.ID, original.RecipientID)
	if err != nil {
		t.Fatal(err)
	}
	if retrieved.URL != rotated.URL {
		t.Fatalf("reloaded rotated URL = %q, want %q", retrieved.URL, rotated.URL)
	}
}

func TestDeleteStoppedRecipientRecords(t *testing.T) {
	fixture := newShareFixture(t)
	fixture.start(t)
	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name:  "清理废旧链接",
		RunID: fixture.runID,
	})
	if err != nil {
		t.Fatal(err)
	}
	first, err := fixture.manager.AddRecipient(model.AddShareRecipientRequest{
		ShareID: saved.ID,
		Name:    "已停止一",
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := fixture.manager.AddRecipient(model.AddShareRecipientRequest{
		ShareID: saved.ID,
		Name:    "已停止二",
	})
	if err != nil {
		t.Fatal(err)
	}
	active, err := fixture.manager.AddRecipient(model.AddShareRecipientRequest{
		ShareID: saved.ID,
		Name:    "仍有效",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.manager.DeleteRecipient(saved.ID, active.RecipientID); err == nil {
		t.Fatal("active recipient record must not be deletable before stopping")
	}
	for _, recipientID := range []string{first.RecipientID, second.RecipientID} {
		if err := fixture.manager.RevokeRecipient(model.RevokeShareRecipientRequest{
			ShareID:     saved.ID,
			RecipientID: recipientID,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := fixture.manager.DeleteRecipient(saved.ID, first.RecipientID); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.manager.GetRecipientLink(saved.ID, first.RecipientID); err == nil {
		t.Fatal("deleted recipient record is still readable")
	}
	removed, err := fixture.manager.DeleteInactiveRecipients(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if removed != 1 {
		t.Fatalf("removed inactive records = %d, want 1", removed)
	}
	state := fixture.manager.State()
	var recipients []model.ShareRecipient
	for _, share := range state.Shares {
		if share.ID == saved.ID {
			recipients = share.Recipients
		}
	}
	if len(recipients) != 1 || recipients[0].ID != active.RecipientID {
		t.Fatalf("remaining recipients = %#v", recipients)
	}
	reloaded := New(fixture.store, fixture.database)
	for _, share := range reloaded.State().Shares {
		if share.ID == saved.ID && len(share.Recipients) != 1 {
			t.Fatalf("deleted recipient records were not persisted: %#v", share.Recipients)
		}
	}
}

func TestRecipientAllowlistAndPersistence(t *testing.T) {
	fixture := newShareFixture(t)
	fixture.start(t)
	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name:  "白名单",
		RunID: fixture.runID,
	})
	if err != nil {
		t.Fatal(err)
	}
	blocked, err := fixture.manager.AddRecipient(model.AddShareRecipientRequest{
		ShareID:      saved.ID,
		Name:         "限制 IP",
		AllowedCIDRs: []string{"10.0.0.0/8"},
	})
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse(blocked.URL)
	token := strings.TrimPrefix(parsed.Fragment, "t=")
	response, err := http.Post(
		"http://"+parsed.Host+"/api/v1/shares/"+saved.ID+"/session",
		"application/json",
		strings.NewReader(`{"token":"`+token+`"}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("IP allowlist status = %d, want 401", response.StatusCode)
	}

	reloaded := New(fixture.store, fixture.database)
	state := reloaded.State()
	if len(state.Shares) != 1 || len(state.Shares[0].Recipients) != 1 {
		t.Fatalf("reloaded state = %#v", state)
	}
	if state.Running {
		t.Fatal("share service must not auto-start after reload")
	}
	if state.Shares[0].Recipients[0].AllowedCIDRs[0] != "10.0.0.0/8" {
		t.Fatalf("allowlist was not persisted: %#v", state.Shares[0].Recipients[0])
	}
}
