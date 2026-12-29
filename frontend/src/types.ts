export type PresetType = "datasource" | "sqlset" | "report" | "output";
export type StepKind = "import" | "sql" | "render" | "export";
export type ViewName =
  | "workflow"
  | "data"
  | "query"
  | "sql"
  | "report"
  | "share"
  | "settings";

export interface Preset {
  id: string;
  type: PresetType;
  name: string;
  description: string;
  params: Record<string, string>;
}

export interface WorkflowStep {
  id: string;
  name: string;
  kind: StepKind;
  presetId: string;
  overrides?: Record<string, string>;
  enabled: boolean;
}

export interface Workflow {
  id: string;
  name: string;
  description: string;
  runtime: Record<string, string>;
  presets: Preset[];
  steps: WorkflowStep[];
}

export interface FileRef {
  name: string;
  path: string;
}

export interface WorkspaceFileEvent {
  path: string;
  kind: "sql" | "template" | "report" | "snapshot";
  operation: "change" | "remove";
}

export interface TableRef {
  catalog: string;
  schema: string;
  name: string;
  type: string;
}

export interface DatabaseRef {
  name: string;
  path: string;
  type: string;
  readOnly: boolean;
  isCurrent: boolean;
}

export interface ColumnRef {
  name: string;
  type: string;
  nullable: boolean;
  defaultValue: string;
}

export interface SQLCompletionTable extends TableRef {
  columns: ColumnRef[];
}

export interface SQLCompletionFunction {
  name: string;
  kind: string;
  signature: string;
  description: string;
}

export interface SQLCompletionCatalog {
  tables: SQLCompletionTable[];
  functions?: SQLCompletionFunction[];
  keywords?: string[];
}

export interface SQLParserSuggestion {
  suggestion: string;
  start: number;
  kind: string;
  score: number;
  extraChar: string;
}

export interface DataSource {
  kind: string;
  path: string;
  table: string;
  sheet?: string;
}

export interface Environment {
  duckdbVersion: string;
  quartoPath: string;
  quartoVersion: string;
  rPath: string;
  rVersion: string;
  pythonPath: string;
  pythonVersion: string;
  jupyterAvailable: boolean;
  pdfAvailable: boolean;
}

export interface AppSettings {
  displayName: string;
  workspace: string;
  uiFontSize: number;
}

export interface SettingsInfo {
  displayName: string;
  version: string;
  build: string;
  workspace: string;
  currentWorkspace: string;
  defaultWorkspace: string;
  settingsPath: string;
  workspaceOverride: boolean;
  uiFontSize: number;
}

export interface UpdateInfo {
  currentVersion: string;
  latestVersion: string;
  available: boolean;
  releaseName: string;
  releaseUrl: string;
  publishedAt: string;
  releaseNotes: string;
  assetName: string;
  assetSize: number;
}

export interface UpdateDownload {
  name: string;
  path: string;
  size: number;
}

export type UpdateProgressPhase =
  | "preparing"
  | "downloading"
  | "verifying"
  | "complete";

export interface UpdateProgress {
  phase: UpdateProgressPhase;
  downloaded: number;
  total: number;
}

export interface RunInfo {
  id: string;
  name: string;
  htmlPath: string;
  pdfPath: string;
  modifiedAt: number;
}

export type QueryPageParameterType =
  | "text"
  | "textarea"
  | "number"
  | "date"
  | "select";

export type QueryPageOptionSource = "manual" | "distinct";

export interface QueryPageParameter {
  key: string;
  label: string;
  type: QueryPageParameterType;
  required: boolean;
  defaultValue: string;
  placeholder: string;
  options?: string[];
  optionSource?: QueryPageOptionSource;
  optionColumn?: string;
}

export interface QueryPage {
  id: string;
  name: string;
  description: string;
  sqlFile: string;
  sql: string;
  parameters: QueryPageParameter[];
  maxRows: number;
  createdAt: string;
  updatedAt: string;
}

export interface QueryPageRunResult extends QueryResult {
  queryPageId: string;
  resolvedSqlFile: string;
}

export interface Bootstrap {
  workspace: string;
  database: string;
  workflow: Workflow;
  sqlFiles: FileRef[];
  templates: FileRef[];
  workflows: FileRef[];
  databases: DatabaseRef[];
  tables: TableRef[];
  sources: DataSource[];
  runs: RunInfo[];
  queryPages: QueryPage[];
  environment: Environment;
  settings: SettingsInfo;
}

export interface QueryResult {
  columns: string[];
  rows: unknown[][];
  rowCount: number;
  truncated: boolean;
  elapsedMs: number;
  executedSql: string;
  rowsAffected: number;
}

export type TableWriteOperation = "insert" | "update";

export interface TableValue {
  column: string;
  value: string;
  null: boolean;
}

export interface TableFilter {
  column: string;
  operator:
    | "eq"
    | "ne"
    | "lt"
    | "lte"
    | "gt"
    | "gte"
    | "like"
    | "ilike"
    | "is_null"
    | "is_not_null";
  value: string;
}

export interface TableWriteRequest {
  operation: TableWriteOperation;
  table: TableRef;
  values: TableValue[];
  filters: TableFilter[];
}

