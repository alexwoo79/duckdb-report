package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/model"
	duckdb "github.com/duckdb/duckdb-go/v2"
)

const (
	defaultDuckDBMemoryLimit = "60%"
	maxDuckDBThreads         = 1024
	erDiagramTableName       = "ER_DIAGRAM"
	snapshotDatabaseAlias    = "_duckdb_report_snapshot"
	snapshotCleanupTimeout   = 10 * time.Second
)

// CatalogSnapshot describes one database copied into a multi-catalog snapshot.
type CatalogSnapshot struct {
	Name string
	Path string
}

// DatabaseSnapshot contains the current database and every attached user
// database copied into an isolated directory. Paths are absolute.
type DatabaseSnapshot struct {
	CurrentCatalog string
	CurrentPath    string
	Catalogs       []CatalogSnapshot
}

// ReadOnlyAttachment identifies an additional DuckDB file to attach read-only
// while executing a query against an isolated snapshot.
type ReadOnlyAttachment struct {
	Name string
	Path string
}

var erDiagramRequiredColumns = []string{
	"sort_order",
	"relation_name",
	"source_catalog",
	"source_schema",
	"source_table",
	"source_columns",
	"target_catalog",
	"target_schema",
	"target_table",
	"target_columns",
}

var duckDBMemoryLimitPattern = regexp.MustCompile(
	`^[0-9]+(?:\.[0-9]+)?(?:B|KB|MB|GB|TB|%)$`,
)

var tableColumnTypePattern = regexp.MustCompile(
	`(?i)^(?:BOOLEAN|BOOL|TINYINT|SMALLINT|INTEGER|BIGINT|HUGEINT|UTINYINT|USMALLINT|UINTEGER|UBIGINT|UHUGEINT|REAL|FLOAT|DOUBLE|DECIMAL(?:\s*\(\s*[0-9]{1,3}\s*,\s*[0-9]{1,3}\s*\))?|NUMERIC(?:\s*\(\s*[0-9]{1,3}\s*,\s*[0-9]{1,3}\s*\))?|VARCHAR(?:\s*\(\s*[0-9]{1,9}\s*\))?|CHAR(?:\s*\(\s*[0-9]{1,9}\s*\))?|BPCHAR|TEXT|BLOB|BYTEA|BIT|DATE|TIME|TIME WITH TIME ZONE|TIMESTAMP|TIMESTAMP WITH TIME ZONE|TIMESTAMP_S|TIMESTAMP_MS|TIMESTAMP_NS|TIMESTAMPTZ|UUID|JSON|INTERVAL)(?:\s*\[\]){0,3}$`,
)

// Service is a serialized DuckDB session used for a workspace database.
// Operations are protected by a mutex because DuckDB is opened with a single
// connection. When baseDir is set, relative filesystem paths in SQL and API
// inputs are resolved against it rather than the process working directory.
type Service struct {
	mu      sync.Mutex
	db      *sql.DB
	path    string
	baseDir string
}

// Open opens the DuckDB database at path, configures thread and memory limits,
// and returns a serialized service. Relative SQL file paths use the process
// working directory; use [OpenWithBaseDir] to bind them to a workspace root.
func Open(ctx context.Context, path string) (*Service, error) {
	return OpenWithBaseDir(ctx, path, "")
}

