package model

const (
	PresetDataSource = "datasource"
	PresetSQLSet     = "sqlset"
	PresetReport     = "report"
	PresetOutput     = "output"

	StepImport = "import"
	StepSQL    = "sql"
	StepRender = "render"
	StepExport = "export"
)

type Preset struct {
	ID          string            `json:"id"`
	Type        string            `json:"type"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Params      map[string]string `json:"params"`
}

type Step struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Kind      string            `json:"kind"`
	PresetID  string            `json:"presetId"`
	Overrides map[string]string `json:"overrides,omitempty"`
	Enabled   bool              `json:"enabled"`
}

type Workflow struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Runtime     map[string]string `json:"runtime"`
	Steps       []Step            `json:"steps"`
	Presets     []Preset          `json:"presets"`
}

type FileRef struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type WorkspaceFileEvent struct {
	Path      string `json:"path"`
	Kind      string `json:"kind"`
	Operation string `json:"operation"`
}

type Source struct {
	Kind  string `json:"kind"`
	Path  string `json:"path"`
	Table string `json:"table"`
	Sheet string `json:"sheet,omitempty"`
}

type TableRef struct {
	Catalog string `json:"catalog"`
	Schema  string `json:"schema"`
	Name    string `json:"name"`
	Type    string `json:"type"`
}

type DatabaseRef struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Type      string `json:"type"`
	ReadOnly  bool   `json:"readOnly"`
	IsCurrent bool   `json:"isCurrent"`
}

type ColumnRef struct {
	Name         string `json:"name"`
	Type         string `json:"type"`
	Nullable     bool   `json:"nullable"`
	DefaultValue string `json:"defaultValue"`
}

type SQLCompletionTable struct {
	Catalog string      `json:"catalog"`
	Schema  string      `json:"schema"`
	Name    string      `json:"name"`
	Type    string      `json:"type"`
	Columns []ColumnRef `json:"columns"`
}

type SQLCompletionFunction struct {
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Signature   string `json:"signature"`
	Description string `json:"description"`
}

type SQLCompletionCatalog struct {
	Tables    []SQLCompletionTable    `json:"tables"`
	Functions []SQLCompletionFunction `json:"functions"`
	Keywords  []string                `json:"keywords"`
}

type SQLParserSuggestion struct {
	Suggestion string `json:"suggestion"`
	Start      int    `json:"start"`
	Kind       string `json:"kind"`
	Score      int    `json:"score"`
	ExtraChar  string `json:"extraChar"`
}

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

type AppSettings struct {
	DisplayName string `json:"displayName"`
	Workspace   string `json:"workspace"`
	UIFontSize  int    `json:"uiFontSize"`
}

type SettingsInfo struct {
	DisplayName       string `json:"displayName"`
	Version           string `json:"version"`
	Workspace         string `json:"workspace"`
	CurrentWorkspace  string `json:"currentWorkspace"`
	DefaultWorkspace  string `json:"defaultWorkspace"`
	SettingsPath      string `json:"settingsPath"`
	WorkspaceOverride bool   `json:"workspaceOverride"`
	UIFontSize        int    `json:"uiFontSize"`
}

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

type UpdateDownload struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
}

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
	TableWriteInsert = "insert"
	TableWriteUpdate = "update"
)

type TableValue struct {
	Column string `json:"column"`
	Value  string `json:"value"`
	Null   bool   `json:"null"`
}

type TableFilter struct {
	Column   string `json:"column"`
	Operator string `json:"operator"`
	Value    string `json:"value"`
}

type TableWriteRequest struct {
	Operation string        `json:"operation"`
	Table     TableRef      `json:"table"`
	Values    []TableValue  `json:"values"`
	Filters   []TableFilter `json:"filters"`
}

type TableWriteResult struct {
	Table        TableRef `json:"table"`
	Operation    string   `json:"operation"`
	RowsAffected int64    `json:"rowsAffected"`
	SQL          string   `json:"sql"`
}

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

type TableKey struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Columns []string `json:"columns"`
}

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

type ERDiagramInfo struct {
	Available bool            `json:"available"`
	Table     TableRef        `json:"table"`
	Relations []TableRelation `json:"relations"`
}

const (
	TableStructureRenameTable   = "rename_table"
	TableStructureAddColumn     = "add_column"
	TableStructureRenameColumn  = "rename_column"
	TableStructureAlterType     = "alter_column_type"
	TableStructureDropColumn    = "drop_column"
	TableStructureSetNotNull    = "set_not_null"
	TableStructureDropNotNull   = "drop_not_null"
	TableStructureDropDefault   = "drop_default"
	TableStructureAddPrimaryKey = "add_primary_key"
	TableStructureAddUniqueKey  = "add_unique_key"
)

type TableStructureRequest struct {
	Operation  string   `json:"operation"`
	Table      TableRef `json:"table"`
	Column     string   `json:"column"`
	Columns    []string `json:"columns"`
	NewName    string   `json:"newName"`
	ColumnType string   `json:"columnType"`
}

type TableStructurePreview struct {
	Operation string   `json:"operation"`
	SQL       string   `json:"sql"`
	Warnings  []string `json:"warnings"`
}

type TableStructureResult struct {
	Table     TableRef `json:"table"`
	Operation string   `json:"operation"`
	SQL       string   `json:"sql"`
}

type ImportRequest struct {
	Path  string `json:"path"`
	Kind  string `json:"kind"`
	Table string `json:"table"`
	Sheet string `json:"sheet"`
}

type ImportResult struct {
	Source Source     `json:"source"`
	Tables []TableRef `json:"tables"`
	Log    []string   `json:"log"`
}

type DataCatalog struct {
	Databases []DatabaseRef `json:"databases"`
	Tables    []TableRef    `json:"tables"`
	Sources   []Source      `json:"sources"`
}

type WorkflowRequest struct {
	Workflow Workflow          `json:"workflow"`
	Params   map[string]string `json:"params"`
}

type StepEvent struct {
	RunID      string `json:"runId"`
	StepID     string `json:"stepId"`
	StepName   string `json:"stepName"`
	Status     string `json:"status"`
	Message    string `json:"message"`
	DurationMS int64  `json:"durationMs"`
}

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

type RenderRequest struct {
	Content      string            `json:"content"`
	Format       string            `json:"format"`
	Query        string            `json:"query"`
	Params       map[string]string `json:"params"`
	SaveAs       string            `json:"saveAs"`
	TemplatePath string            `json:"templatePath"`
}

type RenderResult struct {
	RunID       string   `json:"runId"`
	PreviewURL  string   `json:"previewUrl"`
	PreviewPath string   `json:"previewPath"`
	OutputPath  string   `json:"outputPath"`
	Format      string   `json:"format"`
	Log         []string `json:"log"`
}

type RunInfo struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	HTMLPath   string `json:"htmlPath"`
	PDFPath    string `json:"pdfPath"`
	ModifiedAt int64  `json:"modifiedAt"`
}

type FileContent struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}