export interface TableWriteResult {
  table: TableRef;
  operation: TableWriteOperation;
  rowsAffected: number;
  sql: string;
}

export type TableRelationDirection = "incoming" | "outgoing";

export interface TableRelation {
  name: string;
  label?: string;
  cardinality?: string;
  direction: TableRelationDirection;
  source: TableRef;
  sourceColumns: string[];
  target: TableRef;
  targetColumns: string[];
}

export interface TableKey {
  name: string;
  type: "PRIMARY KEY" | "UNIQUE";
  columns: string[];
}

export interface TableEditorInfo {
  table: TableRef;
  columns: ColumnRef[];
  keys: TableKey[];
  keyColumns: string[];
  keyType: string;
  writable: boolean;
  estimatedRows: number;
  columnCount: number;
  indexCount: number;
  comment: string;
  sql: string;
  relations: TableRelation[];
}

export interface ERDiagramInfo {
  available: boolean;
  table: TableRef;
  relations: TableRelation[];
}

export type TableStructureOperation =
  | "rename_table"
  | "add_column"
  | "rename_column"
  | "alter_column_type"
  | "drop_column"
  | "set_not_null"
  | "drop_not_null"
  | "drop_default"
  | "add_primary_key"
  | "add_unique_key";

export interface TableStructureRequest {
  operation: TableStructureOperation;
  table: TableRef;
  column: string;
  columns: string[];
  newName: string;
  columnType: string;
}

export interface TableStructurePreview {
  operation: TableStructureOperation;
  sql: string;
  warnings: string[];
}

export interface TableStructureResult {
  table: TableRef;
  operation: TableStructureOperation;
  sql: string;
}

export interface StepEvent {
  runId: string;
  stepId: string;
  stepName: string;
  status: "running" | "success" | "error";
  message: string;
  durationMs: number;
}

export interface ImportResult {
  source: DataSource;
  tables: TableRef[];
  log: string[];
}

export interface DataCatalog {
  databases: DatabaseRef[];
  tables: TableRef[];
  sources: DataSource[];
}

export interface WorkflowResult {
  runId: string;
  query: QueryResult;
  previewUrl: string;
  previewPath: string;
  packagePath: string;
  log: string[];
  startedAt: string;
  finishedAt: string;
}

export interface RenderResult {
  runId: string;
  previewUrl: string;
  previewPath: string;
  outputPath: string;
  format: "html" | "pdf";
  log: string[];
}

export interface FileContent {
  path: string;
  content: string;
}

export interface ShareColumn {
  name: string;
  type: string;
  nullable: boolean;
}

export interface ShareDatasetSelection {
  catalog?: string;
  schema: string;
  name: string;
}

export interface ShareDatasetCandidate {
  catalog: string;
  schema: string;
  name: string;
  type: string;
  columns: ShareColumn[];
}

export interface ShareSourceInfo {
  runId: string;
  reportFile: string;
  reportRenderedAt: string;
  dataSnapshotAt: string;
  currentCatalog: string;
  datasets: ShareDatasetCandidate[];
}

export interface ShareDataset {
  id: string;
  label: string;
  catalog?: string;
  schema?: string;
  name?: string;
  columns: ShareColumn[];
}

export interface ShareQuery {
  id: string;
  name: string;
  description: string;
  parameters: QueryPageParameter[];
  maxRows: number;
}

export interface ShareRecipient {
  id: string;
  name: string;
  createdAt: string;
  expiresAt?: string;
  revokedAt?: string;
  allowedCidrs: string[];
  status: "active" | "expired" | "revoked";
  recoverable: boolean;
}

export interface Share {
  id: string;
  name: string;
  runId: string;
  reportFile: string;
  reportRenderedAt: string;
  disabled: boolean;
  passwordProtected: boolean;
  datasets: ShareDataset[];
  queries: ShareQuery[];
  recipients: ShareRecipient[];
  createdAt: string;
  updatedAt: string;
  dataUpdatedAt: string;
}

export interface ShareInterface {
  name: string;
  address: string;
  label: string;
}

export interface ShareState {
  running: boolean;
  desiredRunning: boolean;
  keepAwake: boolean;
  sleepPrevented: boolean;
  powerError: string;
  bindIp: string;
  port: number;
  baseUrl: string;
  interfaceAddress: string;
  startedAt: string;
  lastError: string;
  queryTimeoutSecs: number;
  interfaces: ShareInterface[];
  shares: Share[];
}

export interface ShareRecipientLink {
  shareId: string;
  recipientId: string;
  name: string;
  url: string;
  expiresAt?: string;
  allowedCidrs: string[];
}

