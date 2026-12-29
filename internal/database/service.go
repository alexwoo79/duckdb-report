package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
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

type snapshotDatabaseFile struct {
	Name     string
	Path     string
	ReadOnly bool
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
// File-backed databases are checkpointed and copied directly so foreign keys
// are not revalidated by COPY FROM DATABASE. In-memory databases use the legacy
// database-copy path. An incomplete destination is removed on failure or when
// canceled.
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
	sourcePath, err := s.snapshotSourcePath(s.path)
	if err != nil {
		return err
	}
	if sourcePath == "" {
		return s.copyDatabaseLocked(ctx, databaseName, destination)
	}
	if err := s.checkpointSnapshotDatabaseLocked(ctx, databaseName); err != nil {
		return err
	}
	if err := copySnapshotFileSet(ctx, sourcePath, destination); err != nil {
		return fmt.Errorf("copy report snapshot: %w", err)
	}
	return nil
}

// SnapshotAll copies the current database and every attached user database
// into destinationDir. The current snapshot keeps its catalog name in the file
// name so reopening it preserves qualified references to that catalog. The
// destination directory must already exist and must not contain the generated
// snapshot files. Writable file-backed catalogs are checkpointed and copied
// directly to avoid COPY FROM DATABASE foreign-key ordering failures.
func (s *Service) SnapshotAll(
	ctx context.Context,
	destinationDir string,
) (result DatabaseSnapshot, returnErr error) {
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

	databases, err := s.snapshotDatabasesLocked(ctx)
	if err != nil {
		return DatabaseSnapshot{}, err
	}
	for _, database := range databases {
		if database.Path == "" || database.ReadOnly {
			continue
		}
		if err := s.checkpointSnapshotDatabaseLocked(ctx, database.Name); err != nil {
			return DatabaseSnapshot{}, err
		}
	}

	currentDatabase := databases[0].Name
	result = DatabaseSnapshot{
		CurrentCatalog: currentDatabase,
		CurrentPath: filepath.Join(
			absoluteDir,
			sanitizeSnapshotFilename(currentDatabase)+".duckdb",
		),
		Catalogs: make([]CatalogSnapshot, 0, len(databases)-1),
	}

	created := make([]string, 0, len(databases))
	defer func() {
		if returnErr == nil {
			return
		}
		returnErr = errors.Join(
			returnErr,
			removeSnapshotFiles(created...),
		)
	}()

	for index, database := range databases {
		destination := result.CurrentPath
		if index > 0 {
			destination = filepath.Join(
				absoluteDir,
				fmt.Sprintf("catalog-%03d.duckdb", index-1),
			)
		}
		if err := s.copySnapshotDatabaseLocked(
			ctx,
			database,
			destination,
		); err != nil {
			return DatabaseSnapshot{}, err
		}
		created = append(created, destination)
		if index == 0 {
			continue
		}
		result.Catalogs = append(result.Catalogs, CatalogSnapshot{
			Name: database.Name,
			Path: destination,
		})
	}
	return result, nil
}

