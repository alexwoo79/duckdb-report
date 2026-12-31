package database

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshotDirectFileCopySupported(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		goos string
		want bool
	}{
		{
			name: "windows uses sql copy",
			goos: "windows",
			want: false,
		},
		{
			name: "darwin copies file",
			goos: "darwin",
			want: true,
		},
		{
			name: "linux copies file",
			goos: "linux",
			want: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := snapshotDirectFileCopySupported(tt.goos); got != tt.want {
				t.Fatalf(
					"snapshotDirectFileCopySupported(%q) = %v, want %v",
					tt.goos,
					got,
					tt.want,
				)
			}
		})
	}
}

func TestServiceSnapshotInMemoryPreservesSelfReferencingForeignKeys(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	snapshotPath := filepath.Join(root, "snapshot.duckdb")
	source, err := Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := source.Close(); closeErr != nil {
			t.Errorf("source Close() error = %v", closeErr)
		}
	})
	if _, err := source.Query(context.Background(), `
		CREATE SEQUENCE used_seq START 100;
		CREATE SEQUENCE unused_seq START 5;
		CREATE TABLE departments (
			department_id INTEGER PRIMARY KEY
		);
		CREATE TABLE employees (
			employee_id INTEGER PRIMARY KEY,
			department_id INTEGER NOT NULL REFERENCES departments(department_id),
			manager_employee_id INTEGER REFERENCES employees(employee_id),
			name VARCHAR NOT NULL,
			upper_name VARCHAR GENERATED ALWAYS AS (upper(name)) VIRTUAL
		);
		CREATE TABLE projects (
			project_id INTEGER PRIMARY KEY,
			owner_employee_id INTEGER NOT NULL REFERENCES employees(employee_id)
		);
		CREATE INDEX employees_name_idx ON employees(name);
		CREATE VIEW employee_names AS
			SELECT employee_id, name, upper_name FROM employees;
		CREATE MACRO double_project_id(value) AS value * 2;
		INSERT INTO departments VALUES (1);
		INSERT INTO employees
			(employee_id, department_id, manager_employee_id, name)
		VALUES (1, 1, NULL, 'root');
		INSERT INTO employees
			(employee_id, department_id, manager_employee_id, name)
		VALUES (2, 1, 1, 'child');
		INSERT INTO employees
			(employee_id, department_id, manager_employee_id, name)
		VALUES (3, 1, 2, 'grandchild');
		INSERT INTO projects VALUES (10, 2);
		INSERT INTO projects VALUES (11, 3);
		SELECT nextval('used_seq');
		SELECT nextval('used_seq');
	`, 100); err != nil {
		t.Fatal(err)
	}
	if err := source.Snapshot(context.Background(), snapshotPath); err != nil {
		t.Fatalf("Snapshot() with self-referencing foreign keys: %v", err)
	}

	snapshot, err := Open(context.Background(), snapshotPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := snapshot.Close(); closeErr != nil {
			t.Errorf("snapshot Close() error = %v", closeErr)
		}
	})
	result, err := snapshot.Query(context.Background(), `
		SELECT
			(SELECT count(*) FROM employees),
			(SELECT count(*) FROM projects),
			(SELECT upper_name FROM employees WHERE employee_id = 3),
			(SELECT count(*)
			 FROM projects p
			 JOIN employees e ON e.employee_id = p.owner_employee_id
			 JOIN employees m ON m.employee_id = e.manager_employee_id),
			(SELECT count(*) FROM employee_names),
			(SELECT double_project_id(10)),
			(SELECT nextval('used_seq')),
			(SELECT nextval('unused_seq'))
	`, 10)
	if err != nil {
		t.Fatal(err)
	}
	if result.RowCount != 1 ||
		fmt.Sprint(result.Rows[0][0]) != "3" ||
		fmt.Sprint(result.Rows[0][1]) != "2" ||
		fmt.Sprint(result.Rows[0][2]) != "GRANDCHILD" ||
		fmt.Sprint(result.Rows[0][3]) != "2" ||
		fmt.Sprint(result.Rows[0][4]) != "3" ||
		fmt.Sprint(result.Rows[0][5]) != "20" ||
		fmt.Sprint(result.Rows[0][6]) != "102" ||
		fmt.Sprint(result.Rows[0][7]) != "5" {
		t.Fatalf("snapshot query = %#v", result.Rows)
	}
	var foreignKeyCount int
	if err := snapshot.db.QueryRowContext(context.Background(), `
		SELECT count(*)
		FROM duckdb_constraints()
		WHERE database_name = current_database()
		  AND constraint_type = 'FOREIGN KEY'
	`).Scan(&foreignKeyCount); err != nil {
		t.Fatal(err)
	}
	if foreignKeyCount != 3 {
		t.Fatalf("snapshot foreign key count = %d, want 3", foreignKeyCount)
	}
}