// OpenWithBaseDir opens a database and resolves relative SQL file paths against
// baseDir instead of the process working directory.
func OpenWithBaseDir(ctx context.Context, path, baseDir string) (*Service, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("database path is empty")
	}
	if strings.TrimSpace(baseDir) != "" {
		absolute, err := filepath.Abs(baseDir)
		if err != nil {
			return nil, fmt.Errorf("resolve database base directory: %w", err)
		}
		baseDir = absolute
	}
	connector, err := duckdb.NewConnector(path, func(execer driver.ExecerContext) error {
		if baseDir == "" {
			return nil
		}
		query := "SET file_search_path = " + quoteLiteral(baseDir)
		if _, err := execer.ExecContext(context.Background(), query, nil); err != nil {
			return fmt.Errorf("set duckdb file search path: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("open duckdb: %w", err)
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect duckdb: %w", err)
	}
	if err := configureResources(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return &Service{db: db, path: path, baseDir: baseDir}, nil
}

func configureResources(ctx context.Context, db *sql.DB) error {
	query := fmt.Sprintf("SET threads = %d", duckDBThreads())
	if _, err := db.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("set duckdb threads: %w", err)
	}
	query = "SET memory_limit = " + quoteLiteral(duckDBMemoryLimit())
	if _, err := db.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("set duckdb memory limit: %w", err)
	}
	return nil
}

func duckDBThreads() int {
	value := strings.TrimSpace(os.Getenv("DUCKDB_REPORT_THREADS"))
	if value != "" {
		threads, err := strconv.Atoi(value)
		if err == nil && threads >= 1 && threads <= maxDuckDBThreads {
			return threads
		}
	}
	return max(1, runtime.NumCPU()/2)
}

func duckDBMemoryLimit() string {
	value := strings.ToUpper(strings.TrimSpace(
		os.Getenv("DUCKDB_REPORT_MEMORY_LIMIT"),
	))
	if duckDBMemoryLimitPattern.MatchString(value) {
		return value
	}
	return defaultDuckDBMemoryLimit
}

// Close releases the underlying DuckDB connection. It is safe to call on a nil
// service or a service that has not been opened.
func (s *Service) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	if err := s.db.Close(); err != nil {
		return fmt.Errorf("close duckdb: %w", err)
	}
	return nil
}

// Path returns the database path supplied when the service was opened.
func (s *Service) Path() string {
	return s.path
}

// Version returns the version reported by the connected DuckDB engine.
func (s *Service) Version(ctx context.Context) (string, error) {
	var version string
	if err := s.db.QueryRowContext(ctx, "SELECT version()").Scan(&version); err != nil {
		return "", fmt.Errorf("read duckdb version: %w", err)
	}
	return version, nil
}