export interface Backend {
  Bootstrap(): Promise<Bootstrap>;
  PickDataFile(): Promise<string>;
  PickSQLFile(): Promise<string>;
  PickWorkspaceDirectory(): Promise<string>;
  OpenWorkspace(): Promise<void>;
  ExportWorkspaceDuckDB(): Promise<string>;
  LoadSQLCompletions(): Promise<SQLCompletionCatalog>;
  SQLParserCompletions(query: string): Promise<SQLParserSuggestion[]>;
  ListSQLCompletionFiles(): Promise<string[]>;
  ListSheets(path: string): Promise<string[]>;
  ImportData(request: {
    path: string;
    kind: string;
    table: string;
    sheet: string;
  }): Promise<ImportResult>;
  LoadDataCatalog(): Promise<DataCatalog>;
  DeleteSource(source: DataSource): Promise<DataCatalog>;
  ResetUserData(): Promise<DataCatalog>;
  ListRuns(): Promise<RunInfo[]>;
  SaveQueryPage(page: QueryPage): Promise<QueryPage>;
  DeleteQueryPage(id: string): Promise<void>;
  LoadDistinctColumnValues(column: string): Promise<string[]>;
  RunQueryPage(request: {
    id: string;
    params: Record<string, string>;
  }): Promise<QueryPageRunResult>;
  RunSQL(query: string, limit: number, basePath: string): Promise<QueryResult>;
  RunSQLWithParams(
    query: string,
    limit: number,
    basePath: string,
    params: Record<string, string>,
  ): Promise<QueryResult>;
  WriteTableRow(request: TableWriteRequest): Promise<TableWriteResult>;
  LoadTableEditorInfo(table: TableRef): Promise<TableEditorInfo>;
  LoadERDiagramInfo(scope: TableRef): Promise<ERDiagramInfo>;
  PreviewTableStructure(
    request: TableStructureRequest,
  ): Promise<TableStructurePreview>;
  AlterTableStructure(
    request: TableStructureRequest,
  ): Promise<TableStructureResult>;
  ReadText(path: string): Promise<FileContent>;
  SaveText(path: string, content: string): Promise<FileContent>;
  SaveSQLAs(content: string): Promise<FileContent>;
  SaveQMDAs(content: string): Promise<FileContent>;
  SaveWorkflow(workflow: Workflow): Promise<void>;
  ExportWorkflowPackage(): Promise<string>;
  ImportWorkflowPackage(): Promise<Workflow>;
  RunWorkflow(request: {
    workflow: Workflow;
    params: Record<string, string>;
  }): Promise<WorkflowResult>;
  RenderReport(request: {
    content: string;
    format: "html" | "pdf";
    query: string;
    params: Record<string, string>;
    saveAs: string;
    templatePath: string;
  }): Promise<RenderResult>;
  ExportQueryCSV(result: QueryResult): Promise<string>;
  ExportQueryParquet(result: QueryResult): Promise<string>;
  SaveERDiagram(filename: string, contentBase64: string): Promise<string>;
  SaveShareQRCode(filename: string, contentBase64: string): Promise<string>;
  OpenOutput(runId: string, format: "html" | "pdf"): Promise<void>;
  SaveOutput(runId: string, format: "html" | "pdf"): Promise<string>;
  SaveSettings(settings: AppSettings): Promise<SettingsInfo>;
  CheckForUpdates(): Promise<UpdateInfo>;
  DownloadUpdate(): Promise<UpdateDownload>;
  OpenUpdateRelease(): Promise<void>;
  OpenDownloadedUpdate(): Promise<void>;
  ValidateWorkflow(workflow: Workflow): Promise<void>;
  GetShareState(): Promise<ShareState>;
  StartShareService(request: {
    interfaceAddress: string;
    port: number;
  }): Promise<ShareState>;
  StopShareService(): Promise<ShareState>;
  SetShareKeepAwake(enabled: boolean): Promise<ShareState>;
  InspectShareSource(runId: string): Promise<ShareSourceInfo>;
  InspectWorkspaceShareSource(): Promise<ShareSourceInfo>;
  SaveShare(request: {
    id: string;
    name: string;
    runId: string;
    passwordEnabled: boolean;
    password: string;
    datasets: ShareDatasetSelection[];
    queryIds: string[];
  }): Promise<Share>;
  RefreshShareData(shareId: string): Promise<Share>;
  DeleteShare(shareId: string): Promise<void>;
  AddShareRecipient(request: {
    shareId: string;
    name: string;
    expiresAt: string;
    allowedCidrs: string[];
  }): Promise<ShareRecipientLink>;
  GetShareRecipientLink(
    shareId: string,
    recipientId: string,
  ): Promise<ShareRecipientLink>;
  RotateShareRecipientToken(
    shareId: string,
    recipientId: string,
  ): Promise<ShareRecipientLink>;
  DeleteShareRecipient(
    shareId: string,
    recipientId: string,
  ): Promise<void>;
  DeleteInactiveShareRecipients(shareId: string): Promise<number>;
  RestoreShareRecipient(
    shareId: string,
    recipientId: string,
  ): Promise<void>;
  RevokeShareRecipient(request: {
    shareId: string;
    recipientId: string;
  }): Promise<void>;
  SetShareEnabled(shareId: string, enabled: boolean): Promise<void>;
}

declare global {
  interface Window {
    go?: {
      main?: {
        App?: Backend;
      };
    };
    runtime?: {
      EventsOn<T = unknown>(
        event: string,
        callback: (payload: T) => void,
      ): () => void;
    };
  }
}