func TestServiceSQLSnapshotCopyWithRowIDShadowAndCompositeForeignKeys(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	source, err := Open(
		context.Background(),
		filepath.Join(root, "workspace.duckdb"),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := source.Close(); closeErr != nil {
			t.Errorf("source Close() error = %v", closeErr)
		}
	})
	externalPath := filepath.Join(root, "external.duckdb")
	snapshotPath := filepath.Join(root, "snapshot.duckdb")
	if _, err := source.Query(context.Background(), fmt.Sprintf(`
		ATTACH %s AS external_source;
		CREATE TABLE external_source.main.departments (
			department_id INTEGER PRIMARY KEY,
			parent_department_id INTEGER
				REFERENCES external_source.main.departments(department_id)
		);
		CREATE TABLE external_source.main.nodes (
			rowid INTEGER,
			id INTEGER UNIQUE,
			department_id INTEGER NOT NULL
				REFERENCES external_source.main.departments(department_id),
			parent_id INTEGER
				REFERENCES external_source.main.nodes(id),
			secondary_parent_id INTEGER
				REFERENCES external_source.main.nodes(id),
			label VARCHAR NOT NULL
		);
		CREATE TABLE external_source.main.node_details (
			detail_id INTEGER PRIMARY KEY,
			node_id INTEGER NOT NULL
				REFERENCES external_source.main.nodes(id)
		);
		CREATE TABLE external_source.main.categories (
			tenant INTEGER,
			id INTEGER,
			parent_tenant INTEGER,
			parent_id INTEGER,
			label VARCHAR,
			UNIQUE (tenant, id),
			FOREIGN KEY (parent_tenant, parent_id)
				REFERENCES external_source.main.categories(tenant, id)
		);
		INSERT INTO external_source.main.departments VALUES (1, NULL);
		INSERT INTO external_source.main.departments VALUES (2, 1);
		INSERT INTO external_source.main.nodes
			(rowid, id, department_id, parent_id, secondary_parent_id, label)
		VALUES (100, NULL, 1, NULL, NULL, 'dup1');
		INSERT INTO external_source.main.nodes
			(rowid, id, department_id, parent_id, secondary_parent_id, label)
		VALUES (200, NULL, 1, NULL, NULL, 'dup2');
		INSERT INTO external_source.main.nodes
			(rowid, id, department_id, parent_id, secondary_parent_id, label)
		VALUES (300, 1, 1, NULL, NULL, 'root');
		INSERT INTO external_source.main.nodes
			(rowid, id, department_id, parent_id, secondary_parent_id, label)
		VALUES (400, 2, 2, 1, NULL, 'child');
		INSERT INTO external_source.main.nodes
			(rowid, id, department_id, parent_id, secondary_parent_id, label)
		VALUES (500, 3, 2, 2, 1, 'grandchild');
		INSERT INTO external_source.main.node_details VALUES (1, 1);
		INSERT INTO external_source.main.node_details VALUES (2, 3);
		INSERT INTO external_source.main.categories
			(tenant, id, parent_tenant, parent_id, label)
		VALUES (1, 1, NULL, NULL, 'root');
		INSERT INTO external_source.main.categories
			(tenant, id, parent_tenant, parent_id, label)
		VALUES (1, 2, 1, 1, 'child');
		INSERT INTO external_source.main.categories
			(tenant, id, parent_tenant, parent_id, label)
		VALUES (2, 2, NULL, 1, 'partial null root');
		INSERT INTO external_source.main.categories
			(tenant, id, parent_tenant, parent_id, label)
		VALUES (1, 3, 1, 2, 'grandchild');
	`, quoteLiteral(externalPath)), 100); err != nil {
		t.Fatal(err)
	}

	if err := source.copyDatabaseLocked(
		context.Background(),
		snapshotDatabaseFile{
			Name: "external_source",
			Path: externalPath,
			Type: "duckdb",
		},
		snapshotPath,
	); err != nil {
		t.Fatalf("SQL snapshot copy: %v", err)
	}

	snapshot, err := Open(context.Background(), snapshotPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := snapshot.Close(); closeErr != nil {
			t.Errorf("snapshot Close() error = %v", closeErr)
		}
	})
	result, err := snapshot.Query(context.Background(), `
		SELECT
			(SELECT count(*) FROM nodes),
			(SELECT count(*) FROM node_details),
			(SELECT count(*) FROM categories),
			(SELECT count(*)
			 FROM node_details d
			 JOIN nodes n ON n.id = d.node_id
			 JOIN nodes p ON p.id = n.parent_id
			 JOIN departments dept ON dept.department_id = n.department_id),
			(SELECT count(*)
			 FROM categories c
			 JOIN categories p
			   ON p.tenant = c.parent_tenant
			  AND p.id = c.parent_id),
			(SELECT count(*)
			 FROM duckdb_constraints()
			 WHERE table_name = 'nodes'
			   AND constraint_type = 'FOREIGN KEY'),
			(SELECT rowid FROM nodes WHERE id = 3),
			(SELECT count(*)
			 FROM duckdb_tables()
			 WHERE database_name = 'temp'
			   AND table_name LIKE '__duckdb_report_snapshot_%')
	`, 10)
	if err != nil {
		t.Fatal(err)
	}
	if result.RowCount != 1 ||
		fmt.Sprint(result.Rows[0][0]) != "5" ||
		fmt.Sprint(result.Rows[0][1]) != "2" ||
		fmt.Sprint(result.Rows[0][2]) != "4" ||
		fmt.Sprint(result.Rows[0][3]) != "1" ||
		fmt.Sprint(result.Rows[0][4]) != "2" ||
		fmt.Sprint(result.Rows[0][5]) != "3" ||
		fmt.Sprint(result.Rows[0][6]) != "500" ||
		fmt.Sprint(result.Rows[0][7]) != "0" {
		t.Fatalf("SQL snapshot query = %#v", result.Rows)
	}
}

