<script setup lang="ts">
import {
  computed,
  defineAsyncComponent,
  nextTick,
  onBeforeUnmount,
  onMounted,
  reactive,
  ref,
  watch,
} from "vue";
import AppIcon from "./components/AppIcon.vue";
import ResultGrid from "./components/ResultGrid.vue";
import {
  backend,
  baseName,
  errorMessage,
  fileKind,
  fileStem,
  formatTime,
} from "./api";
import type {
  AppSettings,
  Bootstrap,
  DataCatalog,
  DataSource,
  DatabaseRef,
  FileRef,
  Preset,
  PresetType,
  QueryResult,
  RenderResult,
  SQLCompletionFunction,
  SQLCompletionTable,
  StepEvent,
  TableRef,
  TableStructureResult,
  TableWriteResult,
  UpdateDownload,
  UpdateInfo,
  UpdateProgress,
  ViewName,
  Workflow,
  WorkspaceFileEvent,
  WorkflowStep,
} from "./types";
import appIcon from "./assets/images/app-icon.svg";
import { extractSQLParameters } from "./sqlParameters";
import { buildDatabaseTree } from "./workbench/databaseTree";
import {
  formatBytes,
  formatReleaseDate,
  friendlyUpdateError,
  releaseVersion,
  templateSupportsPDF,
} from "./workbench/formatting";
import {
  analysisFlowSteps,
  newQMDContent,
  presetTypeOptions,
  themeOptions,
  uiFontSizeOptions,
  type AssetDatabaseNode,
  type AssetSchemaNode,
  type LogEntry,
  type StepState,
  type ThemeName,
} from "./workbench/model";
import {
  loadSidebarWidth,
  loadTreeExpansion,
  sidebarWidthStorageKey,
  treeExpansionStorageKey,
} from "./workbench/storage";
import {
  clone,
  defaultPreset,
  presetIcon,
  presetTypeLabel,
  stepKindForPreset,
} from "./workbench/workflow";

interface SQLTab {
  id: string;
  path: string;
  title: string;
  content: string;
  loadedContent: string;
  externalChanged: boolean;
  result: QueryResult | null;
  resultContent: string;
  busy: boolean;
  parameterValues: Record<string, string>;
}

interface SQLHistoryEntry {
  id: string;
  sql: string;
  ranAt: number;
  ok: boolean;
  durationMs: number;
  rowCount: number;
  tabTitle: string;
  path: string;
  error: string;
}

const NEW_SQL_TEMPLATE = "-- 新建 SQL\nSELECT *\nFROM sales\nLIMIT 200;\n";
const SQL_HISTORY_LIMIT = 500;

const SqlEditor = defineAsyncComponent(() => import("./components/SqlEditor.vue"));
const SqlPreview = defineAsyncComponent(() => import("./components/SqlPreview.vue"));
const QmdEditor = defineAsyncComponent(() => import("./components/QmdEditor.vue"));
const TableEditorPage = defineAsyncComponent(
  () => import("./components/TableEditorPage.vue"),
);
const QueryPagesPage = defineAsyncComponent(
  () => import("./components/QueryPagesPage.vue"),
);
const SharePage = defineAsyncComponent(
  () => import("./components/SharePage.vue"),
);

const loading = ref(true);
const fatalError = ref("");
const state = ref<Bootstrap | null>(null);
const workflow = ref<Workflow | null>(null);
const activeView = ref<ViewName>("sql");
const activeTable = ref<TableRef | null>(null);
const inspectorOpen = ref(window.innerWidth > 1100);
const logsOpen = ref(false);
const settingsBusy = ref(false);
const exportWorkspaceBusy = ref(false);
const updateBusy = ref(false);
const updateDownloadBusy = ref(false);
const updateInfo = ref<UpdateInfo | null>(null);
const updateError = ref("");
const updateDownloaded = ref<UpdateDownload | null>(null);
const updateProgress = ref<UpdateProgress | null>(null);
const settingsDraft = ref<AppSettings>({
  displayName: "",
  workspace: "",
  uiFontSize: 13,
});
const logs = ref<LogEntry[]>([]);
const workflowBusy = ref(false);
const workflowTransferBusy = ref(false);
const reportBusy = ref(false);
const theme = ref<ThemeName>("dark");
const activeThemeOption = computed(
  () => themeOptions.find((option) => option.id === theme.value) ?? themeOptions[0],
);
const toast = ref<{ text: string; kind: "info" | "error" | "success" } | null>(null);
let toastTimer: number | undefined;
let updatePollTimer: number | undefined;
let runRefreshTimer: number | undefined;
let runRefreshPromise: Promise<void> | null = null;
let runRefreshPending = false;

const sqlFiles = computed(() => state.value?.sqlFiles ?? []);
const templates = computed(() => state.value?.templates ?? []);
const tables = computed(() => state.value?.tables ?? []);
const sources = computed(() => state.value?.sources ?? []);
const runs = computed(() => state.value?.runs ?? []);
const presets = computed(() => workflow.value?.presets ?? []);
const runtimeParams = computed(() => workflow.value?.runtime ?? {});
const logsVisible = computed(() => logsOpen.value);

const sqlTabs = ref<SQLTab[]>([]);
const activeSQLTabId = ref("");
const sqlHistory = ref<SQLHistoryEntry[]>([]);
const sqlOutputTab = ref<"result" | "history">("result");
const sqlHistoryFilter = ref("");
const sqlHistoryPreviewId = ref("");
let sqlTabSequence = 0;
const activeSQLTab = computed(
  () => sqlTabs.value.find((tab) => tab.id === activeSQLTabId.value) ?? null,
);
const selectedSQL = computed<string>({
  get: () => activeSQLTab.value?.path ?? "",
  set: (value) => {
    if (activeSQLTab.value) activeSQLTab.value.path = value;
  },
});
const sqlContent = computed<string>({
  get: () => activeSQLTab.value?.content ?? "",
  set: (value) => {
    if (activeSQLTab.value) activeSQLTab.value.content = value;
  },
});
const sqlResult = computed<QueryResult | null>({
  get: () => activeSQLTab.value?.result ?? null,
  set: (value) => {
    if (activeSQLTab.value) activeSQLTab.value.result = value;
  },
});
const sqlBusy = computed(() => activeSQLTab.value?.busy ?? false);
const sqlParameterNames = computed(() =>
  extractSQLParameters(activeSQLTab.value?.content ?? ""),
);
const sqlParameterValues = computed<Record<string, string>>({
  get: () => activeSQLTab.value?.parameterValues ?? {},
  set: (value) => {
    if (activeSQLTab.value) activeSQLTab.value.parameterValues = value;
  },
});
const sqlFilter = ref("");
const selectedTemplate = ref("");
const reportContent = ref("");
const loadedTemplateContent = ref("");
const templateExternalChanged = ref(false);
const reportFormat = ref<"html" | "pdf">("html");
const reportBusyLabel = ref("正在渲染报告…");
const previewUrl = ref("");
const previewError = ref("");
const activeRunID = ref("");
const renderResult = ref<RenderResult | null>(null);
const sqlEditorRatio = ref(52);
const reportEditorRatio = ref(46);
const sqlEditorCollapsed = ref(false);
const sqlResultCollapsed = ref(false);
const reportEditorCollapsed = ref(false);
const reportPreviewCollapsed = ref(false);
const sidebarWidth = ref(loadSidebarWidth());
const sqlSplitRef = ref<HTMLElement | null>(null);
const reportSplitRef = ref<HTMLElement | null>(null);
const sqlEditorRef = ref<{ getValue(): string; focus(): void } | null>(null);
const qmdEditorRef = ref<{ getValue(): string } | null>(null);
const sqlCompletionTables = ref<SQLCompletionTable[]>([]);
const sqlCompletionFunctions = ref<SQLCompletionFunction[]>([]);
const sqlCompletionKeywords = ref<string[]>([]);
let stopSplitResize: (() => void) | undefined;
let stopSidebarResize: (() => void) | undefined;
let stopUpdateProgressEvents: (() => void) | undefined;
let stopWorkspaceFileEvents: (() => void) | undefined;
const hasDirtySQLTabs = computed(() =>
  sqlTabs.value.some((tab) => sqlTabDirty(tab)),
);
const sqlResultStale = computed(() => {
  const tab = activeSQLTab.value;
  return !!tab?.result && tab.resultContent !== tab.content;
});
const sqlResultEmptyText = computed(() =>
  activeSQLTab.value?.busy
    ? "正在执行当前标签的 SQL…"
    : "当前标签尚未运行查询，点击“运行”后显示结果",
);
const filteredSQLHistory = computed(() => {
  const query = sqlHistoryFilter.value.trim().toLocaleLowerCase();
  if (!query) return sqlHistory.value;
  return sqlHistory.value.filter((entry) =>
    [entry.sql, entry.tabTitle, entry.path, entry.error]
      .join(" ")
      .toLocaleLowerCase()
      .includes(query),
  );
});
const sqlHistoryPreviewEntry = computed(
  () =>
    filteredSQLHistory.value.find(
      (entry) => entry.id === sqlHistoryPreviewId.value,
    ) ??
    filteredSQLHistory.value[0] ??
    null,
);
const importOpen = ref(false);
const importPath = ref("");
const importKind = ref("csv");
const importTable = ref("");
const importSheet = ref("");
const importSheets = ref<string[]>([]);
const importBusy = ref(false);
const sourceBusy = ref(false);
const clearDataOpen = ref(false);
const stepStates = reactive<Record<string, StepState>>({});
const presetEditorOpen = ref(false);
const presetDraft = ref<Preset | null>(null);
const presetOriginalID = ref("");
const presetParamRows = ref<Array<{ key: string; value: string }>>([]);
const presetIsNew = ref(false);
function clampSidebarWidth(width: number): number {
  const inspectorWidth = inspectorOpen.value ? 294 : 0;
  const available = window.innerWidth - 72 - inspectorWidth - 420;
  return Math.round(Math.min(Math.max(240, available), 640, Math.max(240, width)));
}

const expandedTreeNodes = ref<Record<string, boolean>>(loadTreeExpansion());

const databaseTree = computed(() =>
  buildDatabaseTree(
    state.value?.databases ?? [],
    tables.value,
    sqlFilter.value.trim().toLocaleLowerCase(),
  ),
);

function databaseNodeKey(database: DatabaseRef): string {
  return `database:${database.name}`;
}

function schemaNodeKey(database: DatabaseRef, schema: string): string {
  return `schema:${database.name}.${schema}`;
}

function isTreeNodeExpanded(key: string, fallback: boolean): boolean {
  if (sqlFilter.value.trim()) return true;
  return expandedTreeNodes.value[key] ?? fallback;
}

function isDatabaseExpanded(node: AssetDatabaseNode): boolean {
  return isTreeNodeExpanded(
    databaseNodeKey(node.database),
    node.database.isCurrent || databaseTree.value.length === 1,
  );
}

function isSchemaExpanded(database: DatabaseRef, schema: AssetSchemaNode): boolean {
  return isTreeNodeExpanded(schemaNodeKey(database, schema.name), schema.name === "main");
}

const hasExpandedDatabaseNodes = computed(() =>
  databaseTree.value.some((databaseNode) => isDatabaseExpanded(databaseNode)),
);

function persistTreeExpansion(next: Record<string, boolean>) {
  expandedTreeNodes.value = next;
  try {
    localStorage.setItem(
      treeExpansionStorageKey,
      JSON.stringify(expandedTreeNodes.value),
    );
  } catch {
    // The tree remains interactive when local storage is unavailable.
  }
}

function toggleTreeNode(key: string, fallback: boolean) {
  persistTreeExpansion({
    ...expandedTreeNodes.value,
    [key]: !isTreeNodeExpanded(key, fallback),
  });
}

function toggleDatabaseTree() {
  const next = { ...expandedTreeNodes.value };
  const collapse = hasExpandedDatabaseNodes.value;
  if (collapse) {
    for (const databaseNode of databaseTree.value) {
      next[databaseNodeKey(databaseNode.database)] = false;
      for (const schema of databaseNode.schemas) {
        next[schemaNodeKey(databaseNode.database, schema.name)] = false;
      }
    }
  } else {
    const current =
      databaseTree.value.find((node) => node.database.isCurrent) ??
      databaseTree.value[0];
    if (current) {
      next[databaseNodeKey(current.database)] = true;
      const primarySchema =
        current.schemas.find((schema) => schema.name === "main") ??
        current.schemas[0];
      for (const schema of current.schemas) {
        next[schemaNodeKey(current.database, schema.name)] =
          schema.name === primarySchema?.name;
      }
    }
  }
  persistTreeExpansion(next);
}

function activateWorkflowShortcut(view: ViewName) {
  activeView.value = view;
  if (window.innerWidth <= 1100) inspectorOpen.value = false;
}

function tableKindLabel(table: TableRef): string {
  return table.type.toUpperCase().includes("VIEW") ? "VIEW" : "TABLE";
}

function databaseSource(database: DatabaseRef): DataSource | undefined {
  return sources.value.find(
    (source) => source.kind === "duckdb" && source.table === database.name,
  );
}

function detachDatabase(database: DatabaseRef) {
  const source = databaseSource(database);
  if (!source) return;
  void removeSource(source);
}

function toggleSQLPane(pane: "editor" | "result") {
  if (pane === "editor") {
    sqlEditorCollapsed.value = !sqlEditorCollapsed.value;
    if (sqlEditorCollapsed.value && sqlResultCollapsed.value) {
      sqlResultCollapsed.value = false;
    }
    if (!sqlEditorCollapsed.value) sqlEditorRatio.value = 52;
    return;
  }
  sqlResultCollapsed.value = !sqlResultCollapsed.value;
  if (sqlResultCollapsed.value && sqlEditorCollapsed.value) {
    sqlEditorCollapsed.value = false;
  }
  if (!sqlResultCollapsed.value) sqlEditorRatio.value = 52;
}

function toggleReportPane(pane: "editor" | "preview") {
  if (pane === "editor") {
    reportEditorCollapsed.value = !reportEditorCollapsed.value;
    if (reportEditorCollapsed.value && reportPreviewCollapsed.value) {
      reportPreviewCollapsed.value = false;
    }
    if (!reportEditorCollapsed.value) reportEditorRatio.value = 46;
    return;
  }
  reportPreviewCollapsed.value = !reportPreviewCollapsed.value;
  if (reportPreviewCollapsed.value && reportEditorCollapsed.value) {
    reportEditorCollapsed.value = false;
  }
  if (!reportPreviewCollapsed.value) reportEditorRatio.value = 46;
}

function beginSplitResize(kind: "sql" | "report", event: PointerEvent) {
  if (event.button !== 0) return;
  const container = kind === "sql" ? sqlSplitRef.value : reportSplitRef.value;
  if (!container) return;
  if (
    (kind === "sql" && (sqlEditorCollapsed.value || sqlResultCollapsed.value)) ||
    (kind === "report" && (reportEditorCollapsed.value || reportPreviewCollapsed.value))
  ) {
    return;
  }
  event.preventDefault();
  stopSplitResize?.();
  const rect = container.getBoundingClientRect();
  const total = kind === "sql" ? rect.height : rect.width;
  const minFirst = kind === "sql" ? 130 : 280;
  const minSecond = kind === "sql" ? 170 : 300;
  const dividerSize = 10;

  const onMove = (moveEvent: PointerEvent) => {
    const position = kind === "sql" ? moveEvent.clientY - rect.top : moveEvent.clientX - rect.left;
    const available = Math.max(1, total - dividerSize);
    const first = Math.min(
      available - minSecond,
      Math.max(minFirst, position),
    );
    const ratio = Math.round((first / available) * 1000) / 10;
    if (kind === "sql") {
      sqlEditorRatio.value = Math.min(78, Math.max(22, ratio));
    } else {
      reportEditorRatio.value = Math.min(72, Math.max(28, ratio));
    }
  };
  const onUp = () => {
    window.removeEventListener("pointermove", onMove);
    window.removeEventListener("pointerup", onUp);
    window.removeEventListener("pointercancel", onUp);
    document.body.classList.remove("is-resizing-sql", "is-resizing-report");
    stopSplitResize = undefined;
  };
  document.body.classList.add(kind === "sql" ? "is-resizing-sql" : "is-resizing-report");
  window.addEventListener("pointermove", onMove);
  window.addEventListener("pointerup", onUp);
  window.addEventListener("pointercancel", onUp);
  stopSplitResize = onUp;
}