func (s *Service) snapshotDatabasesLocked(
	ctx context.Context,
) ([]snapshotDatabaseFile, error) {
	var currentDatabase string
	if err := s.db.QueryRowContext(
		ctx,
		"SELECT current_database()",
	).Scan(&currentDatabase); err != nil {
		return nil, fmt.Errorf("read current database name: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT database_name, path, readonly
		FROM duckdb_databases()
		WHERE database_name NOT IN ('system', 'temp')
		ORDER BY database_name
	`)
	if err != nil {
		return nil, fmt.Errorf("list databases for snapshot: %w", err)
	}
	attached := make([]snapshotDatabaseFile, 0)
	for rows.Next() {
		var (
			name     string
			path     sql.NullString
			readOnly bool
		)
		if err := rows.Scan(&name, &path, &readOnly); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan database for snapshot: %w", err)
		}
		if name == currentDatabase {
			continue
		}
		resolved, err := s.snapshotSourcePath(path.String)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		attached = append(attached, snapshotDatabaseFile{
			Name:     name,
			Path:     resolved,
			ReadOnly: readOnly,
		})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("iterate databases for snapshot: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close database list for snapshot: %w", err)
	}
	currentPath, err := s.snapshotSourcePath(s.path)
	if err != nil {
		return nil, err
	}
	result := make([]snapshotDatabaseFile, 0, len(attached)+1)
	result = append(result, snapshotDatabaseFile{
		Name: currentDatabase,
		Path: currentPath,
	})
	result = append(result, attached...)
	return result, nil
}

func (s *Service) snapshotSourcePath(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" ||
		strings.EqualFold(value, ":memory:") ||
		hasURIScheme(value) {
		return "", nil
	}
	if s.baseDir != "" && !filepath.IsAbs(value) {
		value = filepath.Join(s.baseDir, filepath.FromSlash(value))
	}
	absolute, err := filepath.Abs(value)
	if err != nil {
		return "", fmt.Errorf("resolve snapshot source path: %w", err)
	}
	return absolute, nil
}

func (s *Service) checkpointSnapshotDatabaseLocked(
	ctx context.Context,
	databaseName string,
) error {
	query := "CHECKPOINT " + quoteIdentifier(databaseName)
	if _, err := s.db.ExecContext(ctx, query); err != nil {
		return fmt.Errorf(
			"checkpoint database %q before snapshot: %w",
			databaseName,
			err,
		)
	}
	return nil
}

func (s *Service) copySnapshotDatabaseLocked(
	ctx context.Context,
	database snapshotDatabaseFile,
	destination string,
) error {
	if database.Path == "" {
		return s.copyDatabaseLocked(ctx, database.Name, destination)
	}
	if err := copySnapshotFileSet(
		ctx,
		database.Path,
		destination,
	); err != nil {
		return fmt.Errorf(
			"copy report snapshot for database %q: %w",
			database.Name,
			err,
		)
	}
	return nil
}

func copySnapshotFileSet(
	ctx context.Context,
	source string,
	destination string,
) error {
	// Read-only databases cannot be checkpointed, so retain a non-empty WAL with
	// the copied database file when one is present.
	if err := copySnapshotFile(ctx, source, destination); err != nil {
		return err
	}
	walSource := source + ".wal"
	info, err := os.Stat(walSource)
	if errors.Is(err, os.ErrNotExist) || (err == nil && info.Size() == 0) {
		return nil
	}
	if err != nil {
		return errors.Join(
			fmt.Errorf("inspect snapshot WAL: %w", err),
			removeSnapshotFiles(destination),
		)
	}
	if err := copySnapshotFile(ctx, walSource, destination+".wal"); err != nil {
		return errors.Join(
			err,
			removeSnapshotFiles(destination),
		)
	}
	return nil
}

func copySnapshotFile(
	ctx context.Context,
	source string,
	destination string,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := os.Stat(source)
	if err != nil {
		return fmt.Errorf("inspect snapshot source %q: %w", source, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("snapshot source %q is not a regular file", source)
	}
	input, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("open snapshot source %q: %w", source, err)
	}
	output, err := os.OpenFile(
		destination,
		os.O_WRONLY|os.O_CREATE|os.O_EXCL,
		0o600,
	)
	if err != nil {
		_ = input.Close()
		return fmt.Errorf("create snapshot destination %q: %w", destination, err)
	}
	_, copyErr := io.Copy(output, snapshotContextReader{ctx: ctx, reader: input})
	syncErr := output.Sync()
	closeOutputErr := output.Close()
	closeInputErr := input.Close()
	if err := errors.Join(
		copyErr,
		syncErr,
		closeOutputErr,
		closeInputErr,
	); err != nil {
		return errors.Join(
			fmt.Errorf("copy snapshot file: %w", err),
			removeSnapshotFiles(destination),
		)
	}
	return nil
}

type snapshotContextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r snapshotContextReader) Read(buffer []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(buffer)
}

func removeSnapshotFiles(paths ...string) error {
	var result error
	for _, path := range paths {
		for _, candidate := range []string{path, path + ".wal"} {
			if err := os.Remove(candidate); err != nil &&
				!errors.Is(err, os.ErrNotExist) {
				result = errors.Join(result, err)
			}
		}
	}
	return result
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