func TestServiceSnapshotAllInMemoryCatalogsWithSelfReferencingForeignKeys(
	t *testing.T,
) {
	t.Parallel()
	root := t.TempDir()
	service, err := Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := service.Close(); closeErr != nil {
			t.Errorf("service Close() error = %v", closeErr)
		}
	})
	if _, err := service.Query(context.Background(), `
		ATTACH ':memory:' AS external_source;
		CREATE TABLE current_nodes (
			id INTEGER PRIMARY KEY,
			parent_id INTEGER REFERENCES current_nodes(id)
		);
		CREATE TABLE external_source.main.external_nodes (
			id INTEGER PRIMARY KEY,
			parent_id INTEGER
				REFERENCES external_source.main.external_nodes(id)
		);
		INSERT INTO current_nodes VALUES (1, NULL);
		INSERT INTO current_nodes VALUES (2, 1);
		INSERT INTO external_source.main.external_nodes VALUES (10, NULL);
		INSERT INTO external_source.main.external_nodes VALUES (20, 10);
	`, 100); err != nil {
		t.Fatal(err)
	}
	snapshotDir := filepath.Join(root, "snapshot")
	if err := os.MkdirAll(snapshotDir, 0o700); err != nil {
		t.Fatal(err)
	}
	snapshot, err := service.SnapshotAll(context.Background(), snapshotDir)
	if err != nil {
		t.Fatalf("SnapshotAll() with self-referencing foreign keys: %v", err)
	}
	if snapshot.CurrentCatalog != "memory" ||
		snapshot.CurrentPath != filepath.Join(snapshotDir, "memory.duckdb") ||
		len(snapshot.Catalogs) != 1 ||
		snapshot.Catalogs[0].Name != "external_source" {
		t.Fatalf("SnapshotAll() = %#v", snapshot)
	}
	result, err := QueryReadOnlyFileWithAttachments(
		context.Background(),
		snapshot.CurrentPath,
		`
			SELECT
				(SELECT count(*) FROM memory.main.current_nodes),
				(SELECT count(*) FROM external_source.main.external_nodes)
		`,
		10,
		nil,
		[]ReadOnlyAttachment{{
			Name: snapshot.Catalogs[0].Name,
			Path: snapshot.Catalogs[0].Path,
		}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.RowCount != 1 ||
		fmt.Sprint(result.Rows[0][0]) != "2" ||
		fmt.Sprint(result.Rows[0][1]) != "2" {
		t.Fatalf("multi-catalog self-referencing snapshot = %#v", result.Rows)
	}
}