function nudgeSplit(kind: "sql" | "report", delta: number) {
  if (kind === "sql") {
    if (sqlEditorCollapsed.value || sqlResultCollapsed.value) return;
    sqlEditorRatio.value = Math.min(78, Math.max(22, sqlEditorRatio.value + delta));
    return;
  }
  if (reportEditorCollapsed.value || reportPreviewCollapsed.value) return;
  reportEditorRatio.value = Math.min(72, Math.max(28, reportEditorRatio.value + delta));
}

function beginSidebarResize(event: PointerEvent) {
  stopSidebarResize?.();
  const startX = event.clientX;
  const startWidth = sidebarWidth.value;
  const onMove = (moveEvent: PointerEvent) => {
    sidebarWidth.value = clampSidebarWidth(startWidth + moveEvent.clientX - startX);
  };
  const onUp = () => {
    window.removeEventListener("pointermove", onMove);
    window.removeEventListener("pointerup", onUp);
    window.removeEventListener("pointercancel", onUp);
    document.body.classList.remove("is-resizing-sidebar");
    localStorage.setItem(sidebarWidthStorageKey, String(sidebarWidth.value));
    stopSidebarResize = undefined;
  };
  document.body.classList.add("is-resizing-sidebar");
  window.addEventListener("pointermove", onMove);
  window.addEventListener("pointerup", onUp);
  window.addEventListener("pointercancel", onUp);
  stopSidebarResize = onUp;
}

function nudgeSidebar(delta: number) {
  sidebarWidth.value = clampSidebarWidth(sidebarWidth.value + delta);
  localStorage.setItem(sidebarWidthStorageKey, String(sidebarWidth.value));
}

function resetSidebarWidth() {
  sidebarWidth.value = clampSidebarWidth(264);
  localStorage.setItem(sidebarWidthStorageKey, String(sidebarWidth.value));
}

function handleWindowResize() {
  sidebarWidth.value = clampSidebarWidth(sidebarWidth.value);
}

const workflowCompleted = computed(() => {
  if (!workflow.value) return 0;
  return workflow.value.steps.filter((step) => stepStates[step.id]?.status === "success").length;
});

