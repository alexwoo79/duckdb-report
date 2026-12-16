package share

import (
	"bytes"
	"context"
	"database/sql"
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
			status VARCHAR
		);
		INSERT INTO orders VALUES
			(1, 'Alice', 125.50, 'paid'),
			(2, 'Bob', 80.00, 'pending'),
			(3, 'Alicia', 42.00, 'paid'),
			(4, 'Carol', 300.00, 'paid');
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
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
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
			foundOrders = len(candidate.Columns) == 4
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
	literalPercent, err := fixture.manager.queryDataset(
		context.Background(),
		saved.ID,
		saved.Datasets[0].ID,
		queryRequest{Page: 1, PageSize: 50, Search: "%"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if literalPercent.Total != 0 {
		t.Fatalf("LIKE wildcard was not escaped: total=%d", literalPercent.Total)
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

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := fixture.manager.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := http.Get(base + "/healthz"); err == nil {
		t.Fatal("server must stop listening after Stop")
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
		`INSERT INTO orders VALUES (5, 'Dana', 99.00, 'paid')`,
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
