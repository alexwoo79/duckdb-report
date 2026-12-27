package model

const (
	// PresetDataSource identifies a data-source preset.
	PresetDataSource = "datasource"
	// PresetSQLSet identifies a SQL execution preset.
	PresetSQLSet = "sqlset"
	// PresetReport identifies a QMD report preset.
	PresetReport = "report"
	// PresetOutput identifies an output or export preset.
	PresetOutput = "output"

	// StepImport imports or attaches a data source.
	StepImport = "import"
	// StepSQL executes a SQL query or SQL file.
	StepSQL = "sql"
	// StepRender renders a QMD report.
	StepRender = "render"
	// StepExport packages or exports completed outputs.
	StepExport = "export"
)

// Preset is a reusable named configuration for workflow steps of one type.
// Type matches one of the Preset* constants, and Params holds the values used
// when a step references this preset.
type Preset struct {
	ID          string            `json:"id"`
	Type        string            `json:"type"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Params      map[string]string `json:"params"`
}

// Step is one stage in a workflow. Kind matches a Step* constant, PresetID
// references Workflow.Presets, and Overrides replace individual preset values.
type Step struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Kind      string            `json:"kind"`
	PresetID  string            `json:"presetId"`
	Overrides map[string]string `json:"overrides,omitempty"`
	Enabled   bool              `json:"enabled"`
}

// Workflow is the persisted automation definition for a workspace. It combines
// reusable presets with an ordered list of steps and runtime parameters.
type Workflow struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Runtime     map[string]string `json:"runtime"`
	Steps       []Step            `json:"steps"`
	Presets     []Preset          `json:"presets"`
}

// FileRef identifies a workspace file by display name and relative path.
type FileRef struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// WorkspaceFileEvent describes a file change observed under a workspace root.
type WorkspaceFileEvent struct {
	Path      string `json:"path"`
	Kind      string `json:"kind"`
	Operation string `json:"operation"`
}

// Source describes a data file or database attached to the workspace database.
// Kind identifies the source format; Table and Sheet name its DuckDB target.
type Source struct {
	Kind  string `json:"kind"`
	Path  string `json:"path"`
	Table string `json:"table"`
	Sheet string `json:"sheet,omitempty"`
}

// TableRef identifies a table or view in a DuckDB catalog, schema, and name.
type TableRef struct {
	Catalog string `json:"catalog"`
	Schema  string `json:"schema"`
	Name    string `json:"name"`
	Type    string `json:"type"`
}

// DatabaseRef describes a DuckDB database available to the workspace,
// including its file path and whether it is attached read-only or as current.
type DatabaseRef struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Type      string `json:"type"`
	ReadOnly  bool   `json:"readOnly"`
	IsCurrent bool   `json:"isCurrent"`
}

// ColumnRef describes one table column, its DuckDB type, and nullability.
type ColumnRef struct {
	Name         string `json:"name"`
	Type         string `json:"type"`
	Nullable     bool   `json:"nullable"`
	DefaultValue string `json:"defaultValue"`
}

// SQLCompletionTable is a table or view entry in the SQL completion catalog.
type SQLCompletionTable struct {
	Catalog string      `json:"catalog"`
	Schema  string      `json:"schema"`
	Name    string      `json:"name"`
	Type    string      `json:"type"`
	Columns []ColumnRef `json:"columns"`
}

// SQLCompletionFunction describes a DuckDB function offered by completion.
type SQLCompletionFunction struct {
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Signature   string `json:"signature"`
	Description string `json:"description"`
}

// SQLCompletionCatalog is the table, function, and keyword metadata used to
// power SQL autocomplete in the desktop and CLI experiences.
type SQLCompletionCatalog struct {
	Tables    []SQLCompletionTable    `json:"tables"`
	Functions []SQLCompletionFunction `json:"functions"`
	Keywords  []string                `json:"keywords"`
}

// SQLParserSuggestion is a fallback completion proposed for a query prefix.
type SQLParserSuggestion struct {
	Suggestion string `json:"suggestion"`
	Start      int    `json:"start"`
	Kind       string `json:"kind"`
	Score      int    `json:"score"`
	ExtraChar  string `json:"extraChar"`
}

// Environment reports detected DuckDB, Quarto, R, Python, Jupyter, and PDF
// capabilities for the current workspace.
type Environment struct {
	DuckDBVersion    string `json:"duckdbVersion"`
	QuartoPath       string `json:"quartoPath"`
	QuartoVersion    string `json:"quartoVersion"`
	RPath            string `json:"rPath"`
	RVersion         string `json:"rVersion"`
	PythonPath       string `json:"pythonPath"`
	PythonVersion    string `json:"pythonVersion"`
	JupyterAvailable bool   `json:"jupyterAvailable"`
	PDFAvailable     bool   `json:"pdfAvailable"`
}

// AppSettings contains user preferences persisted between application runs.
type AppSettings struct {
	DisplayName string `json:"displayName"`
	Workspace   string `json:"workspace"`
	UIFontSize  int    `json:"uiFontSize"`
}

// SettingsInfo combines persisted preferences with resolved workspace and
// version information for display in the settings interface.
type SettingsInfo struct {
	DisplayName       string `json:"displayName"`
	Version           string `json:"version"`
	Build             string `json:"build"`
	Workspace         string `json:"workspace"`
	CurrentWorkspace  string `json:"currentWorkspace"`
	DefaultWorkspace  string `json:"defaultWorkspace"`
	SettingsPath      string `json:"settingsPath"`
	WorkspaceOverride bool   `json:"workspaceOverride"`
	UIFontSize        int    `json:"uiFontSize"`
}

// UpdateInfo describes the result of checking the latest application release.
type UpdateInfo struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	Available      bool   `json:"available"`
	ReleaseName    string `json:"releaseName"`
	ReleaseURL     string `json:"releaseUrl"`
	PublishedAt    string `json:"publishedAt"`
	ReleaseNotes   string `json:"releaseNotes"`
	AssetName      string `json:"assetName"`
	AssetSize      int64  `json:"assetSize"`
}

// UpdateDownload identifies a verified update package stored on disk.
type UpdateDownload struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// Bootstrap is the initial application state returned to the desktop UI,
// including workspace files, databases, tables, runs, query pages, settings,
// and detected runtime tools.
type Bootstrap struct {
	Workspace   string        `json:"workspace"`
	Database    string        `json:"database"`
	Workflow    Workflow      `json:"workflow"`
	SQLFiles    []FileRef     `json:"sqlFiles"`
	Templates   []FileRef     `json:"templates"`
	Workflows   []FileRef     `json:"workflows"`
	Databases   []DatabaseRef `json:"databases"`
	Tables      []TableRef    `json:"tables"`
	Sources     []Source      `json:"sources"`
	Runs        []RunInfo     `json:"runs"`
	QueryPages  []QueryPage   `json:"queryPages"`
	Environment Environment   `json:"environment"`
	Settings    SettingsInfo  `json:"settings"`
}

// QueryResult is the tabular result of a SQL query or table operation.
// Truncated reports whether additional rows were available beyond the requested
// row limit.
type QueryResult struct {
	Columns      []string `json:"columns"`
	Rows         [][]any  `json:"rows"`
	RowCount     int      `json:"rowCount"`
	Truncated    bool     `json:"truncated"`
	ElapsedMS    int64    `json:"elapsedMs"`
	ExecutedSQL  string   `json:"executedSql"`
	RowsAffected int64    `json:"rowsAffected"`
}

const (
	// TableWriteInsert inserts a new row into a table.
	TableWriteInsert = "insert"
	// TableWriteUpdate updates rows matching TableWriteRequest.Filters.
	TableWriteUpdate = "update"
)

// TableValue assigns a value, or an explicit NULL, to one column.
type TableValue struct {
	Column string `json:"column"`
	Value  string `json:"value"`
	Null   bool   `json:"null"`
}

// TableFilter restricts a table update to matching rows.
type TableFilter struct {
	Column   string `json:"column"`
	Operator string `json:"operator"`
	Value    string `json:"value"`
}

// TableWriteRequest describes a row insert or filtered row update.
type TableWriteRequest struct {
	Operation string        `json:"operation"`
	Table     TableRef      `json:"table"`
	Values    []TableValue  `json:"values"`
	Filters   []TableFilter `json:"filters"`
}

// TableWriteResult reports the table mutation, affected row count, and
// generated SQL.
type TableWriteResult struct {
	Table        TableRef `json:"table"`
	Operation    string   `json:"operation"`
	RowsAffected int64    `json:"rowsAffected"`
	SQL          string   `json:"sql"`
}

// TableRelation describes a physical foreign key or workflow relationship
// between two tables, including participating columns and cardinality.
type TableRelation struct {
	Name          string   `json:"name"`
	Label         string   `json:"label,omitempty"`
	Cardinality   string   `json:"cardinality,omitempty"`
	Direction     string   `json:"direction"`
	Source        TableRef `json:"source"`
	SourceColumns []string `json:"sourceColumns"`
	Target        TableRef `json:"target"`
	TargetColumns []string `json:"targetColumns"`
}

// TableKey describes a primary or unique key and its ordered columns.
type TableKey struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Columns []string `json:"columns"`
}

// TableEditorInfo contains the table metadata, keys, row estimate, DDL, and
// relations needed by the table editor and ER diagram views.
type TableEditorInfo struct {
	Table         TableRef        `json:"table"`
	Columns       []ColumnRef     `json:"columns"`
	Keys          []TableKey      `json:"keys"`
	KeyColumns    []string        `json:"keyColumns"`
	KeyType       string          `json:"keyType"`
	Writable      bool            `json:"writable"`
	EstimatedRows int64           `json:"estimatedRows"`
	ColumnCount   int64           `json:"columnCount"`
	IndexCount    int64           `json:"indexCount"`
	Comment       string          `json:"comment"`
	SQL           string          `json:"sql"`
	Relations     []TableRelation `json:"relations"`
}

// ERDiagramInfo contains the workflow relations declared by an ER_DIAGRAM
// manifest table. Available is false when the manifest lacks required columns.
type ERDiagramInfo struct {
	Available bool            `json:"available"`
	Table     TableRef        `json:"table"`
	Relations []TableRelation `json:"relations"`
}

const (
	// TableStructureRenameTable renames a table.
	TableStructureRenameTable = "rename_table"
	// TableStructureAddColumn adds a column to a table.
	TableStructureAddColumn = "add_column"
	// TableStructureRenameColumn renames an existing column.
	TableStructureRenameColumn = "rename_column"
	// TableStructureAlterType changes a column's DuckDB type.
	TableStructureAlterType = "alter_column_type"
	// TableStructureDropColumn removes a column from a table.
	TableStructureDropColumn = "drop_column"
	// TableStructureSetNotNull adds a NOT NULL constraint to a column.
	TableStructureSetNotNull = "set_not_null"
	// TableStructureDropNotNull removes a column's NOT NULL constraint.
	TableStructureDropNotNull = "drop_not_null"
	// TableStructureDropDefault removes a column's default expression.
	TableStructureDropDefault = "drop_default"
	// TableStructureAddPrimaryKey adds a primary key over selected columns.
	TableStructureAddPrimaryKey = "add_primary_key"
	// TableStructureAddUniqueKey adds a unique key over selected columns.
	TableStructureAddUniqueKey = "add_unique_key"
)

// TableStructureRequest describes one schema change for the table editor.
type TableStructureRequest struct {
	Operation  string   `json:"operation"`
	Table      TableRef `json:"table"`
	Column     string   `json:"column"`
	Columns    []string `json:"columns"`
	NewName    string   `json:"newName"`
	ColumnType string   `json:"columnType"`
}

// TableStructurePreview contains the generated DDL and warnings for a proposed
// table structure change.
type TableStructurePreview struct {
	Operation string   `json:"operation"`
	SQL       string   `json:"sql"`
	Warnings  []string `json:"warnings"`
}

// TableStructureResult reports the schema operation and SQL that was executed.
type TableStructureResult struct {
	Table     TableRef `json:"table"`
	Operation string   `json:"operation"`
	SQL       string   `json:"sql"`
}

// ImportRequest asks the database service to import or attach a data file.
type ImportRequest struct {
	Path  string `json:"path"`
	Kind  string `json:"kind"`
	Table string `json:"table"`
	Sheet string `json:"sheet"`
}

// ImportResult reports the registered source, resulting tables, and import log.
type ImportResult struct {
	Source Source     `json:"source"`
	Tables []TableRef `json:"tables"`
	Log    []string   `json:"log"`
}

// DataCatalog lists the databases, tables, and sources currently available in
// a workspace.
type DataCatalog struct {
	Databases []DatabaseRef `json:"databases"`
	Tables    []TableRef    `json:"tables"`
	Sources   []Source      `json:"sources"`
}

// WorkflowRequest supplies the workflow definition and runtime parameters for
// one execution.
type WorkflowRequest struct {
	Workflow Workflow          `json:"workflow"`
	Params   map[string]string `json:"params"`
}

// StepEvent reports the state and duration of a workflow step for live UI
// updates.
type StepEvent struct {
	RunID      string `json:"runId"`
	StepID     string `json:"stepId"`
	StepName   string `json:"stepName"`
	Status     string `json:"status"`
	Message    string `json:"message"`
	DurationMS int64  `json:"durationMs"`
}

// WorkflowResult summarizes completed workflow outputs, logs, and timing.
type WorkflowResult struct {
	RunID       string      `json:"runId"`
	Query       QueryResult `json:"query"`
	PreviewURL  string      `json:"previewUrl"`
	PreviewPath string      `json:"previewPath"`
	PackagePath string      `json:"packagePath"`
	Log         []string    `json:"log"`
	StartedAt   string      `json:"startedAt"`
	FinishedAt  string      `json:"finishedAt"`
}

// RenderRequest describes a QMD render operation and its query parameters.
type RenderRequest struct {
	Content      string            `json:"content"`
	Format       string            `json:"format"`
	Query        string            `json:"query"`
	Params       map[string]string `json:"params"`
	SaveAs       string            `json:"saveAs"`
	TemplatePath string            `json:"templatePath"`
}

// RenderResult identifies the run and generated report artifacts.
type RenderResult struct {
	RunID       string   `json:"runId"`
	PreviewURL  string   `json:"previewUrl"`
	PreviewPath string   `json:"previewPath"`
	OutputPath  string   `json:"outputPath"`
	Format      string   `json:"format"`
	Log         []string `json:"log"`
}

// RunInfo identifies a saved report run and its available HTML and PDF outputs.
type RunInfo struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	HTMLPath   string `json:"htmlPath"`
	PDFPath    string `json:"pdfPath"`
	ModifiedAt int64  `json:"modifiedAt"`
}

// FileContent carries the path and UTF-8 text of a workspace file.
type FileContent struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}
