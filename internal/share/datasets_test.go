package share

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

func TestShareSourceSnapshotSupportsSelfReferencingForeignKeys(t *testing.T) {
	fixture := newShareFixture(t)
	if _, err := fixture.database.Query(context.Background(), `
		CREATE TABLE employee_refs (
			employee_id INTEGER PRIMARY KEY,
			manager_employee_id INTEGER REFERENCES employee_refs(employee_id)
		);
		INSERT INTO employee_refs VALUES (1, NULL);
		INSERT INTO employee_refs VALUES (2, 1);
	`, 100); err != nil {
		t.Fatal(err)
	}
	info, err := fixture.manager.InspectWorkspaceShareSource(context.Background())
	if err != nil {
		t.Fatalf("InspectWorkspaceShareSource() with foreign keys: %v", err)
	}
	found := false
	for _, dataset := range info.Datasets {
		if dataset.Name == "employee_refs" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("employee_refs was not offered for sharing: %#v", info.Datasets)
	}
	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name: "外键分享",
		Datasets: []model.ShareDatasetSelection{{
			Schema: "main",
			Name:   "employee_refs",
		}},
	})
	if err != nil {
		t.Fatalf("SaveShare() with foreign keys: %v", err)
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
		t.Fatalf("shared foreign key table total = %d, want 2", result.Total)
	}
}