const latestRun = computed(() => runs.value[0] ?? null);
const brandPrimary = computed(
  () => state.value?.settings.displayName || "DuckDB Report Studio",
);
const activeDocumentLabel = computed(() => {
  if (activeView.value === "report") return selectedTemplate.value || "临时报告";
  if (activeView.value === "sql") {
    return selectedSQL.value || activeSQLTab.value?.title || "临时 SQL";
  }
  if (activeView.value === "query") return "参数化查询";
  if (activeView.value === "share") return "局域网分享";
  if (activeView.value === "data" && activeTable.value) {
    return `${activeTable.value.catalog}.${activeTable.value.schema}.${activeTable.value.name}`;
  }
  return "工作区";
});
const qmdUsesR = computed(() => /```\s*\{\s*r\b/i.test(reportContent.value));
const qmdUsesPython = computed(() => /```\s*\{\s*python\b/i.test(reportContent.value));
const qmdNeedsJupyter = computed(() => qmdUsesPython.value);
const qmdSupportsPDF = computed(() => templateSupportsPDF(reportContent.value));
const qmdDependencyError = computed(() => {
  if (qmdUsesR.value && !state.value?.environment.rPath) {
    return "当前 QMD 含 R 代码块，但未检测到 Rscript。请安装 R 运行时。";
  }
  if (qmdNeedsJupyter.value && !state.value?.environment.jupyterAvailable) {
    return "当前 QMD 含 Python 代码块，但未检测到 Jupyter。请完成 Quarto/Jupyter 配置。";
  }
  return "";
});
const updateProgressPercent = computed<number | null>(() => {
  const progress = updateProgress.value;
  if (!progress) return null;
  if (progress.phase === "verifying" || progress.phase === "complete") {
    return 100;
  }
  if (progress.total <= 0) return null;
  return Math.min(100, Math.round((progress.downloaded / progress.total) * 100));
});
const updateProgressLabel = computed(() => {
  switch (updateProgress.value?.phase) {
    case "preparing":
      return "正在准备下载…";
    case "downloading":
      return "正在下载更新包…";
    case "verifying":
      return "正在校验安装包…";
    case "complete":
      return "下载并校验完成";
    default:
      return "正在处理更新…";
  }
});

function currentStepState(step: WorkflowStep): StepState {
  return stepStates[step.id] ?? { status: "idle", message: "", duration: 0 };
}

function presetFor(step: WorkflowStep): Preset | undefined {
  return presets.value.find((preset) => preset.id === step.presetId);
}

function syncPresetParamRows() {
  const hiddenKeys =
    presetDraft.value?.type === "sqlset"
      ? new Set(["mode", "inline_sql"])
      : presetDraft.value?.type === "output"
        ? new Set([
            "filename",
            "directory",
            "include_report",
            "include_database",
            "include_source",
          ])
        : new Set<string>();
  presetParamRows.value = Object.entries(presetDraft.value?.params ?? {})
    .filter(([key]) => !hiddenKeys.has(key))
    .map(
    ([key, value]) => ({ key, value }),
    );
}

function openNewPreset(type: PresetType = "datasource") {
  presetIsNew.value = true;
  presetOriginalID.value = "";
  presetDraft.value = defaultPreset(type);
  syncPresetParamRows();
  presetEditorOpen.value = true;
}

function openPreset(preset?: Preset) {
  if (!preset) {
    notify("该步骤引用的 Preset 不存在", "error");
    return;
  }
  presetIsNew.value = false;
  presetOriginalID.value = preset.id;
  presetDraft.value = clone(preset);
  if (presetDraft.value.type === "sqlset") {
    presetDraft.value.params.mode ||= "file";
    presetDraft.value.params.inline_sql ||= "";
  }
  if (presetDraft.value.type === "output") {
    presetDraft.value.params.filename ||= "report-package";
    presetDraft.value.params.directory ||= "exports";
    presetDraft.value.params.include_report ||= "true";
    presetDraft.value.params.include_database ||= "true";
    presetDraft.value.params.include_source ||= "true";
  }
  syncPresetParamRows();
  presetEditorOpen.value = true;
}

function changePresetType() {
  if (!presetDraft.value) return;
  if (presetIsNew.value || presetParamRows.value.length === 0) {
    const defaults = defaultPreset(presetDraft.value.type);
    presetDraft.value.params = defaults.params;
    syncPresetParamRows();
  }
}

function addPresetParam() {
  presetParamRows.value.push({ key: "", value: "" });
}

function removePresetParam(index: number) {
  presetParamRows.value.splice(index, 1);
}

function setPresetParamValue(key: string, value: string) {
  if (!presetDraft.value) return;
  presetDraft.value.params[key] = value;
  const row = presetParamRows.value.find((item) => item.key === key);
  if (row) row.value = value;
}

function setPresetSQLMode(mode: "file" | "inline") {
  if (!presetDraft.value) return;
  presetDraft.value.params.mode = mode;
}

async function pickPresetSQLFile() {
  try {
    const path = await backend().PickSQLFile();
    if (path) setPresetParamValue("file", path);
  } catch (error) {
    notify(errorMessage(error), "error");
  }
}

async function savePreset(addAsStep = false) {
  if (!workflow.value || !presetDraft.value) return;
  const name = presetDraft.value.name.trim();
  if (!name) {
    notify("Preset 名称不能为空", "error");
    return;
  }
  const params: Record<string, string> = {};
  if (presetDraft.value.type === "sqlset") {
    params.mode = presetDraft.value.params.mode === "inline" ? "inline" : "file";
    params.inline_sql = presetDraft.value.params.inline_sql ?? "";
  }
  if (presetDraft.value.type === "output") {
    params.filename = presetDraft.value.params.filename?.trim() || "report-package";
    params.directory = presetDraft.value.params.directory?.trim() || "exports";
    params.include_report =
      presetDraft.value.params.include_report === "false" ? "false" : "true";
    params.include_database =
      presetDraft.value.params.include_database === "false" ? "false" : "true";
    params.include_source =
      presetDraft.value.params.include_source === "false" ? "false" : "true";
  }
  for (const row of presetParamRows.value) {
    const key = row.key.trim();
    if (key) params[key] = row.value;
  }
  const next: Preset = {
    ...clone(presetDraft.value),
    id: presetDraft.value.id.trim() || `${presetDraft.value.type}-${Date.now().toString(36)}`,
    name,
    params,
  };
  const duplicate = workflow.value.presets.find(
    (preset) => preset.id === next.id && preset.id !== presetOriginalID.value,
  );
  if (duplicate) {
    notify(`Preset ID「${next.id}」已存在`, "error");
    return;
  }
  const existingIndex = workflow.value.presets.findIndex(
    (preset) => preset.id === presetOriginalID.value,
  );
  if (existingIndex >= 0) {
    if (presetOriginalID.value !== next.id) {
      for (const step of workflow.value.steps) {
        if (step.presetId === presetOriginalID.value) step.presetId = next.id;
      }
    }
    workflow.value.presets.splice(existingIndex, 1, next);
  } else {
    workflow.value.presets.push(next);
  }
  await saveWorkflow(true);
  presetEditorOpen.value = false;
  notify(presetIsNew.value ? "Preset 已创建" : "Preset 已更新", "success");
  if (addAsStep) addPresetStep(next);
}

async function deletePreset() {
  if (!workflow.value) return;
  const inUse = workflow.value.steps.some(
    (step) => step.presetId === presetOriginalID.value,
  );
  if (inUse) {
    notify("该 Preset 仍被工作流步骤引用，请先移除或改用其他 Preset", "error");
    return;
  }
  workflow.value.presets = workflow.value.presets.filter(
    (preset) => preset.id !== presetOriginalID.value,
  );
  await saveWorkflow(true);
  presetEditorOpen.value = false;
  notify("Preset 已删除", "success");
}

function notify(text: string, kind: "info" | "error" | "success" = "info") {
  toast.value = { text, kind };
  if (toastTimer) window.clearTimeout(toastTimer);
  toastTimer = window.setTimeout(() => {
    toast.value = null;
  }, 4200);
}

function pushLog(level: LogEntry["level"], text: string) {
  logs.value.push({
    level,
    text,
    time: new Intl.DateTimeFormat("zh-CN", {
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
    }).format(new Date()),
  });
  if (logs.value.length > 400) logs.value.splice(0, logs.value.length - 400);
}

function isThemeName(value: string | null): value is ThemeName {
  return themeOptions.some((option) => option.id === value);
}

function setTheme(next: ThemeName) {
  theme.value = next;
  localStorage.setItem("duckdb-report-theme", next);
  document.documentElement.dataset.theme = next;
}

function toggleTheme() {
  const index = themeOptions.findIndex((option) => option.id === theme.value);
  setTheme(themeOptions[(index + 1) % themeOptions.length].id);
}

function loadStepStates() {
  for (const step of workflow.value?.steps ?? []) {
    stepStates[step.id] = { status: "idle", message: "", duration: 0 };
  }
}

function ensureWorkflowArchitecture(): boolean {
  if (!workflow.value) return false;
  let changed = false;
  let source = workflow.value.presets.find((preset) => preset.type === "datasource");
  if (!source) {
    const connected = state.value?.sources[0] ?? {
      kind: "csv",
      path: "data/sales.csv",
      table: "sales",
    };
    source = {
      id: "source-restored",
      type: "datasource",
      name: connected.table,
      description: `恢复的基础数据连接 · ${connected.kind.toUpperCase()}`,
      params: {
        kind: connected.kind,
        path: connected.path,
        table: connected.table,
        sheet: connected.sheet ?? "",
      },
    };
    workflow.value.presets.push(source);
    changed = true;
  }
  if (!workflow.value.steps.some((step) => step.kind === "import")) {
    workflow.value.steps.unshift({
      id: "import-restored",
      name: "导入基础数据",
      kind: "import",
      presetId: source.id,
      enabled: true,
    });
    changed = true;
  }

  let sql = workflow.value.presets.find((preset) => preset.type === "sqlset");
  if (!sql) {
    sql = {
      id: "sql-restored",
      type: "sqlset",
      name: "基础 SQL 分析",
      description: "恢复的 SQL 参数集",
      params: {
        file: "sql/monthly_analysis.sql",
        query_file: "sql/monthly_result.sql",
        limit: "500",
      },
    };
    workflow.value.presets.push(sql);
    changed = true;
  }
  if (!workflow.value.steps.some((step) => step.kind === "sql")) {
    workflow.value.steps.push({
      id: "sql-restored",
      name: "执行基础分析",
      kind: "sql",
      presetId: sql.id,
      enabled: true,
    });
    changed = true;
  }

  let report = workflow.value.presets.find((preset) => preset.type === "report");
  if (!report) {
    report = {
      id: "report-restored",
      type: "report",
      name: "基础报告模板",
      description: "恢复的 Quarto 报告模板",
      params: {
        template: "examples/monthly_sales/reports/monthly_sales_python.qmd",
        format: "html",
        query: "SELECT strftime(month, '%Y-%m') AS month, region, product, orders, revenue, cost, gross_profit, gross_margin_pct FROM monthly_summary ORDER BY month, region, product",
      },
    };
    workflow.value.presets.push(report);
    changed = true;
  }
  if (!workflow.value.steps.some((step) => step.kind === "render")) {
    workflow.value.steps.push({
      id: "render-restored",
      name: "渲染基础报告",
      kind: "render",
      presetId: report.id,
      enabled: true,
    });
    changed = true;
  }

  let output = workflow.value.presets.find((preset) => preset.type === "output");
  if (!output) {
    output = {
      id: "output-restored",
      type: "output",
      name: "报告与数据发布包",
      description: "将报告、数据库快照和 QMD 源文件打包为 ZIP。",
      params: {
        filename: "report-package",
        directory: "exports",
        include_report: "true",
        include_database: "true",
        include_source: "true",
      },
    };
    workflow.value.presets.push(output);
    changed = true;
  } else {
    const migrateLegacyDefault =
      output.id === "output-default" &&
      output.params.directory === "runs" &&
      output.params.filename === undefined;
    const outputDefaults: Record<string, string> = {
      filename: "report-package",
      directory: "exports",
      include_report: "true",
      include_database: "true",
      include_source: "true",
    };
    for (const [key, value] of Object.entries(outputDefaults)) {
      if (!output.params[key]) {
        output.params[key] = value;
        changed = true;
      }
    }
    if (migrateLegacyDefault) {
      output.name = "报告与数据发布包";
      output.description = "将报告、数据库快照和 QMD 源文件打包为 ZIP。";
      output.params.directory = "exports";
      changed = true;
    }
  }
  if (!workflow.value.steps.some((step) => step.kind === "export")) {
    workflow.value.steps.push({
      id: "export-restored",
      name: "打包报告与数据",
      kind: "export",
      presetId: output.id,
      enabled: true,
    });
    changed = true;
  }
  return changed;
}

async function loadInitial(): Promise<boolean> {
  loading.value = true;
  fatalError.value = "";
  try {
    const result = await backend().Bootstrap();
    state.value = result;
    loadSQLHistory(result.workspace);
    sqlOutputTab.value = "result";
    settingsDraft.value = {
      displayName: result.settings.displayName,
      workspace: result.settings.workspace,
      uiFontSize: result.settings.uiFontSize || 13,
    };
    resetSQLTabs();
    renderResult.value = null;
    activeRunID.value = "";
    previewUrl.value = "";
    previewError.value = "";
    for (const key of Object.keys(stepStates)) delete stepStates[key];
    const availableSQLFiles = result.sqlFiles ?? [];
    const firstSQL =
      availableSQLFiles.find((file) => file.path === "examples/monthly_sales/sql/03_pivot.sql") ??
      availableSQLFiles[0];
    if (firstSQL) {
      await openSQLFileTab(firstSQL.path, "none");
    } else {
      createSQLTab({ content: "" });
      activeSQLTabId.value = sqlTabs.value[0].id;
    }
    await loadSQLCompletions();
    const availableTemplates = result.templates ?? [];
    const firstTemplate =
      availableTemplates.find((file) => file.path === "examples/monthly_sales/reports/monthly_sales_python.qmd") ??
      availableTemplates[0];
    if (firstTemplate) {
      selectedTemplate.value = firstTemplate.path;
      await loadTemplate(firstTemplate.path);
    } else {
      selectedTemplate.value = "";
      reportContent.value = "";
      loadedTemplateContent.value = "";
    }
    if (result.runs[0]?.htmlPath) {
      previewUrl.value = `/preview/${result.runs[0].id}/report.html`;
      previewError.value = "";
      activeRunID.value = result.runs[0].id;
    }
    pushLog("success", "工作区已连接，DuckDB 会话就绪。");
    return true;
  } catch (error) {
    fatalError.value = errorMessage(error);
    pushLog("error", fatalError.value);
    return false;
  } finally {
    loading.value = false;
  }
}

async function refreshState(preserveWorkflow = true) {
  try {
    const current = preserveWorkflow ? clone(workflow.value) : undefined;
    const result = await backend().Bootstrap();
    state.value = result;
    if (!settingsDraft.value.displayName) {
      settingsDraft.value = {
        displayName: result.settings.displayName,
        workspace: result.settings.workspace,
        uiFontSize: result.settings.uiFontSize || 13,
      };
    }
    if (current) workflow.value = current;
    await loadSQLCompletions();
  } catch (error) {
    notify(errorMessage(error), "error");
  }
}

async function refreshRuns(): Promise<void> {
  if (!state.value) return;
  if (runRefreshPromise) {
    runRefreshPending = true;
    return runRefreshPromise;
  }
  const task = (async () => {
    do {
      runRefreshPending = false;
      const next = await backend().ListRuns();
      if (state.value) state.value.runs = next ?? [];
    } while (runRefreshPending);
  })();
  runRefreshPromise = task;
  try {
    await task;
  } finally {
    if (runRefreshPromise === task) runRefreshPromise = null;
  }
}

function scheduleRunListRefresh() {
  if (reportBusy.value || workflowBusy.value) return;
  if (runRefreshTimer) window.clearTimeout(runRefreshTimer);
  runRefreshTimer = window.setTimeout(() => {
    runRefreshTimer = undefined;
    void refreshRuns().catch((error) => {
      pushLog("error", `报告列表刷新失败：${errorMessage(error)}`);
    });
  }, 180);
}

async function loadSQLCompletions() {
  try {
    const catalog = await backend().LoadSQLCompletions();
    sqlCompletionTables.value = catalog.tables ?? [];
    sqlCompletionFunctions.value = catalog.functions ?? [];
    sqlCompletionKeywords.value = catalog.keywords ?? [];
  } catch (error) {
    pushLog("error", `SQL 补全目录加载失败：${errorMessage(error)}`);
  }
}

function SQLParserCompletions(query: string) {
  return backend().SQLParserCompletions(query);
}

function ListSQLCompletionFiles() {
  return backend().ListSQLCompletionFiles();
}

function currentSQLContent() {
  return sqlEditorRef.value?.getValue() ?? sqlContent.value;
}

function captureActiveSQLContent() {
  const tab = activeSQLTab.value;
  if (tab) tab.content = currentSQLContent();
}

function sqlTabDirty(tab: SQLTab): boolean {
  return tab.content !== tab.loadedContent;
}

function nextUntitledSQLTitle(): string {
  const used = new Set(sqlTabs.value.map((tab) => tab.title));
  let index = 1;
  while (used.has(`临时查询 ${index}`)) index += 1;
  return `临时查询 ${index}`;
}

function createSQLTab(
  initial: Partial<Omit<SQLTab, "id" | "parameterValues">> & { content: string },
): SQLTab {
  const tab: SQLTab = {
    id: `sql-tab-${++sqlTabSequence}`,
    path: initial.path ?? "",
    title: initial.title ?? nextUntitledSQLTitle(),
    content: initial.content,
    loadedContent: initial.loadedContent ?? initial.content,
    externalChanged: initial.externalChanged ?? false,
    result: initial.result ?? null,
    resultContent: initial.resultContent ?? "",
    busy: initial.busy ?? false,
    parameterValues: {},
  };
  sqlTabs.value.push(tab);
  return tab;
}

function scrollSQLTabIntoView(tabID: string) {
  void nextTick(() => {
    document
      .getElementById(`sql-tab-button-${tabID}`)
      ?.scrollIntoView({ block: "nearest", inline: "nearest" });
  });
}

function activateSQLTab(
  tabID: string,
  focusTarget: "editor" | "tab" | "none" = "editor",
) {
  if (tabID === activeSQLTabId.value) {
    if (focusTarget === "editor") sqlEditorRef.value?.focus();
    return;
  }
  const nextTab = sqlTabs.value.find((tab) => tab.id === tabID);
  if (!nextTab) return;
  captureActiveSQLContent();
  activeSQLTabId.value = tabID;
  void nextTick(() => {
    scrollSQLTabIntoView(tabID);
    if (focusTarget === "editor") sqlEditorRef.value?.focus();
    if (focusTarget === "tab") {
      document.getElementById(`sql-tab-button-${tabID}`)?.focus();
    }
  });
}

function activateAdjacentSQLTab(delta: -1 | 1) {
  if (sqlTabs.value.length < 2) return;
  const currentIndex = sqlTabs.value.findIndex(
    (tab) => tab.id === activeSQLTabId.value,
  );
  if (currentIndex < 0) return;
  const targetIndex =
    (currentIndex + delta + sqlTabs.value.length) % sqlTabs.value.length;
  activateSQLTab(sqlTabs.value[targetIndex].id, "tab");
}

function closeSQLTab(tabID: string) {
  const index = sqlTabs.value.findIndex((tab) => tab.id === tabID);
  if (index < 0) return;
  if (tabID === activeSQLTabId.value) captureActiveSQLContent();
  const tab = sqlTabs.value[index];
  const closeReason = tab.busy
    ? `“${tab.title}”正在执行查询，关闭后将不再保留结果。是否继续？`
    : sqlTabDirty(tab)
      ? `“${tab.title}”有未保存修改，关闭后将丢失。是否继续？`
      : "";
  if (closeReason && !window.confirm(closeReason)) return;
  const wasActive = tabID === activeSQLTabId.value;
  sqlTabs.value.splice(index, 1);
  if (sqlTabs.value.length === 0) {
    newSQLFile();
    return;
  }
  if (wasActive) {
    const nextTab = sqlTabs.value[Math.min(index, sqlTabs.value.length - 1)];
    activeSQLTabId.value = nextTab.id;
    scrollSQLTabIntoView(nextTab.id);
    void nextTick(() => sqlEditorRef.value?.focus());
  }
}

function resetSQLTabs() {
  sqlTabs.value = [];
  activeSQLTabId.value = "";
  sqlTabSequence = 0;
}

function sqlHistoryStorageKey(workspace: string): string {
  return `duckdb-report-sql-history:${workspace}`;
}

function loadSQLHistory(workspace: string) {
  sqlHistoryFilter.value = "";
  sqlHistoryPreviewId.value = "";
  try {
    const parsed = JSON.parse(
      localStorage.getItem(sqlHistoryStorageKey(workspace)) ?? "[]",
    ) as Array<Partial<SQLHistoryEntry>>;
    if (!Array.isArray(parsed)) {
      sqlHistory.value = [];
      return;
    }
    sqlHistory.value = parsed
      .filter(
        (entry) =>
          entry &&
          typeof entry.sql === "string" &&
          typeof entry.ranAt === "number",
      )
      .slice(0, SQL_HISTORY_LIMIT)
      .map((entry, index) => ({
        id: String(entry.id || `history-${entry.ranAt}-${index}`),
        sql: entry.sql ?? "",
        ranAt: Number(entry.ranAt),
        ok: entry.ok !== false,
        durationMs: Math.max(0, Number(entry.durationMs) || 0),
        rowCount: Math.max(0, Number(entry.rowCount) || 0),
        tabTitle: String(entry.tabTitle || "临时查询"),
        path: String(entry.path || ""),
        error: String(entry.error || ""),
      }));
  } catch {
    sqlHistory.value = [];
  }
}

function persistSQLHistory() {
  const workspace = state.value?.workspace ?? "";
  if (!workspace) return;
  try {
    localStorage.setItem(
      sqlHistoryStorageKey(workspace),
      JSON.stringify(sqlHistory.value),
    );
  } catch {
    // History remains available for the current session if storage is full.
  }
}

function recordSQLHistory(entry: Omit<SQLHistoryEntry, "id">) {
  if (!entry.sql.trim()) return;
  sqlHistory.value = [
    {
      ...entry,
      id: `sql-history-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`,
    },
    ...sqlHistory.value,
  ].slice(0, SQL_HISTORY_LIMIT);
  persistSQLHistory();
}

function clearSQLHistory() {
  if (sqlHistory.value.length === 0) return;
  if (!window.confirm("清空当前工作区的 SQL 执行历史？此操作不会删除 SQL 文件。")) {
    return;
  }
  const workspace = state.value?.workspace ?? "";
  sqlHistory.value = [];
  sqlHistoryFilter.value = "";
  sqlHistoryPreviewId.value = "";
  if (!workspace) return;
  try {
    localStorage.removeItem(sqlHistoryStorageKey(workspace));
  } catch {
    // The current session is already cleared even if storage is unavailable.
  }
  notify("SQL 执行历史已清空", "success");
}

function formatSQLHistoryTime(ranAt: number): string {
  const date = new Date(ranAt);
  const now = new Date();
  const sameDay =
    date.getFullYear() === now.getFullYear() &&
    date.getMonth() === now.getMonth() &&
    date.getDate() === now.getDate();
  return new Intl.DateTimeFormat("zh-CN", {
    ...(sameDay ? {} : { month: "2-digit", day: "2-digit" }),
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(date);
}

function restoreSQLHistory(entry: SQLHistoryEntry) {
  const tab = createSQLTab({
    title: `历史查询 · ${formatSQLHistoryTime(entry.ranAt)}`,
    content: entry.sql,
    loadedContent: entry.sql,
  });
  activateSQLTab(tab.id, "editor");
  sqlOutputTab.value = "result";
  notify("已将历史 SQL 载入新标签", "success");
}

function clearActiveSQLResult() {
  const tab = activeSQLTab.value;
  if (!tab) return;
  tab.result = null;
  tab.resultContent = "";
}

async function openSQLFileTab(
  path: string,
  focusTarget: "editor" | "tab" | "none" = "editor",
) {
  const existing = sqlTabs.value.find((tab) => tab.path === path);
  if (existing) {
    activateSQLTab(existing.id, focusTarget);
    return;
  }
  try {
    const file = await backend().ReadText(path);
    const tab = createSQLTab({
      path: file.path,
      title: baseName(file.path),
      content: file.content,
      loadedContent: file.content,
    });
    activateSQLTab(tab.id, focusTarget);
  } catch (error) {
    notify(errorMessage(error), "error");
  }
}

function currentReportContent() {
  return qmdEditorRef.value?.getValue() ?? reportContent.value;
}

function tableCatalogSignature(values: TableRef[]) {
  return values
    .map((table) => `${table.catalog}.${table.schema}.${table.name}:${table.type}`)
    .join("|");
}

async function refreshDataCatalog() {
  const catalog = await backend().LoadDataCatalog();
  const previousSignature = tableCatalogSignature(tables.value);
  const changed =
    tableCatalogSignature(catalog.tables) !== previousSignature;
  if (state.value) {
    state.value.databases = catalog.databases;
    state.value.tables = catalog.tables;
    state.value.sources = catalog.sources;
  }
  if (changed) {
    await loadSQLCompletions();
  }
  return changed;
}

function scheduleSQLCompletionRefresh() {
  window.setTimeout(() => {
    void loadSQLCompletions();
  }, 200);
}

function onWorkflowEvent(event: StepEvent) {
  stepStates[event.stepId] = {
    status: event.status,
    message: event.message,
    duration: event.durationMs,
  };
  if (event.status === "running") {
    pushLog("info", `▶ ${event.stepName}`);
  } else if (event.status === "success") {
    pushLog("success", `✓ ${event.stepName} · ${event.durationMs} ms`);
  } else {
    pushLog("error", `✗ ${event.stepName} · ${event.message}`);
  }
}

async function saveWorkflow(silent = false) {
  if (!workflow.value) return;
  try {
    await backend().SaveWorkflow(workflow.value);
    if (!silent) notify("工作流已保存", "success");
  } catch (error) {
    notify(errorMessage(error), "error");
    throw error;
  }
}

async function runWorkflow() {
  if (!workflow.value || workflowBusy.value) return;
  loadStepStates();
  workflowBusy.value = true;
  logsOpen.value = true;
  pushLog("info", `开始运行「${workflow.value.name}」`);
  try {
    const result = await backend().RunWorkflow({
      workflow: workflow.value,
      params: workflow.value.runtime,
    });
    if (result.query) {
      sqlResult.value = result.query;
      if (activeSQLTab.value) {
        activeSQLTab.value.resultContent = activeSQLTab.value.content;
      }
    }
    if (result.previewUrl) {
      previewUrl.value = `${result.previewUrl}?v=${Date.now()}`;
      activeRunID.value = result.runId;
      activeView.value = "report";
    }
    if (result.packagePath) {
      pushLog("success", `导出包：${result.packagePath}`);
    }
    await refreshState();
    notify(
      result.packagePath
        ? `工作流运行完成，导出包：${result.packagePath}`
        : "工作流运行完成",
      "success",
    );
  } catch (error) {
    const message = errorMessage(error);
    pushLog("error", message);
    notify(message, "error");
  } finally {
    workflowBusy.value = false;
  }
}

function addPresetStep(preset: Preset) {
  if (!workflow.value) return;
  const id = `${stepKindForPreset(preset)}-${Date.now().toString(36)}`;
  workflow.value.steps.push({
    id,
    name: preset.name,
    kind: stepKindForPreset(preset),
    presetId: preset.id,
    enabled: true,
  });
  stepStates[id] = { status: "idle", message: "", duration: 0 };
  notify(`已添加步骤：${preset.name}`);
}

function moveStep(index: number, direction: -1 | 1) {
  if (!workflow.value) return;
  const target = index + direction;
  if (target < 0 || target >= workflow.value.steps.length) return;
  const [step] = workflow.value.steps.splice(index, 1);
  workflow.value.steps.splice(target, 0, step);
}

function removeStep(index: number) {
  if (!workflow.value) return;
  const [removed] = workflow.value.steps.splice(index, 1);
  delete stepStates[removed.id];
}

async function duplicateWorkflow() {
  if (!workflow.value) return;
  workflow.value.id = `${workflow.value.id}-copy-${Date.now().toString(36)}`;
  workflow.value.name = `${workflow.value.name}（副本）`;
  await saveWorkflow(true);
  notify("已创建工作流副本", "success");
}

async function exportWorkflowPackage() {
  if (!workflow.value || workflowTransferBusy.value) return;
  workflowTransferBusy.value = true;
  try {
    await saveWorkflow(true);
    const path = await backend().ExportWorkflowPackage();
    if (path) notify(`工作流包已导出：${path}`, "success");
  } catch (error) {
    notify(errorMessage(error), "error");
  } finally {
    workflowTransferBusy.value = false;
  }
}

async function importWorkflowPackage() {
  if (workflowTransferBusy.value) return;
  workflowTransferBusy.value = true;
  try {
    const imported = await backend().ImportWorkflowPackage();
    if (!imported?.id) return;
    workflow.value = imported;
    loadStepStates();
    await refreshState();
    activeView.value = "workflow";
    notify(`已导入工作流：${imported.name}`, "success");
  } catch (error) {
    notify(errorMessage(error), "error");
  } finally {
    workflowTransferBusy.value = false;
  }
}

async function chooseDataFile() {
  try {
    const path = await backend().PickDataFile();
    if (!path) return;
    importPath.value = path;
    importKind.value = fileKind(path);
    importTable.value = fileStem(path).replace(/[^a-zA-Z0-9_\u4e00-\u9fa5]+/g, "_");
    importSheet.value = "";
    importSheets.value = [];
    if (importKind.value === "xlsx" || importKind.value === "xlsm") {
      importSheets.value = await backend().ListSheets(path);
      importSheet.value = importSheets.value[0] ?? "";
    }
    importOpen.value = true;
  } catch (error) {
    notify(errorMessage(error), "error");
  }
}

async function confirmImport() {
  if (!importTable.value.trim() || importBusy.value) return;
  importBusy.value = true;
  try {
    const imported = await backend().ImportData({
      path: importPath.value,
      kind: importKind.value,
      table: importTable.value.trim(),
      sheet: importSheet.value,
    });
    importOpen.value = false;
    await refreshState();
    notify(`已导入 ${imported.source.table}`, "success");
    for (const line of imported.log) pushLog("success", line);
  } catch (error) {
    notify(errorMessage(error), "error");
  } finally {
    importBusy.value = false;
  }
}

function applyDataCatalog(catalog: DataCatalog) {
  if (!state.value) return;
  const previousSignature = tableCatalogSignature(tables.value);
  state.value.databases = catalog.databases;
  state.value.tables = catalog.tables;
  state.value.sources = catalog.sources;
  if (tableCatalogSignature(catalog.tables) !== previousSignature) {
    void loadSQLCompletions();
  }
}

async function removeSource(source: DataSource) {
  if (sourceBusy.value) return;
  sourceBusy.value = true;
  try {
    const catalog = await backend().DeleteSource(source);
    applyDataCatalog(catalog);
    notify(`已移除数据源：${source.table}`, "success");
  } catch (error) {
    notify(errorMessage(error), "error");
  } finally {
    sourceBusy.value = false;
  }
}

async function clearWorkspaceData() {
  if (sourceBusy.value) return;
  sourceBusy.value = true;
  try {
    const catalog = await backend().ResetUserData();
    applyDataCatalog(catalog);
    for (const tab of sqlTabs.value) {
      tab.result = null;
      tab.resultContent = "";
    }
    clearDataOpen.value = false;
    notify("工作库中的数据已清空", "success");
  } catch (error) {
    notify(errorMessage(error), "error");
  } finally {
    sourceBusy.value = false;
  }
}

async function previewTable(table: TableRef) {
  activeView.value = "sql";
  const content = `SELECT *\nFROM "${table.catalog}"."${table.schema}"."${table.name}"\nLIMIT 200;`;
  const tab = createSQLTab({
    title: `${table.name} · 预览`,
    content,
    loadedContent: content,
  });
  activateSQLTab(tab.id, "none");
  await nextTick();
  await runSQL(false, content);
}

function openTableEditor(table: TableRef) {
  activeTable.value = table;
  activeView.value = "data";
}

function handleTableEditorSaved(result: TableWriteResult) {
  const action = result.operation === "insert" ? "新增" : "更新";
  pushLog(
    "success",
    `${action}表数据完成 · ${result.table.name} · ${result.rowsAffected} 行`,
  );
  notify(`${action}成功，受影响 ${result.rowsAffected} 行`, "success");
}

async function handleTableEditorSchemaChanged(result: TableStructureResult) {
  activeTable.value = result.table;
  notify("表结构已更新", "success");
  pushLog("success", `表结构已更新 · ${result.table.name} · ${result.operation}`);
  try {
    await refreshDataCatalog();
    await loadSQLCompletions();
  } catch (error) {
    notify(errorMessage(error), "error");
  }
}

function upsertFileRef(files: FileRef[], path: string) {
  if (files.some((file) => file.path === path)) return;
  files.push({ name: baseName(path), path });
  files.sort((left, right) => left.path.localeCompare(right.path, "zh-CN"));
}

function removeFileRef(files: FileRef[], path: string) {
  const index = files.findIndex((file) => file.path === path);
  if (index >= 0) files.splice(index, 1);
}

function sqlHasUnsavedChanges(): boolean {
  captureActiveSQLContent();
  return hasDirtySQLTabs.value;
}

function templateHasUnsavedChanges(): boolean {
  return (
    !!selectedTemplate.value &&
    currentReportContent() !== loadedTemplateContent.value
  );
}

async function selectSQLFile(event: Event) {
  const select = event.target as HTMLSelectElement;
  const path = select.value;
  select.value = "";
  if (!path) return;
  await openSQLFileTab(path);
}

async function selectTemplateFile(event: Event) {
  const select = event.target as HTMLSelectElement;
  const path = select.value;
  if (path === selectedTemplate.value) return;
  if (
    templateHasUnsavedChanges() &&
    !window.confirm("当前 QMD 有未保存修改，切换文件将丢失这些修改。是否继续？")
  ) {
    select.value = selectedTemplate.value;
    return;
  }
  selectedTemplate.value = path;
  await loadTemplate(path);
}

async function handleSQLWorkspaceFileEvent(event: WorkspaceFileEvent) {
  const matchingTabs = sqlTabs.value.filter((tab) => tab.path === event.path);
  if (matchingTabs.length === 0) return;

  if (event.operation === "remove") {
    const removedTitle = matchingTabs[0].title;
    for (const tab of matchingTabs) {
      const title = tab.title;
      tab.path = "";
      tab.title = `${title}（已删除）`;
      tab.loadedContent = tab.content;
      tab.externalChanged = false;
    }
    notify(
      `SQL 文件“${removedTitle}”已被外部删除，编辑内容已保留为临时标签。`,
      "error",
    );
    return;
  }

  try {
    const file = await backend().ReadText(event.path);
    let reloaded = 0;
    let preserved = 0;
    for (const tab of matchingTabs) {
      if (tab.id === activeSQLTabId.value) captureActiveSQLContent();
      if (file.content === tab.content) {
        tab.loadedContent = file.content;
        tab.externalChanged = false;
        continue;
      }
      if (tab.content !== tab.loadedContent) {
        tab.externalChanged = true;
        preserved += 1;
        continue;
      }
      tab.content = file.content;
      tab.loadedContent = file.content;
      tab.externalChanged = false;
      reloaded += 1;
    }
    if (reloaded > 0) {
      notify("检测到外部 SQL 修改，已重新加载干净标签。", "success");
      pushLog("success", `已重新加载外部 SQL：${event.path}`);
    }
    if (preserved > 0) {
      notify(
        "检测到外部 SQL 修改；有未保存内容的标签已保留当前编辑。",
        "error",
      );
    }
  } catch (error) {
    notify(errorMessage(error), "error");
  }
}

async function handleWorkspaceFileEvent(event: WorkspaceFileEvent) {
  if (!state.value || !event.path || !event.kind) return;
  if (event.kind === "report" || event.kind === "snapshot") {
    scheduleRunListRefresh();
    return;
  }
  const files =
    event.kind === "sql" ? state.value.sqlFiles : state.value.templates;
  if (event.operation === "remove") {
    removeFileRef(files, event.path);
  } else {
    upsertFileRef(files, event.path);
  }

  if (event.kind === "sql") {
    await handleSQLWorkspaceFileEvent(event);
    return;
  }
  const isCurrentTemplate =
    event.kind === "template" && event.path === selectedTemplate.value;
  if (!isCurrentTemplate) return;

  if (event.operation === "remove") {
    selectedTemplate.value = "";
    loadedTemplateContent.value = "";
    templateExternalChanged.value = false;
    notify("当前 QMD 已被外部删除，编辑内容已保留为临时报告。", "error");
    return;
  }

  try {
    const file = await backend().ReadText(event.path);
    if (file.content === reportContent.value) {
      loadedTemplateContent.value = file.content;
      templateExternalChanged.value = false;
      return;
    }
    if (
      templateHasUnsavedChanges() &&
      !window.confirm(
        "当前 QMD 已在外部修改。重新加载会覆盖编辑器中的未保存内容，是否继续？",
      )
    ) {
      templateExternalChanged.value = true;
      notify("检测到外部 QMD 修改；当前未保存内容已保留。", "error");
      return;
    }
    reportContent.value = file.content;
    loadedTemplateContent.value = file.content;
    templateExternalChanged.value = false;
    notify("检测到外部 QMD 修改，已重新加载。", "success");
    pushLog("success", `已重新加载外部 QMD：${event.path}`);
  } catch (error) {
    notify(errorMessage(error), "error");
  }
}

async function saveSQL(contentOverride?: string) {
  const tab = activeSQLTab.value;
  if (!tab) return;
  const content = contentOverride ?? currentSQLContent();
  if (
    tab.externalChanged &&
    !window.confirm(
      "该 SQL 已在外部修改。现在保存会覆盖外部版本，是否继续？",
    )
  ) {
    return;
  }
  if (!tab.path) {
    await saveSQLAs(content);
    return;
  }
  try {
    const saved = await backend().SaveText(tab.path, content);
    tab.path = saved.path;
    tab.title = baseName(saved.path);
    tab.content = saved.content;
    tab.loadedContent = saved.content;
    tab.externalChanged = false;
    notify("SQL 已保存", "success");
  } catch (error) {
    notify(errorMessage(error), "error");
  }
}

function newSQLFile() {
  const tab = createSQLTab({
    content: NEW_SQL_TEMPLATE,
    loadedContent: NEW_SQL_TEMPLATE,
  });
  activateSQLTab(tab.id, "editor");
}

async function saveSQLAs(contentOverride?: string) {
  const tab = activeSQLTab.value;
  if (!tab) return;
  const content = contentOverride ?? currentSQLContent();
  try {
    const saved = await backend().SaveSQLAs(content);
    if (!saved.path) return;
    tab.path = saved.path;
    tab.title = baseName(saved.path);
    tab.content = saved.content;
    tab.loadedContent = saved.content;
    tab.externalChanged = false;
    if (
      state.value &&
      !state.value.sqlFiles.some((file) => file.path === saved.path)
    ) {
      state.value.sqlFiles.push({
        name: baseName(saved.path),
        path: saved.path,
      });
    }
    notify(`SQL 已另存为：${saved.path}`, "success");
  } catch (error) {
    notify(errorMessage(error), "error");
  }
}

async function runSQL(showNotification = true, queryOverride?: string) {
  const tab = activeSQLTab.value;
  if (!tab) return;
  const fullContent = currentSQLContent();
  const content = queryOverride ?? currentSQLContent();
  if (tab.busy || !content.trim()) return;
  const isSelectionRun = queryOverride !== undefined && queryOverride !== fullContent;
  if (!isSelectionRun) tab.content = content;
  tab.busy = true;
  sqlOutputTab.value = "result";
  const parameterNames = extractSQLParameters(content);
  const params = Object.fromEntries(
    parameterNames.map((name) => [
      name,
      tab.parameterValues[name] ?? "",
    ]),
  );
  const basePath = tab.path;
  const tabTitle = tab.title;
  const started = performance.now();
  try {
    const result = parameterNames.length
      ? await backend().RunSQLWithParams(content, 500, basePath, params)
      : await backend().RunSQL(content, 500, basePath);
    const current = sqlTabs.value.find((item) => item.id === tab.id);
    if (current) {
      current.result = result;
      current.resultContent = isSelectionRun ? fullContent : content;
    }
    const durationMs = Math.round(performance.now() - started);
    recordSQLHistory({
      sql: content,
      ranAt: Date.now(),
      ok: true,
      durationMs,
      rowCount: result.rowCount,
      tabTitle,
      path: basePath,
      error: "",
    });
    pushLog(
      "success",
      `SQL 完成 · ${result.rowCount} 行 · ${durationMs} ms`,
    );
    if (showNotification) notify("查询执行完成", "success");
  } catch (error) {
    const message = errorMessage(error);
    recordSQLHistory({
      sql: content,
      ranAt: Date.now(),
      ok: false,
      durationMs: Math.round(performance.now() - started),
      rowCount: 0,
      tabTitle,
      path: basePath,
      error: message,
    });
    pushLog("error", message);
    notify(message, "error");
  } finally {
    const current = sqlTabs.value.find((item) => item.id === tab.id);
    if (current) current.busy = false;
    try {
      // DDL and scripts can change the catalog even when a later statement fails.
      const catalogChanged = await refreshDataCatalog();
      if (!catalogChanged) scheduleSQLCompletionRefresh();
    } catch (error) {
      pushLog("error", `数据目录刷新失败：${errorMessage(error)}`);
    }
  }
}

function runSQLFromEditor(query: string) {
  void runSQL(true, query);
}

async function loadTemplate(path: string) {
  if (!path) {
    startNewQMD();
    return;
  }
  try {
    const file = await backend().ReadText(path);
    selectedTemplate.value = file.path;
    reportContent.value = file.content;
    loadedTemplateContent.value = file.content;
    templateExternalChanged.value = false;
    previewUrl.value = "";
    previewError.value = "";
    renderResult.value = null;
    activeRunID.value = "";
  } catch (error) {
    const message = errorMessage(error);
    previewError.value = message;
    notify(message, "error");
  }
}

function startNewQMD() {
  selectedTemplate.value = "";
  reportContent.value = newQMDContent;
  loadedTemplateContent.value = "";
  templateExternalChanged.value = false;
  previewUrl.value = "";
  previewError.value = "";
  renderResult.value = null;
  activeRunID.value = "";
}

async function newQMDFile() {
  startNewQMD();
  await saveQMDAs(reportContent.value);
}

async function renderReport(
  format: "html" | "pdf",
  contentOverride?: string,
) {
  const content = contentOverride ?? currentReportContent();
  if (!content.trim() || reportBusy.value) return;
  reportContent.value = content;
  if (format === "pdf" && !templateSupportsPDF(content)) {
    notify(
      "当前 QMD 仅配置了 HTML 输出，不是 PDF 模板，已取消 PDF 渲染。如需 PDF，请先在 YAML 中将 format 设置为 pdf 或 typst。",
      "info",
    );
    return;
  }
  if (qmdDependencyError.value) {
    notify(qmdDependencyError.value, "error");
    return;
  }
  reportBusy.value = true;
  reportFormat.value = format;
  reportBusyLabel.value = format === "pdf" ? "正在生成 PDF…" : "正在生成 HTML…";
  previewUrl.value = "";
  previewError.value = "";
  renderResult.value = null;
  activeRunID.value = "";
  logsOpen.value = true;
  try {
    const result = await backend().RenderReport({
      content,
      format,
      query: "",
      params: {},
      saveAs: selectedTemplate.value ? fileStem(selectedTemplate.value) : "analysis-report",
      templatePath: selectedTemplate.value,
    });
    renderResult.value = result;
    previewUrl.value = `${result.previewUrl}?v=${Date.now()}`;
    activeRunID.value = result.runId;
    previewError.value = "";
    for (const line of result.log) pushLog("info", line);
    await refreshState();
    notify(format === "pdf" ? "PDF 已生成" : "HTML 报告已生成", "success");
  } catch (error) {
    const message = errorMessage(error);
    previewUrl.value = "";
    previewError.value = message;
    pushLog("error", message);
    notify(message, "error");
  } finally {
    reportBusy.value = false;
  }
}

function renderReportFromEditor(format: "html" | "pdf", content: string) {
  void renderReport(format, content);
}

async function saveTemplate(contentOverride?: string) {
  const content = contentOverride ?? currentReportContent();
  if (
    templateExternalChanged.value &&
    !window.confirm(
      "该 QMD 已在外部修改。现在保存会覆盖外部版本，是否继续？",
    )
  ) {
    return;
  }
  if (!selectedTemplate.value) {
    await saveQMDAs(content);
    return;
  }
  try {
    const saved = await backend().SaveText(selectedTemplate.value, content);
    selectedTemplate.value = saved.path;
    reportContent.value = saved.content;
    loadedTemplateContent.value = saved.content;
    templateExternalChanged.value = false;
    notify("QMD 已保存", "success");
  } catch (error) {
    notify(errorMessage(error), "error");
  }
}

async function saveQMDAs(contentOverride?: string) {
  const content = contentOverride ?? currentReportContent();
  try {
    const saved = await backend().SaveQMDAs(content);
    if (!saved.path) return;
    selectedTemplate.value = saved.path;
    reportContent.value = saved.content;
    loadedTemplateContent.value = saved.content;
    templateExternalChanged.value = false;
    if (
      state.value &&
      !state.value.templates.some((file) => file.path === saved.path)
    ) {
      state.value.templates.push({
        name: baseName(saved.path),
        path: saved.path,
      });
    }
    notify(`QMD 已另存为：${saved.path}`, "success");
  } catch (error) {
    notify(errorMessage(error), "error");
  }
}

async function chooseWorkspaceDirectory() {
  if (settingsBusy.value) return;
  if (state.value?.settings.workspaceOverride) {
    notify("当前工作区由 DUCKDB_REPORT_HOME 环境变量控制", "error");
    return;
  }
  try {
    const path = await backend().PickWorkspaceDirectory();
    if (path) {
      settingsDraft.value.workspace = path;
      await saveSettings();
    }
  } catch (error) {
    notify(errorMessage(error), "error");
  }
}

async function saveSettings() {
  if (settingsBusy.value) return;
  const switchingWorkspace =
    !!state.value &&
    settingsDraft.value.workspace.trim() !== state.value.settings.currentWorkspace;
  if (
    switchingWorkspace &&
    (sqlHasUnsavedChanges() || templateHasUnsavedChanges()) &&
    !window.confirm(
      "切换工作区会关闭所有已打开 SQL/QMD 并丢失未保存修改。是否继续？",
    )
  ) {
    settingsDraft.value.workspace = state.value?.settings.currentWorkspace ?? "";
    return;
  }
  settingsBusy.value = true;
  try {
    const previousWorkspace = state.value?.settings.currentWorkspace ?? "";
    const saved = await backend().SaveSettings(settingsDraft.value);
    if (state.value) state.value.settings = saved;
    settingsDraft.value = {
      displayName: saved.displayName,
      workspace: saved.workspace,
      uiFontSize: saved.uiFontSize || 13,
    };
    if (previousWorkspace && saved.currentWorkspace !== previousWorkspace) {
      const reloaded = await loadInitial();
      notify(
        reloaded
          ? "工作区已切换，文件和数据库均已重新加载"
          : "工作区已切换，但界面刷新失败",
        reloaded ? "success" : "error",
      );
    } else {
      notify("设置已保存", "success");
    }
  } catch (error) {
    notify(errorMessage(error), "error");
  } finally {
    settingsBusy.value = false;
  }
}

async function checkForUpdates(showFeedback = true) {
  if (updateBusy.value || updateDownloadBusy.value) return;
  updateBusy.value = true;
  updateError.value = "";
  try {
    const previousLatest = updateInfo.value?.latestVersion;
    const info = await backend().CheckForUpdates();
    updateInfo.value = info;
    if (previousLatest !== info.latestVersion) {
      updateDownloaded.value = null;
      updateProgress.value = null;
    }
    if (info.available) {
      pushLog("info", `发现新版本 ${releaseVersion(info.latestVersion)}。`);
      if (showFeedback) {
        notify(`发现新版本 ${releaseVersion(info.latestVersion)}`, "success");
      }
    } else if (showFeedback) {
      notify("当前已是最新正式版本", "success");
    }
  } catch (error) {
    updateError.value = friendlyUpdateError(error, "check");
    if (showFeedback) {
      notify(updateError.value, "error");
    }
  } finally {
    updateBusy.value = false;
  }
}

async function downloadUpdate() {
  if (
    updateBusy.value ||
    updateDownloadBusy.value ||
    !updateInfo.value?.available
  ) {
    return;
  }
  updateDownloadBusy.value = true;
  updateError.value = "";
  updateDownloaded.value = null;
  updateProgress.value = {
    phase: "preparing",
    downloaded: 0,
    total: updateInfo.value.assetSize || 0,
  };
  try {
    const download = await backend().DownloadUpdate();
    updateDownloaded.value = download;
    updateProgress.value = {
      phase: "complete",
      downloaded: download.size,
      total: download.size,
    };
    notify("更新包已下载并通过 SHA-256 校验", "success");
  } catch (error) {
    updateError.value = friendlyUpdateError(error, "download");
    updateProgress.value = null;
    notify(updateError.value, "error");
  } finally {
    updateDownloadBusy.value = false;
  }
}

async function openUpdateRelease() {
  try {
    await backend().OpenUpdateRelease();
  } catch {
    notify("无法打开 Release 页面，请稍后重试。", "error");
  }
}

async function openDownloadedUpdate() {
  try {
    await backend().OpenDownloadedUpdate();
  } catch {
    notify("无法打开已下载的更新包，请检查文件是否仍然存在。", "error");
  }
}

async function openWorkspaceFolder() {
  try {
    await backend().OpenWorkspace();
  } catch (error) {
    notify(errorMessage(error), "error");
  }
}

async function exportWorkspaceDuckDB() {
  if (exportWorkspaceBusy.value) return;
  exportWorkspaceBusy.value = true;
  try {
    const path = await backend().ExportWorkspaceDuckDB();
    if (path) notify(`工作库已导出：${path}`, "success");
  } catch (error) {
    notify(errorMessage(error), "error");
  } finally {
    exportWorkspaceBusy.value = false;
  }
}

async function openLatestOutput() {
  const runID = activeRunID.value || renderResult.value?.runId || latestRun.value?.id;
  if (!runID) {
    notify("当前没有可打开的产物", "error");
    return;
  }
  try {
    await backend().OpenOutput(runID, reportFormat.value);
  } catch (error) {
    notify(errorMessage(error), "error");
  }
}

async function downloadOutput() {
  const runID = activeRunID.value || renderResult.value?.runId || latestRun.value?.id;
  if (!runID) {
    notify("当前没有可下载的产物", "error");
    return;
  }
  try {
    const path = await backend().SaveOutput(runID, reportFormat.value);
    if (path) notify(`文件已保存：${path}`, "success");
  } catch (error) {
    notify(errorMessage(error), "error");
  }
}

function openRun(run: NonNullable<Bootstrap["runs"]>[number]) {
  if (!run.htmlPath && !run.pdfPath) return;
  reportFormat.value = run.htmlPath ? "html" : "pdf";
  activeRunID.value = run.id;
  previewError.value = "";
  previewUrl.value = `/preview/${run.id}/report.${reportFormat.value}?v=${Date.now()}`;
  activeView.value = "report";
}

watch(
  () => settingsDraft.value.uiFontSize,
  (size) => {
    const normalized = Math.min(17, Math.max(11, size || 13));
    document.documentElement.style.setProperty(
      "--ui-font-scale",
      String(normalized / 13),
    );
  },
  { immediate: true },
);

onMounted(async () => {
  const savedTheme = localStorage.getItem("duckdb-report-theme");
  const preferredDark = window.matchMedia("(prefers-color-scheme: dark)").matches;
  setTheme(
    isThemeName(savedTheme)
      ? savedTheme
      : preferredDark
        ? "dark"
        : "light",
  );
  window.addEventListener("resize", handleWindowResize);
  stopUpdateProgressEvents = window.runtime?.EventsOn<UpdateProgress>(
    "update:progress",
    (progress) => {
      if (progress && progress.phase) updateProgress.value = progress;
    },
  );
  stopWorkspaceFileEvents = window.runtime?.EventsOn<WorkspaceFileEvent>(
    "workspace:fileChanged",
    (event) => {
      void handleWorkspaceFileEvent(event);
    },
  );
  const loaded = await loadInitial();
  if (loaded) {
    void checkForUpdates(false);
    updatePollTimer = window.setInterval(
      () => void checkForUpdates(false),
      6 * 60 * 60 * 1000,
    );
  }
});

onBeforeUnmount(() => {
  stopSplitResize?.();
  stopSidebarResize?.();
  stopUpdateProgressEvents?.();
  stopWorkspaceFileEvents?.();
  if (updatePollTimer) window.clearInterval(updatePollTimer);
  if (runRefreshTimer) window.clearTimeout(runRefreshTimer);
  if (toastTimer) window.clearTimeout(toastTimer);
  window.removeEventListener("resize", handleWindowResize);
});
</script>

<template>
  <div class="app-shell" :data-theme="theme">
    <header class="titlebar">
      <div class="brand">
        <img class="brand-icon" :src="appIcon" alt="" aria-hidden="true" />
        <div class="brand-copy">
          <strong>{{ brandPrimary }}</strong>
        </div>
      </div>
      <div class="titlebar-breadcrumb">
        <span>{{ activeDocumentLabel }}</span>
        <AppIcon name="chevron" :size="13" />
        <strong>{{
          activeView === "data"
            ? "表编辑"
            : activeView === "query"
              ? "参数化查询"
              : activeView === "sql"
                ? "SQL 分析"
                : activeView === "settings"
                  ? "设置"
                  : activeView === "share"
                    ? "局域网分享"
                    : "报告生成"
        }}</strong>
      </div>
      <div class="titlebar-actions">
        <div class="runtime-pill" :class="{ ready: state?.environment.quartoPath }">
          <span class="pulse"></span>
          DuckDB {{ state?.environment.duckdbVersion || "…" }}
        </div>
        <button
          class="icon-button"
          :title="`切换主题 · 当前${activeThemeOption.label}`"
          aria-label="切换主题"
          @click="toggleTheme"
        >
          <AppIcon
            :name="theme === 'dark' || theme === 'abyss' ? 'sun' : 'moon'"
          />
        </button>
        <button
          class="icon-button"
          :class="{ active: inspectorOpen }"
          :title="inspectorOpen ? '收起右侧检查器' : '展开右侧检查器'"
          :aria-label="inspectorOpen ? '收起右侧检查器' : '展开右侧检查器'"
          @click="inspectorOpen = !inspectorOpen"
        >
          <AppIcon name="panel-right" />
        </button>
      </div>
    </header>

    <div v-if="loading" class="loading-screen">
      <div class="duck-loader">
        <span></span><span></span><span></span>
      </div>
      <p>正在连接本地分析工作区…</p>
    </div>

    <div v-else-if="fatalError" class="fatal-screen">
      <div class="fatal-card">
        <span class="eyebrow">STARTUP ERROR</span>
        <h1>工作区未能启动</h1>
        <pre>{{ fatalError }}</pre>
        <button class="primary-button" @click="loadInitial">重新连接</button>
      </div>
    </div>

    <div
      v-else
      class="app-body"
      :style="{ '--sidebar-width': `${sidebarWidth}px` }"
      :class="{
        'logs-visible': logsVisible,
        'inspector-hidden': !inspectorOpen,
      }"
    >
      <nav class="activity-rail">
        <button
          v-for="item in [
            { id: 'data', icon: 'table', label: '数据' },
            { id: 'sql', icon: 'terminal', label: 'SQL' },
            { id: 'report', icon: 'report', label: '报告' },
            { id: 'query', icon: 'search', label: '查询' },
            { id: 'share', icon: 'share', label: '分享' },
          ]"
          :key="item.id"
          class="rail-button"
          :class="{ active: activeView === item.id }"
          :title="item.label"
          @click="activeView = item.id as ViewName"
        >
          <AppIcon :name="item.icon" :size="20" />
          <span>{{ item.label }}</span>
        </button>
        <div class="rail-spacer"></div>
        <button
          class="rail-button"
          title="运行日志"
          @click="logsOpen = !logsOpen"
        >
          <span class="terminal-glyph">&gt;_</span>
          <span>日志</span>
        </button>
        <button
          class="rail-button"
          :class="{
            active: activeView === 'settings',
            'update-available': updateInfo?.available,
          }"
          :title="
            updateInfo?.available
              ? `设置 · 新版本 ${releaseVersion(updateInfo.latestVersion)} 可用`
              : '设置'
          "
          @click="activeView = 'settings'"
        >
          <AppIcon name="settings" :size="19" />
          <span>设置</span>
          <span
            v-if="updateInfo?.available"
            class="rail-update-badge"
            :aria-label="`新版本 ${releaseVersion(updateInfo.latestVersion)} 可用`"
          >
            1
          </span>
        </button>
      </nav>

      <aside class="sidebar">
        <div class="sidebar-heading">
          <div>
            <span class="eyebrow">EXPLORER</span>
            <h2>数据与分析资产</h2>
          </div>
          <button
            class="icon-button compact"
            title="刷新"
            aria-label="刷新工作区"
            @click="refreshState()"
          >
            <AppIcon name="refresh" :size="15" />
          </button>
        </div>

        <section class="workspace-nav" aria-label="工作区操作">
          <div class="workspace-nav-head">
            <div>
              <span class="eyebrow">WORKSPACE</span>
              <strong>当前工作区</strong>
            </div>
            <button
              type="button"
              class="icon-button compact"
              title="打开当前工作区目录"
              aria-label="打开当前工作区目录"
              @click="openWorkspaceFolder"
            >
              <AppIcon name="external" :size="14" />
            </button>
          </div>
          <code
            class="workspace-nav-path"
            :title="state?.settings.currentWorkspace"
          >
            {{ state?.settings.currentWorkspace }}
          </code>
          <div class="workspace-nav-actions">
            <button
              class="ghost-button small"
              :disabled="state?.settings.workspaceOverride || settingsBusy"
              @click="chooseWorkspaceDirectory"
            >
              <AppIcon name="file" :size="14" />
              切换工作区
            </button>
            <button
              class="ghost-button small"
              :disabled="exportWorkspaceBusy"
              @click="exportWorkspaceDuckDB"
            >
              <AppIcon name="download" :size="14" />
              {{ exportWorkspaceBusy ? "导出中…" : "导出数据库" }}
            </button>
          </div>
          <p v-if="state?.settings.workspaceOverride" class="workspace-nav-note">
            当前目录由 <code>DUCKDB_REPORT_HOME</code> 控制
          </p>
        </section>

        <section class="side-section assets-section">
          <div class="section-title">
            <span>数据文件与数据库</span>
            <div class="section-actions">
              <button
                v-if="sources.length"
                class="text-button danger-text"
                :disabled="sourceBusy"
                @click="clearDataOpen = true"
              >
                清空工作库
              </button>
              <button class="text-button" @click="chooseDataFile">
                <AppIcon name="plus" :size="14" /> 导入 / 连接
              </button>
            </div>
          </div>
          <p id="asset-tree-help" class="sr-only">
            按数据库、schema、表和视图分级浏览；激活表可进入表编辑器。
          </p>
          <details v-if="sources.length" class="source-disclosure">
            <summary>
              <span>已接入数据源</span>
              <span class="source-count">{{ sources.length }}</span>
            </summary>
            <div class="source-list">
              <div
                v-for="source in sources"
                :key="`${source.kind}-${source.table}`"
                class="source-chip"
              >
                <span>{{ source.kind.toUpperCase() }}</span>
                <strong>{{ source.table }}</strong>
                <button
                  type="button"
                  class="source-remove"
                  :disabled="sourceBusy"
                  :title="`移除 ${source.table}`"
                  :aria-label="`移除数据源 ${source.table}`"
                  @click="removeSource(source)"
                >
                  ×
                </button>
              </div>
            </div>
          </details>
          <div class="asset-tree-toolbar">
            <label class="search-field">
              <AppIcon name="search" :size="14" />
              <input
                v-model="sqlFilter"
                type="search"
                placeholder="筛选数据库、schema 或表"
                aria-label="筛选数据库、schema 或表"
              />
            </label>
            <button
              v-if="databaseTree.length && !sqlFilter.trim()"
              type="button"
              class="tree-toggle-all"
              :title="
                hasExpandedDatabaseNodes
                  ? '收起全部数据库与 schema'
                  : '展开当前数据库与主 schema'
              "
              :aria-label="hasExpandedDatabaseNodes ? '全部收起' : '展开当前数据库'"
              @click="toggleDatabaseTree"
            >
              <AppIcon
                :name="hasExpandedDatabaseNodes ? 'up' : 'down'"
                :size="13"
              />
              <span>{{ hasExpandedDatabaseNodes ? "全部收起" : "展开当前" }}</span>
            </button>
          </div>
          <div
            id="asset-database-tree"
            class="database-tree"
            aria-describedby="asset-tree-help"
          >
            <div
              v-for="(databaseNode, databaseIndex) in databaseTree"
              :key="databaseNode.database.name"
              class="database-node"
            >
              <div class="database-row">
                <button
                  type="button"
                  class="tree-row database-tree-row"
                  :title="databaseNode.database.path || databaseNode.database.name"
                  :aria-expanded="isDatabaseExpanded(databaseNode)"
                  :aria-controls="`database-children-${databaseIndex}`"
                  @click="toggleTreeNode(
                    databaseNodeKey(databaseNode.database),
                    databaseNode.database.isCurrent || databaseTree.length === 1,
                  )"
                >
                  <span
                    class="tree-chevron"
                    :class="{ expanded: isDatabaseExpanded(databaseNode) }"
                  >
                    <AppIcon name="chevron" :size="11" />
                  </span>
                  <AppIcon name="database" :size="15" />
                  <span class="tree-node-name">{{ databaseNode.database.name }}</span>
                  <span
                    v-if="databaseNode.database.isCurrent"
                    class="tree-badge local"
                  >LOCAL</span>
                  <span v-else class="tree-badge attached">ATTACHED</span>
                  <span
                    v-if="databaseNode.database.readOnly"
                    class="tree-badge readonly"
                  >READ ONLY</span>
                  <small>{{ databaseNode.tableCount }}</small>
                </button>
                <button
                  v-if="databaseSource(databaseNode.database)"
                  type="button"
                  class="tree-disconnect"
                  :disabled="sourceBusy"
                  :title="`断开 ${databaseNode.database.name}`"
                  :aria-label="`断开数据库 ${databaseNode.database.name}`"
                  @click="detachDatabase(databaseNode.database)"
                >
                  <AppIcon name="trash" :size="12" />
                </button>
              </div>

              <div
                v-if="isDatabaseExpanded(databaseNode)"
                :id="`database-children-${databaseIndex}`"
                class="tree-children database-children"
              >
                <div
                  v-for="(schema, schemaIndex) in databaseNode.schemas"
                  :key="`${databaseNode.database.name}.${schema.name}`"
                  class="schema-node"
                >
                  <button
                    type="button"
                    class="tree-row schema-tree-row"
                    :aria-expanded="isSchemaExpanded(databaseNode.database, schema)"
                    :aria-controls="`schema-children-${databaseIndex}-${schemaIndex}`"
                    @click="toggleTreeNode(
                      schemaNodeKey(databaseNode.database, schema.name),
                      schema.name === 'main',
                    )"
                  >
                    <span
                      class="tree-chevron"
                      :class="{
                        expanded: isSchemaExpanded(databaseNode.database, schema),
                      }"
                    >
                      <AppIcon name="chevron" :size="10" />
                    </span>
                    <span class="schema-branch-dot"></span>
                    <span class="tree-node-name">{{ schema.name }}</span>
                    <small>{{ schema.tables.length }}</small>
                  </button>

                  <div
                    v-if="isSchemaExpanded(databaseNode.database, schema)"
                    :id="`schema-children-${databaseIndex}-${schemaIndex}`"
                    class="tree-children schema-children"
                  >
                    <button
                      v-for="table in schema.tables"
                      :key="`${table.catalog}.${table.schema}.${table.name}`"
                      type="button"
                      class="tree-row table-row"
                      :title="`${table.catalog}.${table.schema}.${table.name}`"
                      :aria-label="`${table.name}，${tableKindLabel(table)}`"
                      @click="openTableEditor(table)"
                    >
                      <AppIcon name="table" :size="14" />
                      <span class="tree-node-name">{{ table.name }}</span>
                      <small>{{ tableKindLabel(table) }}</small>
                    </button>
                  </div>
                </div>
                <div
                  v-if="databaseNode.schemas.length === 0"
                  class="sidebar-empty compact"
                >
                  此数据库暂无可用表
                </div>
              </div>
            </div>
            <div v-if="databaseTree.length === 0" class="sidebar-empty">
              {{ sqlFilter.trim() ? "没有匹配的数据库或表" : "尚未接入数据表" }}
            </div>
          </div>
        </section>

        <div class="sidebar-footer">
          <span>WORKSPACE</span>
          <code>{{ state?.database }}</code>
        </div>
      </aside>

      <div
        class="sidebar-resizer"
        role="separator"
        aria-label="调整数据与分析资产栏宽度"
        aria-orientation="vertical"
        :aria-valuenow="sidebarWidth"
        aria-valuemin="240"
        aria-valuemax="640"
        tabindex="0"
        title="拖动调整宽度，双击恢复默认"
        @pointerdown.prevent="beginSidebarResize"
        @keydown.left.prevent="nudgeSidebar(-20)"
        @keydown.right.prevent="nudgeSidebar(20)"
        @dblclick="resetSidebarWidth"
      ></div>

      <main class="main-workspace">
        <TableEditorPage
          v-if="activeView === 'data'"
          :tables="sqlCompletionTables"
          :databases="state?.databases ?? []"
          :active-table="activeTable"
          :scope-key="state?.workspace ?? ''"
          @saved="handleTableEditorSaved"
          @schema-changed="handleTableEditorSchemaChanged"
          @select-table="activeTable = $event"
        />

        <QueryPagesPage
          v-else-if="activeView === 'query'"
          :sql-files="sqlFiles"
          :query-pages="state?.queryPages ?? []"
          :tables="sqlCompletionTables"
          :functions="sqlCompletionFunctions"
          :keywords="sqlCompletionKeywords"
          @changed="refreshState()"
        />

        <section v-else-if="activeView === 'sql'" class="view-panel sql-view">
          <div class="page-head compact-head">
            <div>
              <span class="eyebrow">SQL WORKBENCH</span>
              <h1>SQL 分析</h1>
            </div>
            <div class="page-actions">
              <select
                :value="''"
                class="select-control"
                aria-label="打开 SQL 文件"
                @change="selectSQLFile"
              >
                <option value="">打开 SQL 文件…</option>
                <option v-for="file in sqlFiles" :key="file.path" :value="file.path">{{ file.name }}</option>
              </select>
              <button class="ghost-button" @click="saveSQL()">
                <AppIcon name="save" :size="15" /> 保存
              </button>
              <button class="ghost-button" @click="saveSQLAs()">
                <AppIcon name="file" :size="15" /> 另存为
              </button>
              <button class="primary-button" :disabled="sqlBusy" @click="runSQL()">
                <AppIcon name="play" :size="15" />
                {{ sqlBusy ? "执行中…" : "运行" }}
              </button>
            </div>
          </div>

          <div class="sql-workbench-frame">
          <div class="sql-tab-strip">
            <div
              class="sql-tab-bar"
              role="tablist"
              aria-label="已打开的 SQL"
              title="双击空白处新建 SQL 标签"
              @dblclick.self="newSQLFile"
            >
              <button
                v-for="tab in sqlTabs"
                :key="tab.id"
                :id="`sql-tab-button-${tab.id}`"
                type="button"
                class="sql-tab-item"
                :class="{
                  active: tab.id === activeSQLTabId,
                  dirty: sqlTabDirty(tab),
                  running: tab.busy,
                }"
                role="tab"
                :aria-selected="tab.id === activeSQLTabId"
                aria-controls="sql-active-panel"
                aria-keyshortcuts="Delete"
                :aria-label="
                  `${tab.title}${tab.busy ? '，正在执行' : sqlTabDirty(tab) ? '，有未保存修改' : ''}`
                "
                :title="`${tab.path || tab.title} · 按 Delete 关闭`"
                :tabindex="tab.id === activeSQLTabId ? 0 : -1"
                @click="activateSQLTab(tab.id)"
                @keydown.left.prevent="activateAdjacentSQLTab(-1)"
                @keydown.right.prevent="activateAdjacentSQLTab(1)"
                @keydown.home.prevent="activateSQLTab(sqlTabs[0]?.id ?? '', 'tab')"
                @keydown.end.prevent="
                  activateSQLTab(sqlTabs[sqlTabs.length - 1]?.id ?? '', 'tab')
                "
                @keydown.delete.prevent="closeSQLTab(tab.id)"
              >
                <AppIcon class="sql-tab-icon" name="sql" :size="13" />
                <span class="sql-tab-title">{{ tab.title }}</span>
                <span
                  v-if="tab.busy"
                  class="sql-tab-status running"
                  aria-hidden="true"
                ></span>
                <span
                  v-else-if="sqlTabDirty(tab)"
                  class="sql-tab-status dirty"
                  aria-hidden="true"
                ></span>
                <span
                  class="sql-tab-close"
                  aria-hidden="true"
                  @click.stop="closeSQLTab(tab.id)"
                >
                  <AppIcon name="close" :size="11" />
                </span>
              </button>
            </div>
            <div class="sql-tab-actions">
              <button
                v-if="!sqlEditorCollapsed"
                type="button"
                class="text-button sql-editor-collapse"
                title="收起 SQL 编辑器"
                @click="toggleSQLPane('editor')"
              >
                收起
              </button>
              <button
                type="button"
                class="sql-tab-add"
                title="新建 SQL 标签"
                aria-label="新建 SQL 标签"
                @click="newSQLFile"
              >
                <AppIcon name="plus" :size="14" />
              </button>
            </div>
          </div>

          <div
            ref="sqlSplitRef"
            id="sql-active-panel"
            class="sql-split-layout"
            :class="{ 'editor-only': sqlResultCollapsed }"
            role="tabpanel"
            :aria-labelledby="`sql-tab-button-${activeSQLTabId}`"
          >
            <section
              v-if="!sqlEditorCollapsed"
              class="editor-card sql-editor-card"
              :style="{ flexBasis: `${sqlEditorRatio}%` }"
            >
              <div v-if="sqlParameterNames.length" class="sql-parameter-bar">
                <span class="sql-parameter-bar-label">SQL 参数</span>
                <label v-for="name in sqlParameterNames" :key="name">
                  <code>${{ name }}</code>
                  <input
                    v-model="sqlParameterValues[name]"
                    :placeholder="`输入 ${name}`"
                    @keydown.enter.prevent="runSQL()"
                  />
                </label>
              </div>
              <SqlEditor
                ref="sqlEditorRef"
                v-model="sqlContent"
                :document-key="activeSQLTabId"
                :tables="sqlCompletionTables"
                :functions="sqlCompletionFunctions"
                :keywords="sqlCompletionKeywords"
                :busy="sqlBusy"
                :complete-parser="SQLParserCompletions"
                :complete-files="ListSQLCompletionFiles"
                @run="runSQLFromEditor"
                @save="saveSQL"
                @save-as="saveSQLAs"
              />
            </section>
            <button
              v-else
              type="button"
              class="pane-collapsed-strip horizontal"
              @click="toggleSQLPane('editor')"
            >
              <AppIcon name="terminal" :size="14" />
              展开 SQL 编辑器
            </button>

            <div
              v-if="!sqlEditorCollapsed && !sqlResultCollapsed"
              class="split-divider horizontal"
              role="separator"
              aria-label="调整 SQL 编辑器与查询结果高度"
              aria-orientation="horizontal"
              :aria-valuenow="Math.round(sqlEditorRatio)"
              aria-valuemin="28"
              aria-valuemax="76"
              tabindex="0"
              @pointerdown="beginSplitResize('sql', $event)"
              @keydown.up.prevent="nudgeSplit('sql', -4)"
              @keydown.down.prevent="nudgeSplit('sql', 4)"
            >
              <span></span>
            </div>

            <section v-if="!sqlResultCollapsed" class="result-card sql-result-card">
              <div class="sql-output-tabs">
                <div class="sql-output-tab-list" role="tablist" aria-label="SQL 输出">
                  <button
                    id="sql-results-tab"
                    type="button"
                    class="sql-output-tab"
                    :class="{ active: sqlOutputTab === 'result' }"
                    role="tab"
                    :aria-selected="sqlOutputTab === 'result'"
                    aria-controls="sql-results-panel"
                    :tabindex="sqlOutputTab === 'result' ? 0 : -1"
                    @click="sqlOutputTab = 'result'"
                    @keydown.right.prevent="sqlOutputTab = 'history'"
                  >
                    <AppIcon name="table" :size="13" />
                    <span>查询结果</span>
                    <span v-if="sqlResult" class="sql-output-count">
                      {{ sqlResult.rowCount }}
                    </span>
                  </button>
                  <button
                    id="sql-history-tab"
                    type="button"
                    class="sql-output-tab"
                    :class="{ active: sqlOutputTab === 'history' }"
                    role="tab"
                    :aria-selected="sqlOutputTab === 'history'"
                    aria-controls="sql-history-panel"
                    :tabindex="sqlOutputTab === 'history' ? 0 : -1"
                    @click="sqlOutputTab = 'history'"
                    @keydown.left.prevent="sqlOutputTab = 'result'"
                  >
                    <AppIcon name="history" :size="13" />
                    <span>历史记录</span>
                    <span v-if="sqlHistory.length" class="sql-output-count">
                      {{ sqlHistory.length }}
                    </span>
                  </button>
                </div>
                <div class="pane-head-actions">
                  <button
                    v-if="sqlOutputTab === 'result' && sqlResult"
                    class="text-button"
                    @click="clearActiveSQLResult"
                  >
                    清空
                  </button>
                  <button type="button" class="text-button" @click="toggleSQLPane('result')">
                    收起
                  </button>
                </div>
              </div>

              <div
                v-if="sqlOutputTab === 'result'"
                id="sql-results-panel"
                class="sql-output-content"
                role="tabpanel"
                aria-labelledby="sql-results-tab"
              >
                <div v-if="sqlResultStale" class="sql-result-notice" role="status">
                  <AppIcon name="alert" :size="13" />
                  SQL 已修改，运行后更新结果
                </div>
                <ResultGrid :result="sqlResult" :empty-text="sqlResultEmptyText" />
              </div>

              <div
                v-else
                id="sql-history-panel"
                class="sql-output-content sql-history-panel"
                role="tabpanel"
                aria-labelledby="sql-history-tab"
              >
                <div class="sql-history-toolbar">
                  <span class="sql-history-summary">
                    {{ filteredSQLHistory.length }} 条执行记录 ·
                    点击记录载入新标签
                  </span>
                  <label class="sql-history-search">
                    <AppIcon name="search" :size="13" />
                    <input
                      v-model="sqlHistoryFilter"
                      type="search"
                      placeholder="筛选 SQL、标签或错误信息"
                      aria-label="筛选 SQL 历史记录"
                    />
                  </label>
                  <button
                    v-if="sqlHistory.length"
                    type="button"
                    class="sql-history-clear"
                    aria-label="清空历史"
                    @click="clearSQLHistory"
                  >
                    清空
                  </button>
                </div>

                <div v-if="sqlHistory.length === 0" class="sql-history-empty">
                  <span class="sql-history-empty-icon">
                    <AppIcon name="history" :size="22" />
                  </span>
                  <strong>还没有执行记录</strong>
                  <p>在任意 SQL 标签点击“运行”后，实际执行的语句会记录在这里。</p>
                </div>
                <div
                  v-else-if="filteredSQLHistory.length === 0"
                  class="sql-history-empty compact"
                >
                  <strong>没有匹配的历史 SQL</strong>
                  <p>尝试调整筛选关键词。</p>
                </div>
                <div v-else class="sql-history-content">
                  <div class="sql-history-list">
                    <button
                      v-for="entry in filteredSQLHistory"
                      :key="entry.id"
                      type="button"
                      class="sql-history-item"
                      :class="{
                        failed: !entry.ok,
                        selected: entry.id === sqlHistoryPreviewEntry?.id,
                      }"
                      :title="`${entry.tabTitle} · ${entry.ok ? `${entry.rowCount} 行` : entry.error}`"
                      :aria-label="`${entry.ok ? '执行成功' : '执行失败'}，${formatSQLHistoryTime(entry.ranAt)}，${entry.sql}${entry.error ? `，错误：${entry.error}` : ''}，耗时 ${entry.durationMs} 毫秒，点击载入新标签`"
                      @mouseenter="sqlHistoryPreviewId = entry.id"
                      @focus="sqlHistoryPreviewId = entry.id"
                      @click="restoreSQLHistory(entry)"
                    >
                      <span class="sql-history-state">
                        <AppIcon
                          :name="entry.ok ? 'check' : 'alert'"
                          :size="13"
                        />
                      </span>
                      <time class="sql-history-time">
                        {{ formatSQLHistoryTime(entry.ranAt) }}
                      </time>
                      <span class="sql-history-main">
                        <code class="sql-history-sql">{{ entry.sql }}</code>
                        <span v-if="entry.error" class="sql-history-error">
                          执行失败 · {{ entry.error }}
                        </span>
                      </span>
                      <span
                        class="sql-history-duration"
                        :class="{ slow: entry.durationMs >= 1000 }"
                      >
                        {{ entry.durationMs }} ms
                      </span>
                    </button>
                  </div>

                  <aside
                    v-if="sqlHistoryPreviewEntry"
                    class="sql-history-preview"
                    aria-label="历史 SQL 预览"
                    aria-live="polite"
                  >
                    <div class="sql-history-preview-head">
                      <div class="sql-history-preview-title">
                        <span
                          class="sql-history-preview-state"
                          :class="{ failed: !sqlHistoryPreviewEntry.ok }"
                        >
                          <AppIcon
                            :name="sqlHistoryPreviewEntry.ok ? 'check' : 'alert'"
                            :size="12"
                          />
                        </span>
                        <strong>{{ sqlHistoryPreviewEntry.tabTitle }}</strong>
                      </div>
                      <time>
                        {{ formatSQLHistoryTime(sqlHistoryPreviewEntry.ranAt) }}
                      </time>
                    </div>
                    <div class="sql-history-preview-meta">
                      <span v-if="sqlHistoryPreviewEntry.ok">
                        {{ sqlHistoryPreviewEntry.rowCount }} 行
                      </span>
                      <span v-else class="failed">执行失败</span>
                      <span>{{ sqlHistoryPreviewEntry.durationMs }} ms</span>
                      <span class="sql-history-preview-path">
                        {{ sqlHistoryPreviewEntry.path || "未保存 SQL" }}
                      </span>
                    </div>
                    <div class="sql-history-preview-code">
                      <SqlPreview
                        :sql="sqlHistoryPreviewEntry.sql"
                        aria-label="历史 SQL 格式化预览"
                        :max-height="420"
                        fill-height
                        frameless
                      />
                    </div>
                    <div class="sql-history-preview-foot">
                      <span
                        v-if="sqlHistoryPreviewEntry.error"
                        class="sql-history-preview-error"
                      >
                        {{ sqlHistoryPreviewEntry.error }}
                      </span>
                      <span v-else class="sql-history-preview-format-note">
                        DuckDB 格式化预览
                      </span>
                      <button
                        type="button"
                        class="sql-history-preview-load"
                        @click="restoreSQLHistory(sqlHistoryPreviewEntry)"
                      >
                        载入新标签
                      </button>
                    </div>
                  </aside>
                </div>
              </div>
            </section>
            <button
              v-else
              type="button"
              class="pane-collapsed-strip horizontal"
              @click="toggleSQLPane('result')"
            >
              <AppIcon name="history" :size="14" />
              展开结果与历史
            </button>
          </div>
          </div>
        </section>

        <section v-else-if="activeView === 'report'" class="view-panel report-view">
          <div class="page-head compact-head">
            <div>
              <span class="eyebrow">QUARTO COMPOSER</span>
              <h1>报告生成</h1>
            </div>
            <div class="page-actions">
              <select
                :value="selectedTemplate"
                class="select-control wide"
                aria-label="选择报告模板"
                :title="selectedTemplate || '临时报告（未保存）'"
                @change="selectTemplateFile"
              >
                <option value="">临时报告（未保存）</option>
                <option v-for="file in templates" :key="file.path" :value="file.path">{{ file.path }}</option>
              </select>
              <button
                class="ghost-button"
                aria-label="新建 QMD"
                title="新建 QMD"
                @click="newQMDFile"
              >
                <AppIcon name="plus" :size="15" />
              </button>
              <button
                class="ghost-button"
                aria-label="保存"
                title="保存"
                @click="saveTemplate()"
              >
                <AppIcon name="save" :size="15" />
              </button>
              <button
                class="ghost-button"
                aria-label="另存为"
                title="另存为"
                @click="saveQMDAs()"
              >
                <AppIcon name="file" :size="15" />
              </button>
              <button
                class="ghost-button"
                aria-label="局域网分享"
                title="局域网分享"
                @click="activeView = 'share'"
              >
                <AppIcon name="share" :size="15" />
              </button>
              <button class="secondary-button" :disabled="reportBusy || !!qmdDependencyError" :title="qmdSupportsPDF ? qmdDependencyError : '当前 QMD 不是 PDF 模板；点击可查看说明'" @click="renderReport('pdf')">
                PDF
              </button>
              <button
                class="primary-button"
                :disabled="reportBusy || !!qmdDependencyError"
                :title="qmdDependencyError || '渲染 HTML 报告'"
                :aria-label="reportBusy && reportFormat === 'html' ? '正在渲染 HTML 报告' : '渲染 HTML 报告'"
                @click="renderReport('html')"
              >
                <AppIcon name="play" :size="15" />
                {{ reportBusy && reportFormat === "html" ? "渲染中…" : "渲染" }}
              </button>
            </div>
          </div>

          <div class="qmd-runtime-strip" :class="{ blocked: qmdDependencyError }">
            <div class="qmd-runtime-copy">
              <span class="runtime-badge">QMD</span>
              <p v-if="qmdDependencyError">{{ qmdDependencyError }}</p>
              <p v-else-if="qmdUsesR">检测到 R 代码块，将使用 {{ state?.environment.rVersion || "Rscript" }} 执行。</p>
              <p v-else-if="qmdUsesPython">检测到 Python 代码块，将使用 Python + Jupyter 执行。</p>
              <p v-else>当前模板没有 R/Python 代码块；正文可直接渲染。数据分析代码应直接写在 QMD 中。</p>
            </div>
            <span v-if="qmdUsesR" class="runtime-chip" :class="{ success: state?.environment.rPath }">R</span>
            <span v-if="qmdUsesPython" class="runtime-chip" :class="{ success: state?.environment.jupyterAvailable }">Python / Jupyter</span>
          </div>

          <div
            ref="reportSplitRef"
            class="report-layout"
            :class="{ 'editor-only': reportPreviewCollapsed }"
          >
            <section
              v-if="!reportEditorCollapsed"
              class="editor-card report-editor"
              :style="{ flexBasis: `${reportEditorRatio}%` }"
            >
              <div class="editor-topline">
                <span :class="{ 'scratch-document': !selectedTemplate }">
                  {{ selectedTemplate || "临时 QMD（未保存）" }}
                </span>
                <div class="pane-head-actions">
                  <span>{{ reportContent.split("\n").length }} lines</span>
                  <button type="button" class="text-button" @click="toggleReportPane('editor')">
                    收起
                  </button>
                </div>
              </div>
              <QmdEditor
                ref="qmdEditorRef"
                v-model="reportContent"
                :busy="reportBusy"
                @render="renderReportFromEditor"
                @save="saveTemplate"
                @save-as="saveQMDAs"
                @new="newQMDFile"
              />
            </section>
            <button
              v-else
              type="button"
              class="pane-collapsed-strip vertical"
              @click="toggleReportPane('editor')"
            >
              <AppIcon name="file" :size="14" />
              展开 QMD 编辑器
            </button>

            <div
              v-if="!reportEditorCollapsed && !reportPreviewCollapsed"
              class="split-divider vertical"
              role="separator"
              aria-label="调整 QMD 与 HTML 预览宽度"
              aria-orientation="vertical"
              :aria-valuenow="Math.round(reportEditorRatio)"
              aria-valuemin="28"
              aria-valuemax="72"
              tabindex="0"
              @pointerdown="beginSplitResize('report', $event)"
              @keydown.left.prevent="nudgeSplit('report', -3)"
              @keydown.right.prevent="nudgeSplit('report', 3)"
            >
              <span></span>
            </div>

            <section v-if="!reportPreviewCollapsed" class="report-preview-card">
              <div class="preview-toolbar">
                <div class="preview-tabs">
                  <button class="active">{{ reportFormat.toUpperCase() }}</button>
                  <span>{{ activeRunID || "尚未渲染" }}</span>
                </div>
                <div class="preview-actions">
                  <button type="button" class="text-button" @click="toggleReportPane('preview')">
                    收起
                  </button>
                  <button class="text-button" :disabled="!activeRunID" @click="openLatestOutput">
                    <AppIcon name="external" :size="14" /> 打开产物
                  </button>
                  <button class="text-button" :disabled="!activeRunID" @click="downloadOutput">
                    <AppIcon name="download" :size="14" /> 下载文件
                  </button>
                </div>
              </div>
              <div v-if="reportBusy" class="preview-loading">
                <div class="duck-loader small"><span></span><span></span><span></span></div>
                <p>{{ reportBusyLabel }}</p>
              </div>
              <div v-else-if="previewError" class="preview-error">
                <div class="empty-mark"><AppIcon name="report" :size="26" /></div>
                <h3>本次报告渲染失败</h3>
                <pre>{{ previewError }}</pre>
                <p>原预览已清除。请修复 QMD、数据或运行时依赖后重新渲染。</p>
              </div>
              <iframe
                v-else-if="previewUrl"
                :src="previewUrl"
                class="report-frame"
                title="Quarto 报告预览"
              ></iframe>
              <div v-else class="preview-placeholder">
                <div class="empty-mark"><AppIcon name="report" :size="28" /></div>
                <h3>渲染并预览报告</h3>
                <p>Quarto 会生成自包含 HTML 或 PDF，并保留运行目录中的源码与日志。</p>
              </div>
            </section>
            <button
              v-else
              type="button"
              class="pane-collapsed-strip vertical"
              @click="toggleReportPane('preview')"
            >
              <AppIcon name="report" :size="14" />
              展开报告预览
            </button>
          </div>
        </section>

        <section v-else-if="activeView === 'share'" class="view-panel share-view">
          <SharePage
            :runs="runs"
            :query-pages="state?.queryPages ?? []"
            :active-run-id="activeRunID"
            :refresh-runs="refreshRuns"
          />
        </section>

        <section v-else class="view-panel settings-view">
          <div class="page-head settings-page-head">
            <div>
              <span class="eyebrow">APPLICATION SETTINGS</span>
              <h1>设置</h1>
              <p>配置应用名称、界面外观和报告运行时。工作区切换与数据库导出位于左侧数据资产栏。</p>
            </div>
            <button class="primary-button" :disabled="settingsBusy" @click="saveSettings">
              <AppIcon name="save" :size="15" />
              {{ settingsBusy ? "保存中…" : "保存设置" }}
            </button>
          </div>

          <div class="settings-layout">
            <div class="settings-column">
              <section class="settings-card">
                <div class="settings-card-head">
                  <div class="settings-card-icon"><AppIcon name="report" :size="19" /></div>
                  <div>
                    <span class="eyebrow">GENERAL</span>
                    <h2>应用名称</h2>
                  </div>
                </div>
                <p class="settings-description">
                  修改窗口标题、页面品牌和 About 信息。可执行文件及 Bundle ID 仍需在构建配置中修改。
                </p>
                <label class="form-field">
                  <span>显示名称</span>
                  <input v-model="settingsDraft.displayName" maxlength="80" placeholder="DuckDB Report Studio" />
                </label>
                <div class="settings-readonly-grid">
                  <div>
                    <span>当前版本</span>
                    <div class="settings-version-value">
                      <code>{{ state?.settings.version || "未知" }}</code>
                      <span
                        v-if="state?.settings.build"
                        class="version-build-badge"
                        :title="`非正式版本 · Build ${state.settings.build}`"
                      >
                        build {{ state.settings.build }}
                      </span>
                    </div>
                  </div>
                  <div><span>配置文件</span><code>{{ state?.settings.settingsPath }}</code></div>
                </div>
              </section>

              <section class="settings-card">
                <div class="settings-card-head">
                  <div class="settings-card-icon"><AppIcon name="sun" :size="19" /></div>
                  <div>
                    <span class="eyebrow">APPEARANCE</span>
                    <h2>界面主题</h2>
                  </div>
                </div>
                <div class="theme-options" role="group" aria-label="界面主题">
                  <button
                    v-for="option in themeOptions"
                    :key="option.id"
                    type="button"
                    :class="{ active: theme === option.id }"
                    :aria-pressed="theme === option.id"
                    @click="setTheme(option.id)"
                  >
                    <span class="theme-preview" :class="option.id"></span>
                    <strong>{{ option.label }}</strong>
                    <small>{{ option.description }}</small>
                  </button>
                </div>
                <div class="ui-font-size-setting">
                  <div class="ui-font-size-head">
                    <div>
                      <strong>界面字体大小</strong>
                      <small>影响菜单、表格、按钮和设置页面文字</small>
                    </div>
                    <span>{{ settingsDraft.uiFontSize }} px</span>
                  </div>
                  <input
                    v-model.number="settingsDraft.uiFontSize"
                    type="range"
                    min="11"
                    max="17"
                    step="1"
                    aria-label="界面字体大小"
                  />
                  <div class="ui-font-size-presets">
                    <button
                      v-for="option in uiFontSizeOptions"
                      :key="option.value"
                      type="button"
                      :class="{ active: settingsDraft.uiFontSize === option.value }"
                      @click="settingsDraft.uiFontSize = option.value"
                    >
                      <strong>{{ option.label }}</strong>
                      <small>{{ option.value }} px</small>
                    </button>
                  </div>
                  <p>编辑器文字大小可在 SQL/QMD 编辑栏使用快捷键单独调整。</p>
                </div>
              </section>

            </div>

            <div class="settings-column">
              <section class="settings-card">
                <div class="settings-card-head">
                  <div class="settings-card-icon"><AppIcon name="terminal" :size="19" /></div>
                  <div>
                    <span class="eyebrow">RUNTIME</span>
                    <h2>报告运行时</h2>
                  </div>
                </div>
                <div class="runtime-checks">
                  <div class="runtime-check">
                    <span class="env-dot ready"></span>
                    <div><strong>DuckDB</strong><small>{{ state?.environment.duckdbVersion }}</small></div>
                    <span class="runtime-check-status">可用</span>
                  </div>
                  <div class="runtime-check">
                    <span class="env-dot" :class="{ ready: state?.environment.quartoPath }"></span>
                    <div><strong>Quarto</strong><small>{{ state?.environment.quartoVersion || "未找到" }}</small></div>
                    <span class="runtime-check-status">{{ state?.environment.quartoPath ? "可用" : "缺失" }}</span>
                  </div>
                  <div class="runtime-check">
                    <span class="env-dot" :class="{ ready: state?.environment.rPath }"></span>
                    <div><strong>R / Rscript</strong><small>{{ state?.environment.rVersion || "未安装" }}</small></div>
                    <span class="runtime-check-status">{{ state?.environment.rPath ? "可用" : "可选" }}</span>
                  </div>
                  <div class="runtime-check">
                    <span class="env-dot" :class="{ ready: state?.environment.pythonPath }"></span>
                    <div><strong>Python / Jupyter</strong><small>{{ state?.environment.pythonVersion || "未安装" }}</small></div>
                    <span class="runtime-check-status">{{ state?.environment.jupyterAvailable ? "可用" : "可选" }}</span>
                  </div>
                  <div class="runtime-check">
                    <span class="env-dot" :class="{ ready: state?.environment.pdfAvailable }"></span>
                    <div><strong>PDF / Typst</strong><small>Quarto 报告导出能力</small></div>
                    <span class="runtime-check-status">{{ state?.environment.pdfAvailable ? "可用" : "缺失" }}</span>
                  </div>
                </div>
              </section>

              <section class="settings-card settings-update-card">
                <div class="settings-card-head">
                  <div class="settings-card-icon"><AppIcon name="download" :size="19" /></div>
                  <div>
                    <span class="eyebrow">SOFTWARE UPDATE</span>
                    <h2>软件更新</h2>
                  </div>
                  <span
                    class="update-state-pill"
                    role="status"
                    aria-live="polite"
                    :class="{
                      available: updateInfo?.available,
                      current: updateInfo && !updateInfo.available,
                      error: updateError,
                      downloading: updateDownloadBusy,
                    }"
                  >
                    {{
                      updateDownloadBusy
                        ? "下载中"
                        : updateBusy
                        ? "检查中"
                        : updateError
                          ? "操作失败"
                          : updateInfo?.available
                            ? "有新版本"
                            : updateInfo
                              ? "已是最新"
                              : "尚未检查"
                    }}
                  </span>
                </div>
                <p class="settings-description">
                  应用会静默跟踪 GitHub Release，并在发现新版时点亮左下角设置按钮的角标。
                  更新包下载后会自动执行 SHA-256 校验。
                </p>

                <div class="update-version-row">
                  <div class="update-version-cell">
                    <span>当前版本</span>
                    <strong>{{ releaseVersion(state?.settings.version) }}</strong>
                    <small
                      v-if="state?.settings.build"
                      class="version-build-badge"
                      :title="`非正式版本 · Build ${state.settings.build}`"
                    >
                      build {{ state.settings.build }}
                    </small>
                  </div>
                  <AppIcon name="chevron" :size="16" />
                  <div class="update-version-cell latest">
                    <span>GitHub 最新正式版</span>
                    <strong>{{ releaseVersion(updateInfo?.latestVersion) }}</strong>
                  </div>
                  <div class="update-actions">
                    <button
                      class="ghost-button small"
                      :disabled="updateBusy || updateDownloadBusy"
                      @click="checkForUpdates()"
                    >
                      <AppIcon name="refresh" :size="14" />
                      {{ updateBusy ? "检查中…" : "检查更新" }}
                    </button>
                    <button
                      class="ghost-button small"
                      :disabled="!updateInfo?.releaseUrl"
                      @click="openUpdateRelease"
                    >
                      <AppIcon name="external" :size="14" />
                      Release
                    </button>
                  </div>
                </div>

                <div v-if="updateError" class="update-error" role="alert">
                  {{ updateError }}
                </div>

                <div v-if="updateInfo?.available" class="update-release">
                  <div class="update-release-head">
                    <div>
                      <span class="eyebrow">LATEST RELEASE</span>
                      <h3>{{ updateInfo.releaseName || releaseVersion(updateInfo.latestVersion) }}</h3>
                    </div>
                    <span v-if="updateInfo.publishedAt">
                      发布于 {{ formatReleaseDate(updateInfo.publishedAt) }}
                    </span>
                  </div>
                  <pre v-if="updateInfo.releaseNotes" class="update-release-notes">{{ updateInfo.releaseNotes }}</pre>
                  <p v-else class="update-release-empty">该 Release 未提供更新说明。</p>

                  <div class="update-download-row">
                    <div>
                      <strong>{{ updateInfo.assetName || "当前平台暂无匹配安装包" }}</strong>
                      <small v-if="updateInfo.assetName">
                        {{ formatBytes(updateInfo.assetSize) }} · 下载至 Downloads/duckdb-report-updates
                      </small>
                    </div>
                    <div class="update-actions">
                      <button
                        class="primary-button"
                        :disabled="!updateInfo.assetName || updateDownloadBusy || updateBusy"
                        @click="downloadUpdate"
                      >
                        <AppIcon name="download" :size="15" />
                        {{ updateDownloadBusy ? updateProgressLabel : "下载更新包" }}
                      </button>
                      <button
                        v-if="updateDownloaded"
                        class="secondary-button"
                        @click="openDownloadedUpdate"
                      >
                        <AppIcon name="external" :size="15" />
                        打开更新包
                      </button>
                    </div>
                  </div>
                  <div
                    v-if="updateDownloadBusy"
                    class="update-progress"
                    role="status"
                    aria-live="polite"
                  >
                    <div class="update-progress-head">
                      <strong>{{ updateProgressLabel }}</strong>
                      <span v-if="updateProgressPercent !== null">
                        {{ updateProgressPercent }}%
                      </span>
                    </div>
                    <div
                      class="update-progress-track"
                      role="progressbar"
                      :aria-valuemin="0"
                      :aria-valuemax="100"
                      :aria-valuenow="updateProgressPercent ?? undefined"
                      :aria-valuetext="updateProgressLabel"
                    >
                      <span
                        :class="{ indeterminate: updateProgressPercent === null }"
                        :style="updateProgressPercent === null ? undefined : { width: `${updateProgressPercent}%` }"
                      ></span>
                    </div>
                    <div class="update-progress-meta">
                      <span>
                        {{ formatBytes(updateProgress?.downloaded ?? 0) }}
                        <template v-if="(updateProgress?.total ?? 0) > 0">
                          / {{ formatBytes(updateProgress?.total ?? 0) }}
                        </template>
                      </span>
                      <span>{{ updateProgress?.phase === "verifying" ? "必要时仍需数秒" : "下载完成后自动校验" }}</span>
                    </div>
                  </div>
                  <p v-if="updateDownloaded" class="update-downloaded">
                    <strong>已校验：</strong>
                    <code>{{ updateDownloaded.path }}</code>
                  </p>
                </div>
              </section>

              <section class="settings-card settings-about">
                <span class="eyebrow">ABOUT</span>
                <h2>{{ state?.settings.displayName }}</h2>
                <p>本地 DuckDB + SQL + Quarto 分析工作台。数据与报告默认不会上传到外部服务。</p>
                <code class="settings-about-meta">
                  <span>
                    duckdb_report {{ state?.settings.version }}
                    <template v-if="state?.settings.build">
                      · build {{ state.settings.build }}
                    </template>
                  </span>
                  <span>Go + Vue 3 + Wails</span>
                </code>
              </section>
            </div>

          </div>
        </section>

        <section v-if="logsVisible" class="log-drawer">
          <div class="log-head">
            <div>
              <span class="terminal-glyph">&gt;_</span>
              <strong>运行日志</strong>
              <span>{{ logs.length }} events</span>
            </div>
            <div>
              <button class="text-button" @click="logs = []">清空</button>
              <button class="text-button" @click="logsOpen = false">收起</button>
            </div>
          </div>
          <div class="log-lines">
            <div v-for="(entry, index) in logs" :key="index" class="log-line" :class="entry.level">
              <span>{{ entry.time }}</span>
              <p>{{ entry.text }}</p>
            </div>
            <div v-if="logs.length === 0" class="log-placeholder">运行 SQL 或生成报告后，日志会出现在这里。</div>
          </div>
        </section>
      </main>

      <button
        v-if="!inspectorOpen"
        type="button"
        class="inspector-restore-tab"
        title="展开工作区检查器"
        aria-label="展开工作区检查器"
        @click="inspectorOpen = true"
      >
        <AppIcon name="panel-right" :size="15" />
        <span>检查器</span>
      </button>

      <button
        v-if="inspectorOpen"
        type="button"
        class="inspector-scrim"
        tabindex="-1"
        aria-label="关闭右侧检查器"
        @click="inspectorOpen = false"
      ></button>

      <aside v-if="inspectorOpen" class="inspector">
        <div class="inspector-head">
          <div>
            <span class="eyebrow">INSPECTOR</span>
            <h2>工作区状态</h2>
          </div>
          <button
            class="icon-button compact"
            title="收起右侧检查器"
            aria-label="收起右侧检查器"
            @click="inspectorOpen = false"
          >
            <AppIcon name="chevron" :size="15" />
          </button>
        </div>

        <section class="inspector-section">
          <span class="inspector-label">环境</span>
          <div class="env-item">
            <span class="env-dot ready"></span>
            <div>
              <strong>DuckDB</strong>
              <small>{{ state?.environment.duckdbVersion }}</small>
            </div>
          </div>
          <div class="env-item">
            <span class="env-dot" :class="{ ready: state?.environment.quartoPath }"></span>
            <div>
              <strong>Quarto</strong>
              <small>{{ state?.environment.quartoVersion || "未安装" }}</small>
            </div>
          </div>
          <div class="env-item">
            <span class="env-dot" :class="{ ready: state?.environment.pdfAvailable }"></span>
            <div>
              <strong>PDF / Typst</strong>
              <small>{{ state?.environment.pdfAvailable ? "可用" : "不可用" }}</small>
            </div>
          </div>
          <div class="env-item">
            <span class="env-dot" :class="{ ready: state?.environment.rPath }"></span>
            <div>
              <strong>R / Rscript</strong>
              <small>{{ state?.environment.rVersion || "未安装（不影响 Go 数据注入）" }}</small>
            </div>
          </div>
          <div class="env-item">
            <span class="env-dot" :class="{ ready: state?.environment.pythonPath }"></span>
            <div>
              <strong>Python</strong>
              <small>{{ state?.environment.pythonVersion || "未安装" }}{{ state?.environment.jupyterAvailable ? " · Jupyter 可用" : "" }}</small>
            </div>
          </div>
        </section>

        <section class="inspector-section">
          <div class="inspector-section-title">
            <span class="inspector-label">最近产物</span>
            <button class="text-button" @click="refreshState()">刷新</button>
          </div>
          <button
            v-for="run in runs.slice(0, 5)"
            :key="run.id"
            class="run-item"
            @click="openRun(run)"
          >
            <AppIcon name="report" :size="15" />
            <span>
              <strong>{{ run.name }}</strong>
              <small>{{ formatTime(run.modifiedAt) }} · {{ run.pdfPath ? "HTML + PDF" : "HTML" }}</small>
            </span>
          </button>
          <div v-if="runs.length === 0" class="sidebar-empty">尚无报告产物</div>
        </section>

        <section class="inspector-section shortcut-card">
          <div class="inspector-section-title">
            <span class="inspector-label">快捷操作</span>
            <span class="shortcut-hint">按分析流程开始</span>
          </div>
          <ol class="workflow-shortcuts">
            <li v-for="step in analysisFlowSteps" :key="step.view">
              <button
                type="button"
                class="workflow-shortcut"
                :class="{ active: activeView === step.view }"
                :aria-current="activeView === step.view ? 'page' : undefined"
                @click="activateWorkflowShortcut(step.view)"
              >
                <span class="workflow-shortcut-number">{{ step.number }}</span>
                <span class="workflow-shortcut-copy">
                  <strong>{{ step.title }}</strong>
                  <small>{{ step.description }}</small>
                </span>
                <AppIcon name="chevron" :size="13" />
              </button>
            </li>
          </ol>
        </section>
      </aside>
    </div>

    <div v-if="toast" class="toast" :class="toast.kind">{{ toast.text }}</div>

    <div v-if="clearDataOpen" class="modal-backdrop" @click.self="clearDataOpen = false">
      <div class="modal-card destructive-modal">
        <div class="modal-head">
          <div class="modal-icon danger"><AppIcon name="trash" :size="22" /></div>
          <div>
            <span class="eyebrow">CLEAR WORKSPACE</span>
            <h2>清空工作库？</h2>
          </div>
        </div>
        <p class="settings-description">
          此操作会清空当前工作库中的用户表、视图和外部 DuckDB 连接。SQL、QMD 和已生成的报告文件都会保留。
        </p>
        <ul class="destructive-list">
          <li>SQL、QMD 文件和已生成的报告不会删除。</li>
          <li>重新运行 SQL 或导入数据后，可以再次建立所需结果表。</li>
          <li>外部 CSV/Excel/DuckDB 原文件不会删除。</li>
          <li>工作库中的分析中间表和结果表会被删除。</li>
        </ul>
        <div class="modal-actions">
          <button class="ghost-button" @click="clearDataOpen = false">取消</button>
          <button class="danger-button" :disabled="sourceBusy" @click="clearWorkspaceData">
            {{ sourceBusy ? "正在清理…" : "确认清空工作库" }}
          </button>
        </div>
      </div>
    </div>

    <div v-if="presetEditorOpen && presetDraft" class="modal-backdrop" @click.self="presetEditorOpen = false">
      <form class="modal-card preset-editor-card" @submit.prevent="savePreset(false)">
        <div class="modal-head">
          <div class="modal-icon"><AppIcon :name="presetIcon(presetDraft.type)" :size="22" /></div>
          <div>
            <span class="eyebrow">{{ presetIsNew ? "NEW PRESET" : "EDIT PRESET" }}</span>
            <h2>{{ presetIsNew ? "新建组合参数" : "查看与编辑 Preset" }}</h2>
          </div>
        </div>

        <div class="preset-editor-grid">
          <label class="form-field">
            <span>类型</span>
            <select v-model="presetDraft.type" @change="changePresetType">
              <option v-for="option in presetTypeOptions" :key="option.value" :value="option.value">
                {{ option.label }}
              </option>
            </select>
          </label>
          <label class="form-field">
            <span>Preset ID</span>
            <input v-model="presetDraft.id" required />
          </label>
        </div>
        <label class="form-field">
          <span>名称</span>
          <input v-model="presetDraft.name" required />
        </label>
        <label class="form-field">
          <span>说明</span>
          <input v-model="presetDraft.description" placeholder="说明这套参数解决什么问题" />
        </label>

        <div v-if="presetDraft.type === 'sqlset'" class="preset-sql-source">
          <div class="preset-sql-mode">
            <span class="inspector-label">SQL 来源</span>
            <div class="segmented-control">
              <button
                type="button"
                :class="{ active: (presetDraft.params.mode || 'file') === 'file' }"
                @click="setPresetSQLMode('file')"
              >
                文件模式
              </button>
              <button
                type="button"
                :class="{ active: presetDraft.params.mode === 'inline' }"
                @click="setPresetSQLMode('inline')"
              >
                Inline 模式
              </button>
            </div>
          </div>

          <div v-if="(presetDraft.params.mode || 'file') === 'file'" class="sql-file-picker">
            <div>
              <span>SQL 文件</span>
              <code>{{ presetDraft.params.file || "尚未选择 .sql 文件" }}</code>
            </div>
            <button type="button" class="ghost-button" @click="pickPresetSQLFile">
              <AppIcon name="file" :size="14" /> 选择 SQL 文件
            </button>
          </div>
          <label v-else class="form-field">
            <span>完整 SQL 查询</span>
            <textarea
              v-model="presetDraft.params.inline_sql"
              class="inline-sql-editor"
              spellcheck="false"
              placeholder="CREATE OR REPLACE TABLE ...;&#10;&#10;SELECT ..."
            ></textarea>
          </label>
          <p class="preset-sql-note">
            文件模式适合版本管理；Inline 模式会把完整 SQL 保存在 Preset 中。两种模式都支持
            <code v-pre>{{变量}}</code>、多条语句和 <code>.read</code>。
          </p>
        </div>

        <div v-if="presetDraft.type === 'output'" class="preset-output-source">
          <div class="preset-output-grid">
            <label class="form-field">
              <span>发布包文件名</span>
              <input
                v-model="presetDraft.params.filename"
                placeholder="report-package"
              />
            </label>
            <label class="form-field">
              <span>工作区内输出目录</span>
              <input
                v-model="presetDraft.params.directory"
                placeholder="exports"
              />
            </label>
          </div>
          <div class="preset-output-options">
            <label>
              <span>报告成果</span>
              <select v-model="presetDraft.params.include_report">
                <option value="true">包含 HTML / PDF</option>
                <option value="false">不包含</option>
              </select>
            </label>
            <label>
              <span>数据库快照</span>
              <select v-model="presetDraft.params.include_database">
                <option value="true">包含 analysis.duckdb</option>
                <option value="false">不包含</option>
              </select>
            </label>
            <label>
              <span>报告源文件</span>
              <select v-model="presetDraft.params.include_source">
                <option value="true">包含 QMD 与 assets</option>
                <option value="false">不包含</option>
              </select>
            </label>
          </div>
          <p class="preset-sql-note">
            导出节点必须放在报告渲染节点之后。数据库来自该次报告的
            <code>analysis.duckdb</code> 快照，不打包正在使用的工作库文件。
          </p>
        </div>

        <div class="preset-param-editor">
          <div class="inspector-section-title">
            <span class="inspector-label">参数</span>
            <button type="button" class="text-button" @click="addPresetParam">
              <AppIcon name="plus" :size="13" /> 添加参数
            </button>
          </div>
          <div class="preset-param-head">
            <span>KEY</span><span>VALUE</span><span></span>
          </div>
          <div v-for="(row, index) in presetParamRows" :key="index" class="preset-param-row">
            <input v-model="row.key" placeholder="例如 file" />
            <input v-model="row.value" placeholder="参数值或 {{variable}}" />
            <button type="button" class="mini-icon danger" title="删除参数" @click="removePresetParam(index)">
              <AppIcon name="trash" :size="13" />
            </button>
          </div>
          <div v-if="presetParamRows.length === 0" class="sidebar-empty">还没有参数</div>
        </div>

        <p class="modal-note">
          数据源 Preset 的参数通常为 <code>kind/path/table/sheet</code>；SQL Preset 常用
          <code>file/query_file/limit</code>；报告 Preset 常用
          <code>template/format/query</code>，其中 <code>query</code> 输出到
          <code v-pre>{{table}}</code>，<code>query_xxx</code> 输出到
          <code v-pre>{{table_xxx}}</code>；输出 Preset 可配置 ZIP 文件名、目录和打包内容。
        </p>
        <div class="modal-actions spread">
          <button
            v-if="!presetIsNew"
            type="button"
            class="text-button danger-text"
            @click="deletePreset"
          >
            删除 Preset
          </button>
          <span v-else></span>
          <div class="modal-action-group">
            <button type="button" class="ghost-button" @click="presetEditorOpen = false">取消</button>
            <button type="button" class="ghost-button" @click="savePreset(false)">仅保存</button>
            <button type="button" class="primary-button" @click="savePreset(true)">保存并加入步骤</button>
          </div>
        </div>
      </form>
    </div>

    <div v-if="importOpen" class="modal-backdrop" @click.self="importOpen = false">
      <form class="modal-card" @submit.prevent="confirmImport">
        <div class="modal-head">
          <div class="modal-icon"><AppIcon name="database" :size="22" /></div>
          <div>
            <span class="eyebrow">IMPORT DATA</span>
            <h2>导入数据或连接数据库</h2>
          </div>
        </div>
        <div class="modal-file">
          <AppIcon name="file" :size="18" />
          <div>
            <strong>{{ baseName(importPath) }}</strong>
            <small>{{ importPath }}</small>
          </div>
          <span class="kind-chip">{{ importKind }}</span>
        </div>
        <div class="format-chips">
          <span>CSV</span><span>Excel</span><span>JSON</span><span>Parquet</span><span>DuckDB</span>
        </div>
        <label class="form-field">
          <span>{{ importKind === "duckdb" || importKind === "db" ? "连接别名" : "目标表名" }}</span>
          <input v-model="importTable" required autofocus />
        </label>
        <label v-if="importSheets.length" class="form-field">
          <span>Excel Sheet</span>
          <select v-model="importSheet">
            <option v-for="sheet in importSheets" :key="sheet" :value="sheet">{{ sheet }}</option>
          </select>
        </label>
        <p class="modal-note">
          CSV、JSON、Parquet 和 Excel 会复制/转换为 DuckDB 工作库中的表；DuckDB 文件以外部
          catalog 附加，并保留原文件路径。这里的“分析资产”仅指可查询的数据连接。
        </p>
        <div class="modal-actions">
          <button type="button" class="ghost-button" @click="importOpen = false">取消</button>
          <button type="submit" class="primary-button" :disabled="importBusy">
            {{ importBusy ? "正在导入…" : "导入数据" }}
          </button>
        </div>
      </form>
    </div>

  </div>
</template>