// Snapshot copies the active database to a new DuckDB file at destination.
// It checkpoints the source before attaching the destination and fails if the
// destination is empty or already exists. Relative destinations are resolved
// against the service base directory when configured. An incomplete destination
// is removed when the copy fails or is canceled.
func (s *Service) Snapshot(ctx context.Context, destination string) error {
	if strings.TrimSpace(destination) == "" {
		return errors.New("snapshot destination is empty")
	}
	var err error
	destination, err = s.resolveFilePath(destination)
	if err != nil {
		return fmt.Errorf("resolve snapshot destination: %w", err)
	}
	if _, err := os.Stat(destination); err == nil {
		return fmt.Errorf("snapshot destination already exists: %s", destination)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect snapshot destination: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}
	var databaseName string
	if err := s.db.QueryRowContext(ctx, "SELECT current_database()").Scan(&databaseName); err != nil {
		return fmt.Errorf("read current database name: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, "CHECKPOINT"); err != nil {
		return fmt.Errorf("checkpoint before snapshot: %w", err)
	}
	return s.copyDatabaseLocked(ctx, databaseName, destination)
}

// SnapshotAll copies the current database and every attached user database
// into destinationDir. The current snapshot keeps its catalog name in the file
// name so reopening it preserves qualified references to that catalog. The
// destination directory must already exist and must not contain the generated
// snapshot files.
func (s *Service) SnapshotAll(
	ctx context.Context,
	destinationDir string,
) (DatabaseSnapshot, error) {
	if strings.TrimSpace(destinationDir) == "" {
		return DatabaseSnapshot{}, errors.New("snapshot directory is empty")
	}
	absoluteDir, err := filepath.Abs(destinationDir)
	if err != nil {
		return DatabaseSnapshot{}, fmt.Errorf("resolve snapshot directory: %w", err)
	}
	info, err := os.Stat(absoluteDir)
	if err != nil {
		return DatabaseSnapshot{}, fmt.Errorf("inspect snapshot directory: %w", err)
	}
	if !info.IsDir() {
		return DatabaseSnapshot{}, fmt.Errorf("snapshot destination is not a directory: %s", absoluteDir)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return DatabaseSnapshot{}, err
	}
	var currentDatabase string
	if err := s.db.QueryRowContext(ctx, "SELECT current_database()").Scan(&currentDatabase); err != nil {
		return DatabaseSnapshot{}, fmt.Errorf("read current database name: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT database_name
		FROM duckdb_databases()
		WHERE database_name NOT IN ('system', 'temp')
		ORDER BY database_name
	`)
	if err != nil {
		return DatabaseSnapshot{}, fmt.Errorf("list databases for snapshot: %w", err)
	}
	var databaseNames []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			_ = rows.Close()
			return DatabaseSnapshot{}, fmt.Errorf("scan database for snapshot: %w", err)
		}
		if name != currentDatabase {
			databaseNames = append(databaseNames, name)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return DatabaseSnapshot{}, fmt.Errorf("iterate databases for snapshot: %w", err)
	}
	if err := rows.Close(); err != nil {
		return DatabaseSnapshot{}, fmt.Errorf("close database list for snapshot: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, "CHECKPOINT"); err != nil {
		return DatabaseSnapshot{}, fmt.Errorf("checkpoint before snapshot: %w", err)
	}

	result := DatabaseSnapshot{
		CurrentCatalog: currentDatabase,
		CurrentPath: filepath.Join(
			absoluteDir,
			sanitizeSnapshotFilename(currentDatabase)+".duckdb",
		),
		Catalogs: make([]CatalogSnapshot, 0, len(databaseNames)),
	}
	if err := s.copyDatabaseLocked(ctx, currentDatabase, result.CurrentPath); err != nil {
		return DatabaseSnapshot{}, err
	}
	for index, name := range databaseNames {
		path := filepath.Join(absoluteDir, fmt.Sprintf("catalog-%03d.duckdb", index))
		if err := s.copyDatabaseLocked(ctx, name, path); err != nil {
			return DatabaseSnapshot{}, err
		}
		result.Catalogs = append(result.Catalogs, CatalogSnapshot{
			Name: name,
			Path: path,
		})
	}
	return result, nil
}

func (s *Service) copyDatabaseLocked(
	ctx context.Context,
	sourceDatabase string,
	destination string,
) (returnErr error) {
	if _, err := os.Stat(destination); err == nil {
		return fmt.Errorf("snapshot destination already exists: %s", destination)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect snapshot destination: %w", err)
	}
	if err := s.clearSnapshotAliasLocked(ctx); err != nil {
		return err
	}
	attach := fmt.Sprintf(
		"ATTACH %s AS %s (STORAGE_VERSION 'v1.0.0')",
		quoteLiteral(destination),
		quoteIdentifier(snapshotDatabaseAlias),
	)
	if _, err := s.db.ExecContext(ctx, attach); err != nil {
		if removeErr := removeSnapshotFile(destination); removeErr != nil {
			return fmt.Errorf("attach report snapshot: %w", errors.Join(err, removeErr))
		}
		return fmt.Errorf("attach report snapshot: %w", err)
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(
			context.WithoutCancel(ctx),
			snapshotCleanupTimeout,
		)
		defer cancel()
		if _, err := s.db.ExecContext(
			cleanupCtx,
			"DETACH "+quoteIdentifier(snapshotDatabaseAlias),
		); err != nil {
			returnErr = errors.Join(
				returnErr,
				fmt.Errorf("detach report snapshot: %w", err),
			)
		}
		if returnErr != nil {
			if removeErr := removeSnapshotFile(destination); removeErr != nil {
				returnErr = errors.Join(returnErr, removeErr)
			}
		}
	}()

	query := fmt.Sprintf(
		"COPY FROM DATABASE %s TO %s",
		quoteIdentifier(sourceDatabase),
		quoteIdentifier(snapshotDatabaseAlias),
	)
	if _, err := s.db.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("copy report snapshot: %w", err)
	}
	return nil
}

func (s *Service) clearSnapshotAliasLocked(ctx context.Context) error {
	cleanupCtx, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		snapshotCleanupTimeout,
	)
	defer cancel()
	var exists bool
	if err := s.db.QueryRowContext(
		cleanupCtx,
		"SELECT count(*) > 0 FROM duckdb_databases() WHERE database_name = ?",
		snapshotDatabaseAlias,
	).Scan(&exists); err != nil {
		return fmt.Errorf("inspect stale report snapshot: %w", err)
	}
	if !exists {
		return nil
	}
	if _, err := s.db.ExecContext(
		cleanupCtx,
		"DETACH "+quoteIdentifier(snapshotDatabaseAlias),
	); err != nil {
		return fmt.Errorf("detach stale report snapshot: %w", err)
	}
	return nil
}

func removeSnapshotFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove incomplete snapshot: %w", err)
	}
	return nil
}

func sanitizeSnapshotFilename(catalog string) string {
	var builder strings.Builder
	for _, character := range catalog {
		switch {
		case character >= 'a' && character <= 'z',
			character >= 'A' && character <= 'Z',
			character >= '0' && character <= '9',
			character == '-', character == '_':
			builder.WriteRune(character)
		default:
			builder.WriteByte('_')
		}
	}
	name := strings.Trim(builder.String(), "_")
	if name == "" {
		return "workspace"
	}
	return name
}

// Query executes SQL without named parameters. A non-positive limit defaults
// to 500 rows, and truncated results set [model.QueryResult.Truncated].
func (s *Service) Query(ctx context.Context, query string, limit int) (model.QueryResult, error) {
	return s.QueryWithNamed(ctx, query, limit, nil)
}

// QueryWithNamed executes SQL with DuckDB native named parameters and a row
// limit that defaults to 500 when non-positive. Relative file paths are
// resolved against the service base directory when configured.
func (s *Service) QueryWithNamed(
	ctx context.Context,
	query string,
	limit int,
	params map[string]any,
) (model.QueryResult, error) {
	if strings.TrimSpace(query) == "" {
		return model.QueryResult{}, errors.New("sql is empty")
	}
	if limit <= 0 {
		limit = 500
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	executable := query
	if s.baseDir != "" {
		executable = resolveSQLPaths(query, s.baseDir)
	}
	return queryDB(ctx, s.db, executable, query, limit, namedSQLArgs(params))
}

// QueryReadOnlyFileWithNamed runs a read-only named-parameter query against an
// isolated DuckDB snapshot file. A non-positive limit defaults to 500 rows.
func QueryReadOnlyFileWithNamed(
	ctx context.Context,
	path string,
	query string,
	limit int,
	params map[string]any,
) (model.QueryResult, error) {
	return QueryReadOnlyFileWithAttachments(ctx, path, query, limit, params, nil)
}

// QueryReadOnlyFileWithAttachments runs a read-only named-parameter query
// against an isolated DuckDB snapshot while attaching additional snapshot files
// read-only under their original catalog names.
func QueryReadOnlyFileWithAttachments(
	ctx context.Context,
	path string,
	query string,
	limit int,
	params map[string]any,
	attachments []ReadOnlyAttachment,
) (model.QueryResult, error) {
	if strings.TrimSpace(query) == "" {
		return model.QueryResult{}, errors.New("sql is empty")
	}
	if limit <= 0 {
		limit = 500
	}
	db, err := sql.Open("duckdb", readOnlyDSNPath(path))
	if err != nil {
		return model.QueryResult{}, fmt.Errorf("open snapshot: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return model.QueryResult{}, fmt.Errorf("connect snapshot: %w", err)
	}
	if err := attachReadOnlySnapshots(ctx, db, attachments); err != nil {
		return model.QueryResult{}, err
	}
	return queryDB(ctx, db, query, query, limit, namedSQLArgs(params))
}

// ValidateReadOnlyFileWithAttachments verifies that an isolated snapshot and
// every required attachment can be opened read-only.
func ValidateReadOnlyFileWithAttachments(
	ctx context.Context,
	path string,
	attachments []ReadOnlyAttachment,
) error {
	db, err := sql.Open("duckdb", readOnlyDSNPath(path))
	if err != nil {
		return fmt.Errorf("open snapshot: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("connect snapshot: %w", err)
	}
	return attachReadOnlySnapshots(ctx, db, attachments)
}

func attachReadOnlySnapshots(
	ctx context.Context,
	db *sql.DB,
	attachments []ReadOnlyAttachment,
) error {
	seen := make(map[string]struct{}, len(attachments))
	for _, attachment := range attachments {
		name := strings.TrimSpace(attachment.Name)
		path := strings.TrimSpace(attachment.Path)
		if name == "" || path == "" {
			return errors.New("snapshot attachment name and path are required")
		}
		if _, exists := seen[name]; exists {
			return fmt.Errorf("duplicate snapshot attachment %q", name)
		}
		seen[name] = struct{}{}
		statement := fmt.Sprintf(
			"ATTACH %s AS %s (READ_ONLY)",
			quoteLiteral(path),
			quoteIdentifier(name),
		)
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("attach snapshot %q: %w", name, err)
		}
	}
	return nil
}

func readOnlyDSNPath(path string) string {
	return path + "?access_mode=read_only"
}

func namedSQLArgs(params map[string]any) []any {
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	args := make([]any, 0, len(keys))
	for _, key := range keys {
		args = append(args, sql.Named(key, params[key]))
	}
	return args
}

func queryDB(
	ctx context.Context,
	db *sql.DB,
	executable,
	original string,
	limit int,
	args []any,
) (model.QueryResult, error) {
	started := time.Now()
	rows, err := db.QueryContext(ctx, executable, args...)
	if err != nil {
		return model.QueryResult{}, fmt.Errorf("execute sql: %w", err)
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return model.QueryResult{}, fmt.Errorf("read result columns: %w", err)
	}
	result := model.QueryResult{
		Columns:     columns,
		Rows:        make([][]any, 0),
		ExecutedSQL: original,
	}
	if len(columns) == 0 {
		result.ElapsedMS = time.Since(started).Milliseconds()
		return result, nil
	}

	for rows.Next() {
		if len(result.Rows) >= limit {
			result.Truncated = true
			break
		}
		values := make([]any, len(columns))
		destinations := make([]any, len(columns))
		for i := range values {
			destinations[i] = &values[i]
		}
		if err := rows.Scan(destinations...); err != nil {
			return model.QueryResult{}, fmt.Errorf("scan query result: %w", err)
		}
		for i := range values {
			values[i] = normalizeValue(values[i])
		}
		result.Rows = append(result.Rows, values)
	}
	if err := rows.Err(); err != nil {
		return model.QueryResult{}, fmt.Errorf("iterate query result: %w", err)
	}
	result.RowCount = len(result.Rows)
	result.ElapsedMS = time.Since(started).Milliseconds()
	return result, nil
}

// ValidateSyntax parses SQL without executing statements.
func (s *Service) ValidateSyntax(ctx context.Context, query string) error {
	if strings.TrimSpace(query) == "" {
		return errors.New("sql is empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.tableNamesLocked(ctx, query)
	if err != nil {
		return err
	}
	return nil
}

// TableNames parses SQL and extracts referenced table names without executing it.
func (s *Service) TableNames(ctx context.Context, query string) ([]string, error) {
	if strings.TrimSpace(query) == "" {
		return nil, errors.New("sql is empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tableNamesLocked(ctx, query)
}

func (s *Service) tableNamesLocked(ctx context.Context, query string) ([]string, error) {
	connection, err := s.db.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("acquire duckdb connection: %w", err)
	}
	defer connection.Close()
	names, err := duckdb.GetTableNames(connection, query, true)
	if err != nil {
		return nil, fmt.Errorf("parse sql: %w", err)
	}
	return names, nil
}

// Explain validates query binding and asks DuckDB to plan the query without
// executing it.
func (s *Service) Explain(ctx context.Context, query string) error {
	if strings.TrimSpace(query) == "" {
		return errors.New("sql is empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	executable := query
	if s.baseDir != "" {
		executable = resolveSQLPaths(query, s.baseDir)
	}
	rows, err := s.db.QueryContext(ctx, "EXPLAIN "+executable)
	if err != nil {
		return fmt.Errorf("explain sql: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate explain plan: %w", err)
	}
	return nil
}

func quoteIdentifier(value string) string {
	return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
}

func quoteLiteral(value string) string {
	return `'` + strings.ReplaceAll(value, `'`, `''`) + `'`
}

func normalizeValue(value any) any {
	switch typed := value.(type) {
	case []byte:
		return string(typed)
	case time.Time:
		return typed.Format(time.RFC3339)
	case fmt.Stringer:
		return typed.String()
	case nil:
		return nil
	default:
		return typed
	}
}