func attachExternalOrders(t *testing.T, fixture shareFixture) string {
	t.Helper()
	externalPath := filepath.Join(t.TempDir(), "external.duckdb")
	external, err := sql.Open("duckdb", externalPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := external.ExecContext(context.Background(), `
		CREATE TABLE external_orders(id INTEGER, amount DOUBLE);
		INSERT INTO external_orders VALUES (1, 10.5), (2, 20.5);
	`); err != nil {
		_ = external.Close()
		t.Fatal(err)
	}
	if err := external.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.database.Import(context.Background(), model.ImportRequest{
		Path:  externalPath,
		Kind:  "duckdb",
		Table: "external_source",
	}); err != nil {
		t.Fatal(err)
	}
	return externalPath
}

func TestShareInspectsAndMaterializesAttachedCatalogDatasets(t *testing.T) {
	fixture := newShareFixture(t)
	attachExternalOrders(t, fixture)
	if _, err := fixture.database.Query(context.Background(), `
		CREATE VIEW linked_external_orders AS
		SELECT id, amount FROM external_source.main.external_orders
	`, 10); err != nil {
		t.Fatal(err)
	}

	info, err := fixture.manager.InspectWorkspaceShareSource(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.CurrentCatalog != "workspace" {
		t.Fatalf("CurrentCatalog = %q, want workspace", info.CurrentCatalog)
	}
	foundExternal := false
	foundView := false
	for _, candidate := range info.Datasets {
		switch {
		case candidate.Catalog == "external_source" &&
			candidate.Schema == "main" &&
			candidate.Name == "external_orders":
			foundExternal = len(candidate.Columns) == 2
		case candidate.Catalog == "workspace" &&
			candidate.Schema == "main" &&
			candidate.Name == "linked_external_orders":
			foundView = len(candidate.Columns) == 2
		}
	}
	if !foundExternal || !foundView {
		t.Fatalf("inspect candidates = %#v", info.Datasets)
	}

	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name: "外部 catalog 分享",
		Datasets: []model.ShareDatasetSelection{
			{Catalog: "external_source", Schema: "main", Name: "external_orders"},
			{Catalog: "workspace", Schema: "main", Name: "linked_external_orders"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Datasets) != 2 ||
		saved.Datasets[0].Catalog != "external_source" ||
		saved.Datasets[0].Label != "external_source.external_orders" ||
		saved.Datasets[1].Catalog != "workspace" ||
		saved.Datasets[1].Label != "linked_external_orders" {
		t.Fatalf("saved datasets = %#v", saved.Datasets)
	}
	for _, dataset := range saved.Datasets {
		result, err := fixture.manager.queryDataset(
			context.Background(),
			saved.ID,
			dataset.ID,
			queryRequest{Page: 1, PageSize: 10},
		)
		if err != nil {
			t.Fatalf("query dataset %s: %v", dataset.Label, err)
		}
		if result.Total != 2 {
			t.Fatalf("dataset %s total = %d, want 2", dataset.Label, result.Total)
		}
	}

	db, err := sql.Open(
		"duckdb",
		readOnlyDSN(shareDatabasePath(fixture.manager.shareDataDir(saved.ID))),
	)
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
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(tables) != 2 {
		t.Fatalf("materialized shared tables = %#v, want only two authorized tables", tables)
	}
}

func TestStartRejectsMissingDatasetSnapshot(t *testing.T) {
	fixture := newShareFixture(t)
	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name: "失效分享",
		Datasets: []model.ShareDatasetSelection{
			{Schema: "main", Name: "orders"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := removeFileIfExists(
		shareDatabasePath(fixture.manager.shareDataDir(saved.ID)),
	); err != nil {
		t.Fatal(err)
	}
	fixture.manager.interfacesFn = func() []model.ShareInterface {
		return []model.ShareInterface{{
			Name:    "test-lan",
			Address: "127.0.0.1",
			Label:   "test-lan · 127.0.0.1",
		}}
	}
	_, err = fixture.manager.Start(context.Background(), model.ShareServiceStartRequest{
		InterfaceAddress: "127.0.0.1",
		Port:             41735,
	})
	if err == nil {
		t.Fatal("Start() succeeded with a missing dataset snapshot")
	}
	if fixture.manager.State().Running {
		t.Fatal("share service is running after artifact validation failed")
	}
}

func TestStartRejectsMissingQuerySnapshotAttachments(t *testing.T) {
	tests := []struct {
		name   string
		remove func(t *testing.T, fixture shareFixture, shareID string)
	}{
		{
			name: "query database",
			remove: func(t *testing.T, fixture shareFixture, shareID string) {
				t.Helper()
				if err := removeFileIfExists(
					queryDatabasePath(fixture.manager.shareDataDir(shareID)),
				); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "attached catalog snapshot",
			remove: func(t *testing.T, fixture shareFixture, shareID string) {
				t.Helper()
				fixture.manager.mu.Lock()
				record := fixture.manager.shares[shareID]
				if record == nil || len(record.SourceSnapshots) == 0 {
					fixture.manager.mu.Unlock()
					t.Fatal("share has no attached catalog snapshot")
				}
				filename := record.SourceSnapshots[0].File
				fixture.manager.mu.Unlock()
				if err := removeFileIfExists(filepath.Join(
					shareSourcesDirectory(fixture.manager.shareDataDir(shareID)),
					filename,
				)); err != nil {
					t.Fatal(err)
				}
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture := newShareFixture(t)
			attachExternalOrders(t, fixture)
			if err := fixture.store.SaveQueryPages([]model.QueryPage{{
				ID:      "qry_external",
				Name:    "外部查询",
				SQL:     "SELECT id FROM external_source.main.external_orders",
				MaxRows: 10,
			}}); err != nil {
				t.Fatal(err)
			}
			saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
				Name:     "查询分享",
				QueryIDs: []string{"qry_external"},
			})
			if err != nil {
				t.Fatal(err)
			}
			test.remove(t, fixture, saved.ID)
			fixture.manager.interfacesFn = func() []model.ShareInterface {
				return []model.ShareInterface{{
					Name:    "test-lan",
					Address: "127.0.0.1",
					Label:   "test-lan · 127.0.0.1",
				}}
			}
			_, err = fixture.manager.Start(context.Background(), model.ShareServiceStartRequest{
				InterfaceAddress: "127.0.0.1",
				Port:             41735,
			})
			if err == nil {
				t.Fatal("Start() succeeded with missing query snapshot artifact")
			}
			if fixture.manager.State().Running {
				t.Fatal("share service is running after query artifact validation failed")
			}
		})
	}
}

func TestEnablingShareRejectsMissingSnapshot(t *testing.T) {
	fixture := newShareFixture(t)
	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name: "重启校验",
		Datasets: []model.ShareDatasetSelection{
			{Schema: "main", Name: "orders"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.manager.SetShareEnabled(saved.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := removeFileIfExists(
		shareDatabasePath(fixture.manager.shareDataDir(saved.ID)),
	); err != nil {
		t.Fatal(err)
	}
	if err := fixture.manager.SetShareEnabled(saved.ID, true); err == nil {
		t.Fatal("SetShareEnabled(true) succeeded with a missing snapshot")
	}
}

func TestRefreshDoesNotBlockExistingShareReadsWhileStaging(t *testing.T) {
	t.Setenv("DUCKDB_REPORT_THREADS", "1")
	fixture := newShareFixture(t)
	saved, err := fixture.manager.SaveShare(context.Background(), model.SaveShareRequest{
		Name: "刷新隔离",
		Datasets: []model.ShareDatasetSelection{
			{Schema: "main", Name: "orders"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	heavyCtx, cancelHeavy := context.WithCancel(context.Background())
	heavyDone := make(chan error, 1)
	go func() {
		_, err := fixture.database.Query(heavyCtx, `
			SELECT max(md5(a.range::VARCHAR || ':' || b.range::VARCHAR))
			FROM range(10000) a
			CROSS JOIN range(10000) b
		`, 1)
		heavyDone <- err
	}()
	time.Sleep(100 * time.Millisecond)
	select {
	case err := <-heavyDone:
		t.Skipf("heavy source query finished before lock regression test: %v", err)
	default:
	}

	refreshDone := make(chan error, 1)
	go func() {
		_, err := fixture.manager.RefreshShareData(context.Background(), saved.ID)
		refreshDone <- err
	}()
	time.Sleep(100 * time.Millisecond)

	queryDone := make(chan error, 1)
	go func() {
		queryCtx, cancelQuery := context.WithTimeout(context.Background(), time.Second)
		defer cancelQuery()
		_, err := fixture.manager.queryDataset(
			queryCtx,
			saved.ID,
			saved.Datasets[0].ID,
			queryRequest{Page: 1, PageSize: 10},
		)
		queryDone <- err
	}()
	select {
	case err := <-queryDone:
		if err != nil {
			cancelHeavy()
			t.Fatalf("existing share query failed while refresh was staging: %v", err)
		}
	case <-time.After(1200 * time.Millisecond):
		cancelHeavy()
		t.Fatal("existing share query remained blocked while refresh was staging")
	}

	cancelHeavy()
	select {
	case <-heavyDone:
	case <-time.After(5 * time.Second):
		t.Fatal("heavy source query did not stop after cancellation")
	}
	select {
	case err := <-refreshDone:
		if err != nil {
			t.Fatalf("RefreshShareData() after source query cancellation: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RefreshShareData() did not complete after source query stopped")
	}
}
