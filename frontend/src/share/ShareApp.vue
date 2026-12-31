<script setup lang="ts">
import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  watch,
} from "vue";
import {
  downloadExportTicket,
  type ExportTicketResponse,
} from "./exportDownload";
import ExportLayoutControls from "./ExportLayoutControls.vue";
import ColumnFilterPopover from "./ColumnFilterPopover.vue";
import ShareDisplaySettingsPanel from "./ShareDisplaySettingsPanel.vue";
import {
  defaultFilterOperator,
  filterOperators,
  isCompleteFilter,
  type FilterRow,
} from "./filters";
import { printLayout } from "./printLayout";
import SharedQueryTable from "./SharedQueryTable.vue";
import { printTable } from "./tablePrint";
import {
  createShareDisplaySettings,
  customDisplaySettingCount,
  detectCellHighlight,
  formatSummaryValue,
  isCellHighlightEnabled,
  printableSummaryRow,
  summaryDisplayUnit,
  type ShareDisplaySettings,
} from "./displaySettings";
import {
  PasswordError,
  SHARE_OFFLINE_MESSAGE,
  SessionError,
  isConnectionError,
  requestShareJSON as requestJSON,
  shareFetch,
} from "./http";

interface ShareColumn {
  name: string;
  type: string;
  nullable: boolean;
}

interface ShareDataset {
  id: string;
  label: string;
  columns: ShareColumn[];
}

interface ShareQueryParameter {
  key: string;
  label: string;
  type: "text" | "textarea" | "number" | "date" | "select";
  required: boolean;
  defaultValue: string;
  placeholder: string;
  options?: string[];
}

interface ShareQuery {
  id: string;
  name: string;
  description: string;
  parameters: ShareQueryParameter[];
  maxRows: number;
}

interface ShareMeta {
  name: string;
  reportFile: string;
  dataUpdatedAt: string;
  datasets: ShareDataset[];
  queries: ShareQuery[];
}

interface QueryPageResult {
  queryId: string;
  resultId: string;
  columns: string[];
  columnMetadata: ShareColumn[];
  rows: unknown[][];
  summary: ColumnSummary[];
  total: number;
  page: number;
  pageSize: number;
  rowCount: number;
  truncated: boolean;
  elapsedMs: number;
  parameters: string[];
}

interface QueryResult {
  datasetId: string;
  columns: ShareColumn[];
  rows: unknown[][];
  summary: ColumnSummary[];
  total: number;
  page: number;
  pageSize: number;
  elapsedMs: number;
}

interface ColumnSummary {
  column: string;
  sum: unknown;
  avg: unknown;
  min: unknown;
  max: unknown;
  count: number;
  numericCount: number;
}

interface VisibleColumn {
  column: ShareColumn;
  index: number;
}

interface SummaryCell {
  label: string;
  kind: string;
  value: string;
  count: string;
  title: string;
}

interface DatasetViewState {
  visibleColumns: Set<string>;
  frozenColumnCount: number;
  displaySettings: ShareDisplaySettings;
  columnWidths: Record<string, number>;
  search: string;
  sortColumn: string;
  sortDirection: "" | "asc" | "desc";
  filters: FilterRow[];
  page: number;
  pageSize: number;
}

const DEFAULT_COLUMN_WIDTH = 160;
const MIN_COLUMN_WIDTH = 72;
const MAX_COLUMN_WIDTH = 1600;
const AUTO_FIT_MAX_COLUMN_WIDTH = 640;
const KEYBOARD_COLUMN_WIDTH_STEP = 16;
const RATE_COLUMN_PATTERN = /(?:率|比例|占比|百分比|rate|ratio|percent)/i;
const AVERAGE_COLUMN_PATTERN = /(?:平均|均值|avg|average)/i;
const IDENTIFIER_COLUMN_PATTERN = /(?:^id$|编号|序号|代码|行号|标识)/i;
const shareId = decodeURIComponent(
  window.location.pathname.match(/^\/s\/([^/]+)/)?.[1] ?? "",
);
const phase = ref<"loading" | "password" | "ready" | "auth-error">("loading");
const bootError = ref("");
const connectionLost = ref(false);
const reconnecting = ref(false);
const reconnectMessage = ref(SHARE_OFFLINE_MESSAGE);
const reconnectToken = ref(0);
const password = ref("");
const passwordError = ref("");
const passwordBusy = ref(false);
const passwordInput = ref<HTMLInputElement | null>(null);
const pendingToken = ref("");
const meta = ref<ShareMeta | null>(null);
const activeTab = ref<"report" | "data" | "query">("report");
const activeDatasetIndex = ref(0);
const activeQueryIndex = ref(0);
const queryResult = ref<QueryResult | null>(null);
const queryBusy = ref(false);
const queryError = ref("");
const queryPageValues = ref<Record<string, Record<string, string>>>({});
const queryPageResults = ref<Record<string, QueryPageResult | null>>({});
const queryPageBusy = ref<Record<string, boolean>>({});
const queryPageErrors = ref<Record<string, string>>({});
const search = ref("");
const sortColumn = ref("");
const sortDirection = ref<"" | "asc" | "desc">("");
const filters = ref<FilterRow[]>([]);
const filtersOpen = ref(false);
const headerFilterColumn = ref("");
const headerFilterAnchor = ref<{
  left: number;
  top: number;
  right: number;
  bottom: number;
} | null>(null);
const columnsOpen = ref(false);
const freezeOpen = ref(false);
const settingsOpen = ref(false);
const exportOpen = ref(false);
const exportBusy = ref<"" | "csv" | "xlsx" | "pdf">("");
const visibleColumnNames = ref<Set<string>>(new Set());
const frozenColumnCount = ref(0);
const columnWidths = ref<Record<string, number>>({});
const resizingColumn = ref<string | null>(null);
const tableElement = ref<HTMLTableElement | null>(null);
const tableFrameRef = ref<HTMLElement | null>(null);
const tableFrameWidth = ref(0);
const displaySettings = ref(createShareDisplaySettings());
const page = ref(1);
const pageSize = ref(50);
const iframeLoading = ref(true);
let querySequence = 0;
let searchTimer: number | undefined;
let reconnectTimer: number | undefined;
let nextFilterKey = 1;
let activeColumnResizeCleanup: (() => void) | null = null;
let measurementCanvas: HTMLCanvasElement | null = null;
const datasetViewStates = new Map<string, DatasetViewState>();

const activeDataset = computed<ShareDataset | null>(
  () => meta.value?.datasets[activeDatasetIndex.value] ?? null,
);
const activeQuery = computed<ShareQuery | null>(
  () => meta.value?.queries?.[activeQueryIndex.value] ?? null,
);
const queryPanels = computed(() =>
  (meta.value?.queries ?? []).map((query, index) => ({
    query,
    index,
    result: queryPageResults.value[query.id] ?? null,
    busy: queryPageBusy.value[query.id] ?? false,
    error: queryPageErrors.value[query.id] ?? "",
  })),
);
const totalPages = computed(() => {
  const total = queryResult.value?.total ?? 0;
  return Math.max(1, Math.ceil(total / pageSize.value));
});
const reportURL = computed(() => {
  const reportFile = meta.value?.reportFile ?? "";
  if (!reportFile.trim()) return "";
  return `/s/${encodeURIComponent(shareId)}/report/${encodeURIComponent(reportFile)}`;
});
const rangeStart = computed(() => {
  const result = queryResult.value;
  if (!result || result.total === 0) return 0;
  return (result.page - 1) * result.pageSize + 1;
});
const rangeEnd = computed(() => {
  const result = queryResult.value;
  if (!result || result.total === 0) return 0;
  return rangeStart.value + result.rows.length - 1;
});
const activeFilterCount = computed(
  () =>
    filters.value.filter(
      (filter) =>
        filter.column &&
        (filter.operator === "is_null" ||
          filter.operator === "not_null" ||
          filter.value.trim() !== ""),
    ).length,
);
const customSettingCount = computed(() =>
  customDisplaySettingCount(displaySettings.value),
);
const allColumns = computed<ShareColumn[]>(
  () => queryResult.value?.columns ?? activeDataset.value?.columns ?? [],
);
const visibleColumns = computed<VisibleColumn[]>(() =>
  allColumns.value
    .map((column, index) => ({ column, index }))
    .filter((item) => visibleColumnNames.value.has(item.column.name)),
);
const hiddenColumnCount = computed(() =>
  Math.max(0, allColumns.value.length - visibleColumns.value.length),
);
const maxFrozenColumns = computed(() =>
  Math.max(0, visibleColumns.value.length - 1),
);
const effectiveFrozenCount = computed(() =>
  Math.min(frozenColumnCount.value, maxFrozenColumns.value),
);
const renderedColumnWidths = computed<Record<string, number>>(() => {
  const columns = visibleColumns.value;
  if (columns.length === 0) return {};

  const explicitWidths = new Map<string, number>();
  let explicitTotal = 0;
  let baseTotal = 0;
  let autoColumnCount = 0;
  for (const item of columns) {
    const name = item.column.name;
    const width = columnWidth(name);
    baseTotal += width;
    if (Object.hasOwn(columnWidths.value, name)) {
      explicitWidths.set(name, width);
      explicitTotal += width;
    } else {
      autoColumnCount += 1;
    }
  }

  if (autoColumnCount === 0) {
    return Object.fromEntries(explicitWidths);
  }

  const targetWidth = Math.max(tableFrameWidth.value, baseTotal);
  const autoSpace = Math.max(
    MIN_COLUMN_WIDTH * autoColumnCount,
    targetWidth - explicitTotal,
  );
  const baseAutoWidth = Math.floor(autoSpace / autoColumnCount);
  let remainder = autoSpace - baseAutoWidth * autoColumnCount;
  const widths = new Map(explicitWidths);
  for (const item of columns) {
    const name = item.column.name;
    if (widths.has(name)) continue;
    widths.set(name, baseAutoWidth + (remainder > 0 ? 1 : 0));
    if (remainder > 0) remainder -= 1;
  }
  return Object.fromEntries(
    columns.map((item) => [
      item.column.name,
      widths.get(item.column.name) ?? columnWidth(item.column.name),
    ]),
  );
});
const tableWidth = computed(
  () =>
    `${Math.max(
      visibleColumns.value.length === 0
        ? Math.max(180, tableFrameWidth.value)
        : 1,
      Math.ceil(
        visibleColumns.value.reduce(
          (total, item) =>
            total + renderedColumnWidth(item.column.name),
          0,
        ),
      ),
    )}px`,
);
const summaryByColumn = computed(
  () =>
    new Map(
      (queryResult.value?.summary ?? []).map((summary) => [
        summary.column,
        summary,
      ]),
    ),
);
const summaryCells = computed<SummaryCell[]>(() => {
  const result = queryResult.value;
  const label = `汇总 · ${(result?.total ?? 0).toLocaleString()} 条`;
  return visibleColumns.value.map((item, visibleIndex) => {
    const cellLabel = visibleIndex === 0 ? label : "";
    const summary = summaryByColumn.value.get(item.column.name);
    if (!summary) {
      return { label: cellLabel, kind: "", value: "", count: "", title: "" };
    }
    const nonNullCount = summary.count.toLocaleString();
    const isIdentifier = IDENTIFIER_COLUMN_PATTERN.test(item.column.name);
    const canSummarize =
      !isIdentifier &&
      (summary.numericCount > 0 || isAverageColumn(item.column.name));
    if (!canSummarize) {
      return {
        label: cellLabel,
        kind: "非空",
        value: nonNullCount,
        count: "",
        title: `${item.column.name} 非空 ${nonNullCount} 条`,
      };
    }
    const isAverage = isAverageColumn(item.column.name);
    const unit = summaryDisplayUnit(displaySettings.value.summaryUnit);
    const rawValue = isAverage ? summary.avg : summary.sum;
    const value = isAverage
      ? formatSummaryValue(rawValue, "raw")
      : formatSummaryValue(rawValue, unit.id);
    const kind = isAverage ? "均值" : unit.totalLabel;
    return {
      label: cellLabel,
      kind,
      value,
      count: `非空 ${nonNullCount}`,
      title: `${kind} ${value} · 最小 ${formatSummaryValue(summary.min, "raw")} · 最大 ${formatSummaryValue(summary.max, "raw")} · 非空 ${summary.count.toLocaleString()} 条`,
    };
  });
});

function cloneDisplaySettings(
  settings: ShareDisplaySettings,
): ShareDisplaySettings {
  return {
    summaryUnit: settings.summaryUnit,
    highlight: { ...settings.highlight },
    exportSummaryRow: settings.exportSummaryRow,
  };
}

function closeTableToolbarMenus() {
  columnsOpen.value = false;
  freezeOpen.value = false;
  settingsOpen.value = false;
  exportOpen.value = false;
  filtersOpen.value = false;
  headerFilterColumn.value = "";
  headerFilterAnchor.value = null;
}

function saveDatasetViewState() {
  const dataset = activeDataset.value;
  if (!dataset) return;
  datasetViewStates.set(dataset.id, {
    visibleColumns: new Set(visibleColumnNames.value),
    frozenColumnCount: frozenColumnCount.value,
    displaySettings: cloneDisplaySettings(displaySettings.value),
    columnWidths: { ...columnWidths.value },
    search: search.value,
    sortColumn: sortColumn.value,
    sortDirection: sortDirection.value,
    filters: filters.value.map((filter) => ({ ...filter })),
    page: page.value,
    pageSize: pageSize.value,
  });
}

function resetTablePresentation(dataset?: ShareDataset | null) {
  visibleColumnNames.value = new Set(
    (dataset?.columns ?? []).map((column) => column.name),
  );
  frozenColumnCount.value = 0;
  displaySettings.value = createShareDisplaySettings();
  columnWidths.value = {};
  search.value = "";
  sortColumn.value = "";
  sortDirection.value = "";
  filters.value = [];
  page.value = 1;
  pageSize.value = 50;
  closeTableToolbarMenus();
}

function restoreTablePresentation(dataset?: ShareDataset | null) {
  const saved = dataset ? datasetViewStates.get(dataset.id) : undefined;
  if (!saved) {
    resetTablePresentation(dataset);
    return;
  }
  const columnNames = new Set(
    (dataset?.columns ?? []).map((column) => column.name),
  );
  visibleColumnNames.value = new Set(
    [...saved.visibleColumns].filter((name) => columnNames.has(name)),
  );
  frozenColumnCount.value = Math.min(
    saved.frozenColumnCount,
    Math.max(0, visibleColumnNames.value.size - 1),
  );
  displaySettings.value = cloneDisplaySettings(saved.displaySettings);
  columnWidths.value = Object.fromEntries(
    Object.entries(saved.columnWidths).filter(([name]) =>
      columnNames.has(name),
    ),
  );
  search.value = saved.search;
  sortColumn.value = columnNames.has(saved.sortColumn)
    ? saved.sortColumn
    : "";
  sortDirection.value = sortColumn.value ? saved.sortDirection : "";
  filters.value = saved.filters
    .filter((filter) => columnNames.has(filter.column))
    .map((filter) => ({ ...filter }));
  nextFilterKey = Math.max(
    nextFilterKey,
    ...filters.value.map((filter) => filter.key + 1),
    1,
  );
  page.value = saved.page;
  pageSize.value = saved.pageSize;
  closeTableToolbarMenus();
}

function toggleColumnsMenu() {
  columnsOpen.value = !columnsOpen.value;
  if (columnsOpen.value) {
    freezeOpen.value = false;
    settingsOpen.value = false;
    exportOpen.value = false;
  }
}

function toggleFreezeMenu() {
  freezeOpen.value = !freezeOpen.value;
  if (freezeOpen.value) {
    columnsOpen.value = false;
    settingsOpen.value = false;
    exportOpen.value = false;
  }
}

function toggleExportMenu() {
  exportOpen.value = !exportOpen.value;
  if (exportOpen.value) {
    columnsOpen.value = false;
    freezeOpen.value = false;
    settingsOpen.value = false;
  }
}

function closeToolbarMenus(event: PointerEvent) {
  const target = event.target;
  if (target instanceof Element && target.closest(".toolbar-menu")) return;
  columnsOpen.value = false;
  freezeOpen.value = false;
  settingsOpen.value = false;
  exportOpen.value = false;
}

function toggleSettingsMenu() {
  settingsOpen.value = !settingsOpen.value;
  if (settingsOpen.value) {
    columnsOpen.value = false;
    freezeOpen.value = false;
    exportOpen.value = false;
  }
}

function toggleColumn(name: string) {
  const next = new Set(visibleColumnNames.value);
  if (next.has(name)) {
    next.delete(name);
  } else {
    next.add(name);
  }
  visibleColumnNames.value = next;
  frozenColumnCount.value = Math.min(
    frozenColumnCount.value,
    Math.max(0, next.size - 1),
  );
}

function showAllColumns() {
  visibleColumnNames.value = new Set(
    allColumns.value.map((column) => column.name),
  );
  frozenColumnCount.value = Math.min(
    frozenColumnCount.value,
    maxFrozenColumns.value,
  );
}

function clearAllColumns() {
  visibleColumnNames.value = new Set();
  frozenColumnCount.value = 0;
}

function invertColumns() {
  visibleColumnNames.value = new Set(
    allColumns.value
      .filter((column) => !visibleColumnNames.value.has(column.name))
      .map((column) => column.name),
  );
  frozenColumnCount.value = Math.min(
    frozenColumnCount.value,
    maxFrozenColumns.value,
  );
}

function freezeThrough(visibleIndex: number) {
  frozenColumnCount.value = Math.min(
    visibleIndex + 1,
    maxFrozenColumns.value,
  );
}

function clearFrozenColumns() {
  frozenColumnCount.value = 0;
}

function isFrozenColumn(visibleIndex: number): boolean {
  return visibleIndex < effectiveFrozenCount.value;
}

function isFrozenEdge(visibleIndex: number): boolean {
  return (
    effectiveFrozenCount.value > 0 &&
    visibleIndex === effectiveFrozenCount.value - 1
  );
}

function columnWidth(columnName: string): number {
  return Object.hasOwn(columnWidths.value, columnName)
    ? (columnWidths.value[columnName] ?? DEFAULT_COLUMN_WIDTH)
    : DEFAULT_COLUMN_WIDTH;
}

function renderedColumnWidth(columnName: string): number {
  return (
    renderedColumnWidths.value[columnName] ?? columnWidth(columnName)
  );
}

function persistColumnWidths(next: Record<string, number>) {
  columnWidths.value = next;
}

function setColumnWidth(columnName: string, width: number) {
  const clampedWidth = Math.max(
    MIN_COLUMN_WIDTH,
    Math.min(MAX_COLUMN_WIDTH, Math.round(width)),
  );
  persistColumnWidths({
    ...columnWidths.value,
    [columnName]: clampedWidth,
  });
}

function resetColumnWidth(columnName: string) {
  const next = { ...columnWidths.value };
  delete next[columnName];
  persistColumnWidths(next);
}

function frozenColumnOffset(visibleIndex: number): number {
  return visibleColumns.value
    .slice(0, visibleIndex)
    .reduce(
      (total, item) => total + renderedColumnWidth(item.column.name),
      0,
    );
}

function columnCellStyle(visibleIndex: number): Record<string, string> | undefined {
  if (!isFrozenColumn(visibleIndex)) return undefined;
  return { left: `${frozenColumnOffset(visibleIndex)}px` };
}

function measureTextWidth(element: HTMLElement, text: string): number {
  if (!text) return 0;
  if (!measurementCanvas) measurementCanvas = document.createElement("canvas");
  const context = measurementCanvas.getContext("2d");
  if (!context) return 0;
  const style = window.getComputedStyle(element);
  context.font = [
    style.fontStyle,
    style.fontWeight,
    style.fontSize,
    style.fontFamily,
  ].join(" ");
  return context.measureText(text).width;
}

function normalizedRenderedText(text: string): string {
  return text.replace(/\s+/g, " ").trim();
}

function autoFitColumn(columnName: string) {
  const table = tableElement.value;
  const visibleIndex = visibleColumns.value.findIndex(
    (item) => item.column.name === columnName,
  );
  if (!table || visibleIndex < 0) return;

  let targetWidth = MIN_COLUMN_WIDTH;
  const header = table.tHead?.rows[0]?.cells[visibleIndex];
  const sortButton = header?.querySelector<HTMLElement>(".column-sort");
  const headerLabel = sortButton?.querySelector<HTMLElement>("strong");
  if (sortButton && headerLabel) {
    const sortStyle = window.getComputedStyle(sortButton);
    const horizontalPadding =
      (Number.parseFloat(sortStyle.paddingLeft) || 0) +
      (Number.parseFloat(sortStyle.paddingRight) || 0);
    targetWidth = Math.max(
      targetWidth,
      Math.ceil(
        measureTextWidth(
          headerLabel,
          normalizedRenderedText(headerLabel.textContent ?? ""),
        ) +
          horizontalPadding +
          30,
      ),
    );
  }

  const body = table.tBodies[0];
  if (body) {
    for (const row of Array.from(body.rows)) {
      const cell = row.cells[visibleIndex];
      if (!cell || cell.colSpan > 1) continue;
      const style = window.getComputedStyle(cell);
      const horizontalPadding =
        (Number.parseFloat(style.paddingLeft) || 0) +
        (Number.parseFloat(style.paddingRight) || 0);
      targetWidth = Math.max(
        targetWidth,
        Math.ceil(
          measureTextWidth(
            cell,
            normalizedRenderedText(cell.textContent ?? ""),
          ) +
            horizontalPadding +
            2,
        ),
      );
    }
  }

  setColumnWidth(
    columnName,
    Math.min(AUTO_FIT_MAX_COLUMN_WIDTH, targetWidth),
  );
}

function adjustColumnWidthByKeyboard(
  event: KeyboardEvent,
  columnName: string,
) {
  if (event.key === "Home") {
    event.preventDefault();
    event.stopPropagation();
    resetColumnWidth(columnName);
    return;
  }
  if (event.key === "End") {
    event.preventDefault();
    event.stopPropagation();
    autoFitColumn(columnName);
    return;
  }
  if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;

  event.preventDefault();
  event.stopPropagation();
  const direction = event.key === "ArrowRight" ? 1 : -1;
  const multiplier = event.shiftKey ? 4 : 1;
  setColumnWidth(
    columnName,
    renderedColumnWidth(columnName) +
      direction * KEYBOARD_COLUMN_WIDTH_STEP * multiplier,
  );
}

function startColumnResize(event: PointerEvent, columnName: string) {
  if (event.button !== 0) return;
  event.preventDefault();
  event.stopPropagation();
  activeColumnResizeCleanup?.();

  const startX = event.clientX;
  const startWidth = renderedColumnWidth(columnName);
  resizingColumn.value = columnName;
  document.body.classList.add("share-column-resizing");

  const move = (moveEvent: PointerEvent) => {
    const multiplier = moveEvent.shiftKey ? 2 : 1;
    setColumnWidth(
      columnName,
      startWidth + (moveEvent.clientX - startX) * multiplier,
    );
  };

  const finish = () => {
    document.body.classList.remove("share-column-resizing");
    window.removeEventListener("pointermove", move);
    window.removeEventListener("pointerup", finish);
    window.removeEventListener("pointercancel", finish);
    window.removeEventListener("blur", finish);
    resizingColumn.value = null;
    activeColumnResizeCleanup = null;
  };

  activeColumnResizeCleanup = finish;
  window.addEventListener("pointermove", move);
  window.addEventListener("pointerup", finish);
  window.addEventListener("pointercancel", finish);
  window.addEventListener("blur", finish);
}

async function exchangeToken(token: string, sharePassword = "") {
  await requestJSON(`/api/v1/shares/${encodeURIComponent(shareId)}/session`, {
    method: "POST",
    body: JSON.stringify({ token, password: sharePassword }),
  });
  const remaining = new URLSearchParams(window.location.hash.replace(/^#/, ""));
  remaining.delete("t");
  remaining.delete("token");
  const hash = remaining.toString();
  window.history.replaceState(
    null,
    "",
    window.location.pathname + window.location.search + (hash ? `#${hash}` : ""),
  );
}

function defaultQueryPageValues(query: ShareQuery): Record<string, string> {
  return Object.fromEntries(
    query.parameters.map((parameter) => [
      parameter.key,
      parameter.defaultValue ?? "",
    ]),
  );
}

function syncQueryPageState(nextMeta: ShareMeta, preserveCurrent: boolean) {
  const queryIds = new Set((nextMeta.queries ?? []).map((query) => query.id));
  if (!preserveCurrent) {
    queryPageValues.value = {};
    queryPageResults.value = {};
    queryPageErrors.value = {};
    queryPageBusy.value = {};
  } else {
    for (const id of Object.keys(queryPageValues.value)) {
      if (!queryIds.has(id)) delete queryPageValues.value[id];
    }
    for (const id of Object.keys(queryPageResults.value)) {
      if (!queryIds.has(id)) delete queryPageResults.value[id];
    }
    for (const id of Object.keys(queryPageErrors.value)) {
      if (!queryIds.has(id)) delete queryPageErrors.value[id];
    }
    for (const id of Object.keys(queryPageBusy.value)) {
      if (!queryIds.has(id)) delete queryPageBusy.value[id];
    }
  }
  for (const query of nextMeta.queries ?? []) {
    if (!queryPageValues.value[query.id]) {
      queryPageValues.value[query.id] = defaultQueryPageValues(query);
    }
    if (queryPageErrors.value[query.id] === undefined) {
      queryPageErrors.value[query.id] = "";
    }
    if (queryPageBusy.value[query.id] === undefined) {
      queryPageBusy.value[query.id] = false;
    }
  }
}

function applyMeta(nextMeta: ShareMeta, preserveCurrent: boolean) {
  const previousDatasetId =
    meta.value?.datasets[activeDatasetIndex.value]?.id ?? "";
  const previousQueryId =
    meta.value?.queries?.[activeQueryIndex.value]?.id ?? "";
  const previousTab = activeTab.value;
  if (preserveCurrent && activeDataset.value) {
    saveDatasetViewState();
  }
  if (!preserveCurrent) {
    datasetViewStates.clear();
  }
  meta.value = nextMeta;
  syncQueryPageState(nextMeta, preserveCurrent);

  const hash = new URLSearchParams(window.location.hash.replace(/^#/, ""));
  const requestedDataset = hash.get("dataset") ?? "";
  const requestedQuery = hash.get("query") ?? "";
  const requestedIndex = nextMeta.datasets.findIndex(
    (dataset) => dataset.id === requestedDataset,
  );
  const requestedQueryIndex = (nextMeta.queries ?? []).findIndex(
    (query) => query.id === requestedQuery,
  );
  const preservedDatasetIndex = previousDatasetId
    ? nextMeta.datasets.findIndex((dataset) => dataset.id === previousDatasetId)
    : -1;
  const preservedQueryIndex = previousQueryId
    ? (nextMeta.queries ?? []).findIndex((query) => query.id === previousQueryId)
    : -1;

  if (preserveCurrent) {
    if (previousTab === "report" && nextMeta.reportFile) {
      if (preservedDatasetIndex >= 0) {
        activeDatasetIndex.value = preservedDatasetIndex;
      }
      activeTab.value = "report";
      restoreTablePresentation(activeDataset.value);
      return;
    }
    if (previousTab === "data" && preservedDatasetIndex >= 0) {
      activeDatasetIndex.value = preservedDatasetIndex;
      activeTab.value = "data";
      restoreTablePresentation(activeDataset.value);
      return;
    }
    if (previousTab === "query" && preservedQueryIndex >= 0) {
      if (preservedDatasetIndex >= 0) {
        activeDatasetIndex.value = preservedDatasetIndex;
      }
      activeQueryIndex.value = preservedQueryIndex;
      activeTab.value = "query";
      restoreTablePresentation(activeDataset.value);
      return;
    }
  }

  if (requestedIndex >= 0) {
    activeDatasetIndex.value = requestedIndex;
    activeTab.value = "data";
  } else if (requestedQueryIndex >= 0) {
    activeQueryIndex.value = requestedQueryIndex;
    activeTab.value = "query";
    resetQueryPageInputs(nextMeta.queries[requestedQueryIndex]);
  } else if (nextMeta.reportFile) {
    activeDatasetIndex.value = 0;
    activeTab.value = "report";
  } else if (nextMeta.datasets.length) {
    activeDatasetIndex.value = 0;
    activeTab.value = "data";
  } else if ((nextMeta.queries ?? []).length) {
    activeQueryIndex.value = 0;
    activeTab.value = "query";
    resetQueryPageInputs(nextMeta.queries[0]);
  }
  restoreTablePresentation(activeDataset.value);
}

async function loadMeta() {
  const nextMeta = await requestJSON<ShareMeta>(
    `/api/v1/shares/${encodeURIComponent(shareId)}/meta`,
  );
  applyMeta(nextMeta, false);
}

function clearReconnectTimer() {
  if (reconnectTimer !== undefined) {
    window.clearTimeout(reconnectTimer);
    reconnectTimer = undefined;
  }
}

function scheduleReconnect() {
  if (reconnectTimer !== undefined || !connectionLost.value) return;
  reconnectTimer = window.setTimeout(() => {
    reconnectTimer = undefined;
    void retryConnection();
  }, 5_000);
}

function markConnectionLost(message = SHARE_OFFLINE_MESSAGE) {
  if (phase.value === "auth-error") return;
  connectionLost.value = true;
  reconnectMessage.value = message || SHARE_OFFLINE_MESSAGE;
  scheduleReconnect();
}

function markConnectionRestored() {
  clearReconnectTimer();
  connectionLost.value = false;
  reconnectMessage.value = SHARE_OFFLINE_MESSAGE;
  reconnectToken.value += 1;
}

async function retryConnection() {
  if (reconnecting.value) return;
  reconnecting.value = true;
  clearReconnectTimer();
  try {
    if (!meta.value) {
      await boot();
      return;
    }
    const previousDataUpdatedAt = meta.value.dataUpdatedAt;
    const nextMeta = await requestJSON<ShareMeta>(
      `/api/v1/shares/${encodeURIComponent(shareId)}/meta`,
    );
    applyMeta(nextMeta, true);
    if (previousDataUpdatedAt !== nextMeta.dataUpdatedAt) {
      for (const id of Object.keys(queryPageResults.value)) {
        queryPageResults.value[id] = null;
        queryPageErrors.value[id] = "";
      }
    }
    markConnectionRestored();
    if (activeTab.value === "data") {
      await runQuery();
    } else if (activeTab.value === "query") {
      const query = activeQuery.value;
      if (
        query &&
        (!queryPageResults.value[query.id] || queryPageErrors.value[query.id])
      ) {
        await runQueryPage(query);
      }
    }
  } catch (caught) {
    if (isConnectionError(caught)) {
      markConnectionLost(caught.message);
      return;
    }
    if (caught instanceof SessionError) {
      phase.value = "auth-error";
      bootError.value = caught.message;
      connectionLost.value = false;
    }
  } finally {
    reconnecting.value = false;
  }
}

async function enterShare() {
  await loadMeta();
  phase.value = "ready";
  if (activeTab.value === "data") await runQuery();
}

async function showPasswordPrompt(message = "") {
  passwordError.value = message;
  phase.value = "password";
  await nextTick();
  passwordInput.value?.focus();
  if (password.value) passwordInput.value?.select();
}

async function boot() {
  try {
    const hash = new URLSearchParams(window.location.hash.replace(/^#/, ""));
    const token = hash.get("t") ?? hash.get("token") ?? "";
    if (!shareId) throw new SessionError("分享地址不完整。");
    if (token) {
      try {
        await exchangeToken(token);
      } catch (caught) {
        if (caught instanceof PasswordError) {
          pendingToken.value = token;
          await showPasswordPrompt(
            caught.code === "invalid_password" ? caught.message : "",
          );
          return;
        }
        throw caught;
      }
    }
    await enterShare();
    markConnectionRestored();
  } catch (caught) {
    if (isConnectionError(caught)) {
      phase.value = "loading";
      markConnectionLost(caught.message);
      return;
    }
    phase.value = "auth-error";
    bootError.value =
      caught instanceof SessionError
        ? caught.message
        : caught instanceof Error
          ? caught.message
          : "无法打开分享。";
  }
}

async function unlockShare() {
  if (!pendingToken.value || passwordBusy.value) return;
  passwordBusy.value = true;
  passwordError.value = "";
  try {
    await exchangeToken(pendingToken.value, password.value);
    pendingToken.value = "";
    password.value = "";
    phase.value = "loading";
    await enterShare();
    markConnectionRestored();
  } catch (caught) {
    if (caught instanceof PasswordError) {
      await showPasswordPrompt(caught.message);
    } else if (isConnectionError(caught)) {
      markConnectionLost(caught.message);
    } else if (caught instanceof SessionError) {
      phase.value = "auth-error";
      bootError.value = caught.message;
    } else {
      passwordError.value =
        caught instanceof Error ? caught.message : "验证失败，请重试。";
      await nextTick();
      passwordInput.value?.focus();
    }
  } finally {
    passwordBusy.value = false;
  }
}

function currentFilterPayload() {
  return filters.value
    .filter(
      (filter) =>
        filter.column &&
        (filter.operator === "is_null" ||
          filter.operator === "not_null" ||
          filter.value.trim() !== ""),
    )
    .map((filter) => ({
      column: filter.column,
      operator: filter.operator,
      value: filter.value,
      connector: filter.logic,
    }));
}

function currentSortPayload() {
  return sortColumn.value && sortDirection.value
    ? [{ column: sortColumn.value, direction: sortDirection.value }]
    : [];
}

async function runQuery() {
  const dataset = activeDataset.value;
  if (!dataset) return;
  const sequence = ++querySequence;
  queryBusy.value = true;
  queryError.value = "";
  try {
    const result = await requestJSON<QueryResult>(
      `/api/v1/shares/${encodeURIComponent(shareId)}/datasets/${encodeURIComponent(dataset.id)}/query`,
      {
        method: "POST",
        body: JSON.stringify({
          page: page.value,
          pageSize: pageSize.value,
          search: search.value.trim(),
          sort: currentSortPayload(),
          filters: currentFilterPayload(),
        }),
      },
    );
    if (sequence !== querySequence) return;
    queryResult.value = result;
  } catch (caught) {
    if (sequence !== querySequence) return;
    if (isConnectionError(caught)) {
      queryError.value = "";
      markConnectionLost(caught.message);
      return;
    }
    if (caught instanceof SessionError) {
      phase.value = "auth-error";
      bootError.value = caught.message;
      return;
    }
    queryError.value = caught instanceof Error ? caught.message : "查询失败";
  } finally {
    if (sequence === querySequence) queryBusy.value = false;
  }
}

function resetQueryPageInputs(query: ShareQuery) {
  queryPageValues.value[query.id] = defaultQueryPageValues(query);
  queryPageResults.value[query.id] = null;
  queryPageErrors.value[query.id] = "";
  queryPageBusy.value[query.id] = false;
}

function openQuery(index: number) {
  const query = meta.value?.queries?.[index];
  if (!query) return;
  activeTab.value = "query";
  activeQueryIndex.value = index;
  if (!queryPageValues.value[query.id]) {
    queryPageValues.value[query.id] = defaultQueryPageValues(query);
  }
  setViewHash(`query=${encodeURIComponent(query.id)}`);
}

async function runQueryPage(query: ShareQuery | null = activeQuery.value) {
  if (!query || queryPageBusy.value[query.id]) return;
  if (!queryPageValues.value[query.id]) {
    queryPageValues.value[query.id] = defaultQueryPageValues(query);
  }
  queryPageBusy.value[query.id] = true;
  queryPageErrors.value[query.id] = "";
  try {
    queryPageResults.value[query.id] =
      await requestJSON<QueryPageResult>(
        `/api/v1/shares/${encodeURIComponent(shareId)}/queries/${encodeURIComponent(query.id)}/run`,
        {
          method: "POST",
          body: JSON.stringify({ params: queryPageValues.value[query.id] }),
        },
      );
  } catch (caught) {
    if (isConnectionError(caught)) {
      queryPageResults.value[query.id] = null;
      queryPageErrors.value[query.id] = "";
      markConnectionLost(caught.message);
      return;
    }
    if (caught instanceof SessionError) {
      phase.value = "auth-error";
      bootError.value = caught.message;
      return;
    }
    queryPageResults.value[query.id] = null;
    queryPageErrors.value[query.id] =
      caught instanceof Error ? caught.message : "查询失败，请稍后重试。";
  } finally {
    queryPageBusy.value[query.id] = false;
  }
}

function handleQuerySessionError(message: string) {
  phase.value = "auth-error";
  bootError.value = message;
}

function setViewHash(value: string) {
  window.history.replaceState(
    null,
    "",
    `${window.location.pathname}${window.location.search}${value ? `#${value}` : ""}`,
  );
}

function openReport() {
  if (searchTimer) window.clearTimeout(searchTimer);
  activeTab.value = "report";
  columnsOpen.value = false;
  freezeOpen.value = false;
  settingsOpen.value = false;
  exportOpen.value = false;
  setViewHash("report");
}

function openDataset(index: number) {
  const dataset = meta.value?.datasets[index];
  if (!dataset) return;
  const changed = index !== activeDatasetIndex.value;
  activeTab.value = "data";
  setViewHash(`dataset=${encodeURIComponent(dataset.id)}`);
  if (changed) {
    if (searchTimer) window.clearTimeout(searchTimer);
    saveDatasetViewState();
    activeDatasetIndex.value = index;
    restoreTablePresentation(dataset);
    queryResult.value = null;
  }
  if (!queryResult.value) void runQuery();
}

function scheduleSearch() {
  if (searchTimer) window.clearTimeout(searchTimer);
  searchTimer = window.setTimeout(() => {
    page.value = 1;
    void runQuery();
  }, 320);
}

function toggleSort(column: string) {
  if (sortColumn.value !== column) {
    sortColumn.value = column;
    sortDirection.value = "asc";
  } else if (sortDirection.value === "asc") {
    sortDirection.value = "desc";
  } else {
    sortColumn.value = "";
    sortDirection.value = "";
  }
  page.value = 1;
  void runQuery();
}

function addFilter() {
  const definition = activeDataset.value?.columns[0];
  filters.value.push({
    key: nextFilterKey++,
    column: definition?.name ?? "",
    operator: defaultFilterOperator(definition?.type ?? ""),
    value: "",
    logic: "and",
  });
}

function toggleFilters() {
  filtersOpen.value = !filtersOpen.value;
  headerFilterColumn.value = "";
  headerFilterAnchor.value = null;
  if (filtersOpen.value) {
    columnsOpen.value = false;
    freezeOpen.value = false;
    settingsOpen.value = false;
    exportOpen.value = false;
  }
  if (filtersOpen.value && filters.value.length === 0) addFilter();
}

function columnFilterCount(column: string): number {
  return filters.value.filter(
    (filter) => filter.column === column && isCompleteFilter(filter),
  ).length;
}

function openColumnFilter(event: MouseEvent, column: string) {
  const target = event.currentTarget;
  if (!(target instanceof HTMLElement)) return;
  const bounds = target.getBoundingClientRect();
  filtersOpen.value = false;
  columnsOpen.value = false;
  freezeOpen.value = false;
  settingsOpen.value = false;
  exportOpen.value = false;
  headerFilterColumn.value = column;
  headerFilterAnchor.value = {
    left: bounds.left,
    top: bounds.top,
    right: bounds.right,
    bottom: bounds.bottom,
  };
}

function closeColumnFilter() {
  headerFilterColumn.value = "";
  headerFilterAnchor.value = null;
}

function applyColumnFilters(next: FilterRow[]) {
  filters.value = next.map((filter) => ({
    ...filter,
    key: nextFilterKey++,
  }));
  closeColumnFilter();
  applyFilters();
}

function removeFilter(index: number) {
  filters.value.splice(index, 1);
  if (filters.value.length === 0) {
    filtersOpen.value = false;
    page.value = 1;
    void runQuery();
  }
}

function applyFilters() {
  page.value = 1;
  void runQuery();
}

function clearFilters() {
  filters.value = [];
  filtersOpen.value = false;
  page.value = 1;
  void runQuery();
}

function changePage(next: number) {
  const target = Math.min(totalPages.value, Math.max(1, next));
  if (target === page.value) return;
  page.value = target;
  void runQuery();
}

function changePageSize() {
  page.value = 1;
  void runQuery();
}

async function exportFiltered(format: "csv" | "xlsx" | "pdf") {
  const dataset = activeDataset.value;
  if (!dataset || exportBusy.value) return;
  exportBusy.value = format;
  exportOpen.value = false;
  queryError.value = "";
  try {
    const response = await shareFetch(
      `/api/v1/shares/${encodeURIComponent(shareId)}/datasets/${encodeURIComponent(dataset.id)}/export`,
      {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          format,
          delivery: "ticket",
          paperSize: format === "pdf" ? printLayout.paperSize : undefined,
          orientation:
            format === "pdf" ? printLayout.orientation : undefined,
          includeSummary:
            format !== "csv" && displaySettings.value.exportSummaryRow,
          summaryUnit:
            format !== "csv" && displaySettings.value.exportSummaryRow
              ? displaySettings.value.summaryUnit
              : undefined,
          search: search.value.trim(),
          sort: currentSortPayload(),
          filters: currentFilterPayload(),
          columns: visibleColumns.value.map((item) => item.column.name),
        }),
      },
    );
    if (response.status === 401) {
      let message = "分享会话已失效，请重新打开完整分享链接。";
      try {
        const body = (await response.json()) as { error?: string };
        if (body.error) message = body.error;
      } catch {
        // Keep the default session message.
      }
      throw new SessionError(message);
    }
    if (!response.ok) {
      let message = `导出失败（${response.status}）`;
      try {
        const body = (await response.json()) as { error?: string };
        if (body.error) message = body.error;
      } catch {
        // Keep the generic export error.
      }
      throw new Error(message);
    }
    const ticket = (await response.json()) as ExportTicketResponse;
    downloadExportTicket(ticket);
  } catch (caught) {
    if (isConnectionError(caught)) {
      markConnectionLost(caught.message);
    } else if (caught instanceof SessionError) {
      phase.value = "auth-error";
      bootError.value = caught.message;
    } else {
      queryError.value = caught instanceof Error ? caught.message : "导出失败";
    }
  } finally {
    exportBusy.value = "";
  }
}

function printVisibleTable() {
  const dataset = activeDataset.value;
  const result = queryResult.value;
  if (!dataset || !result) return;
  exportOpen.value = false;
  queryError.value = "";
  try {
    printTable({
      title:
        [meta.value?.name, dataset.label].filter(Boolean).join(" · ") ||
        "数据表",
      subtitle: `当前第 ${result.page} 页 · 本页 ${result.rows.length.toLocaleString()} 行 · 共 ${result.total.toLocaleString()} 行`,
      columns: visibleColumns.value.map((item) => item.column.name),
      rows: result.rows.map((row) =>
        visibleColumns.value.map((item) => formatCell(row[item.index])),
      ),
      summaryRow: displaySettings.value.exportSummaryRow
        ? printableSummaryRow(summaryCells.value)
        : undefined,
      layout: {
        paperSize: printLayout.paperSize,
        orientation: printLayout.orientation,
      },
    });
  } catch (caught) {
    queryError.value =
      caught instanceof Error ? caught.message : "无法打开打印预览";
  }
}

function sortMark(column: string): string {
  if (sortColumn.value !== column) return "↕";
  return sortDirection.value === "asc" ? "↑" : "↓";
}

function isAverageColumn(columnName: string): boolean {
  return (
    RATE_COLUMN_PATTERN.test(columnName) ||
    AVERAGE_COLUMN_PATTERN.test(columnName)
  );
}

function cellWarning(
  columnName: string,
  value: unknown,
): "percentageAbove100" | "negative" | null {
  return detectCellHighlight(columnName, value);
}

function cellWarningClass(columnName: string, value: unknown): string {
  const warning = cellWarning(columnName, value);
  if (
    warning === "percentageAbove100" &&
    isCellHighlightEnabled(displaySettings.value, warning)
  ) {
    return "warning-high";
  }
  if (
    warning === "negative" &&
    isCellHighlightEnabled(displaySettings.value, warning)
  ) {
    return "warning-negative";
  }
  return "";
}

function cellWarningTitle(columnName: string, value: unknown): string {
  const warning = cellWarning(columnName, value);
  if (warning === "percentageAbove100") {
    return `${columnName} 超过 100%：${formatCell(value)}`;
  }
  if (warning === "negative") {
    return `${columnName} 为负数：${formatCell(value)}`;
  }
  return "";
}

function cellTitle(columnName: string, value: unknown): string {
  return cellWarningTitle(columnName, value) || formatCell(value);
}

function formatCell(value: unknown): string {
  if (value === null || value === undefined) return "NULL";
  if (typeof value === "number") {
    return new Intl.NumberFormat("zh-CN", { maximumFractionDigits: 6 }).format(value);
  }
  if (typeof value === "boolean") return value ? "true" : "false";
  if (typeof value === "object") {
    try {
      return JSON.stringify(value);
    } catch {
      return String(value);
    }
  }
  return String(value);
}

watch(
  tableFrameRef,
  (frame, _previous, onCleanup) => {
    if (!frame) {
      tableFrameWidth.value = 0;
      return;
    }
    const updateWidth = (width?: number) => {
      tableFrameWidth.value = Math.max(
        0,
        Math.floor(width ?? frame.clientWidth),
      );
    };
    updateWidth();
    const observer =
      typeof ResizeObserver === "function"
        ? new ResizeObserver((entries) => {
            const entry = entries[0];
            if (entry) updateWidth(entry.contentRect.width);
          })
        : null;
    observer?.observe(frame);
    const updateFromViewport = () => updateWidth();
    if (!observer) window.addEventListener("resize", updateFromViewport);
    onCleanup(() => {
      observer?.disconnect();
      window.removeEventListener("resize", updateFromViewport);
    });
  },
  { flush: "post" },
);

onMounted(() => {
  document.addEventListener("pointerdown", closeToolbarMenus);
  window.addEventListener("online", retryConnection);
  document.addEventListener("visibilitychange", handleVisibilityChange);
  void boot();
});

onBeforeUnmount(() => {
  document.removeEventListener("pointerdown", closeToolbarMenus);
  window.removeEventListener("online", retryConnection);
  document.removeEventListener("visibilitychange", handleVisibilityChange);
  activeColumnResizeCleanup?.();
  if (searchTimer) window.clearTimeout(searchTimer);
  clearReconnectTimer();
});

function handleVisibilityChange() {
  if (document.visibilityState === "visible" && connectionLost.value) {
    void retryConnection();
  }
}
</script>

<template>
  <div class="share-shell">
    <div
      v-if="connectionLost"
      class="share-connection-banner"
      role="status"
      aria-live="polite"
    >
      <div>
        <strong>分享连接暂时中断</strong>
        <span>{{ reconnectMessage }} 页面会每 5 秒自动重试。</span>
      </div>
      <button type="button" :disabled="reconnecting" @click="retryConnection">
        {{ reconnecting ? "正在重连…" : "立即重连" }}
      </button>
    </div>

    <div v-if="phase === 'loading'" class="share-boot">
      <div class="boot-spinner"></div>
      <p>{{ connectionLost ? "正在等待分享主机恢复连接…" : "正在验证分享链接…" }}</p>
    </div>

    <div v-else-if="phase === 'password'" class="share-boot share-password-gate">
      <form class="password-gate-card" @submit.prevent="unlockShare">
        <div class="password-gate-mark">DR</div>
        <span class="password-gate-kicker">PASSWORD REQUIRED</span>
        <h1>请输入访问密码</h1>
        <p>该分享已开启密码保护，验证后可查看报告与授权数据表。</p>
        <label class="password-field">
          <span>访问密码</span>
          <input
            ref="passwordInput"
            v-model="password"
            type="password"
            maxlength="128"
            autocomplete="current-password"
            placeholder="由分享创建者提供"
          />
        </label>
        <p v-if="passwordError" class="password-error" role="alert">
          {{ passwordError }}
        </p>
        <button
          type="submit"
          class="password-submit"
          :disabled="passwordBusy || password.length === 0"
        >
          {{ passwordBusy ? "正在验证…" : "验证并查看" }}
        </button>
        <small>访问密码不会写入分享链接，也不会保存在页面地址中。</small>
      </form>
    </div>

    <div v-else-if="phase === 'auth-error'" class="share-boot">
      <div class="boot-mark">!</div>
      <h1>无法访问该分享</h1>
      <p>{{ bootError }}</p>
      <small>链接可能已过期、被停用，或当前设备不在允许的 IP 范围内。</small>
    </div>

    <template v-else-if="meta">
      <header class="share-header">
        <div class="share-brand">
          <div class="brand-mark">DR</div>
          <h1>{{ meta.name }}</h1>
        </div>
        <nav class="share-nav" aria-label="分享内容">
          <button
            v-if="meta.reportFile"
            type="button"
            :class="{ active: activeTab === 'report' }"
            @click="openReport"
          >
            报告
          </button>
          <button
            v-for="(dataset, index) in meta.datasets"
            :key="dataset.id"
            type="button"
            :class="{ active: activeTab === 'data' && activeDatasetIndex === index }"
            @click="openDataset(index)"
          >
            {{ dataset.label }}
          </button>
          <button
            v-for="(query, index) in meta.queries ?? []"
            :key="`query-${query.id}`"
            type="button"
            :class="{ active: activeTab === 'query' && activeQueryIndex === index }"
            @click="openQuery(index)"
          >
            {{ query.name }}
          </button>
        </nav>
      </header>

      <main class="share-main">
        <section v-show="activeTab === 'report'" class="report-stage">
          <div v-if="iframeLoading" class="report-loading">
            <div class="boot-spinner small"></div>
            正在加载报告…
          </div>
          <iframe
            v-if="reportURL"
            :src="reportURL"
            :title="meta.name"
            sandbox="allow-scripts allow-forms allow-popups allow-downloads"
            referrerpolicy="no-referrer"
            @load="iframeLoading = false"
          ></iframe>
        </section>

        <section v-show="activeTab === 'data'" class="data-stage">
          <div v-if="meta.datasets.length === 0" class="data-empty">
            该分享未授权任何可查询数据表。
          </div>
          <template v-else>
            <div class="query-bar">
              <label class="search-box">
                <span>⌕</span>
                <input
                  v-model="search"
                  type="search"
                  placeholder="搜索所有字段"
                  maxlength="200"
                  @input="scheduleSearch"
                />
              </label>
              <button
                type="button"
                class="filter-toggle"
                :class="{ active: filtersOpen || activeFilterCount > 0 }"
                @click="toggleFilters"
              >
                筛选
                <span v-if="activeFilterCount">{{ activeFilterCount }}</span>
              </button>
              <div class="toolbar-menu">
                <button
                  type="button"
                  class="filter-toggle"
                  :class="{ active: columnsOpen || hiddenColumnCount > 0 }"
                  @click="toggleColumnsMenu"
                >
                  选择列
                  <span v-if="hiddenColumnCount">{{ hiddenColumnCount }}</span>
                </button>
                <div v-if="columnsOpen" class="toolbar-popover column-popover">
                  <div class="popover-head">
                    <strong>显示列</strong>
                    <span>{{ visibleColumns.length }} / {{ allColumns.length }}</span>
                  </div>
                  <div class="column-option-list">
                    <label v-for="column in allColumns" :key="column.name">
                      <input
                        type="checkbox"
                        :checked="visibleColumnNames.has(column.name)"
                        @change="toggleColumn(column.name)"
                      />
                      <span>{{ column.name }}</span>
                      <small>{{ column.type }}</small>
                    </label>
                  </div>
                  <div class="popover-actions column-actions">
                    <button
                      type="button"
                      class="text-button"
                      :disabled="hiddenColumnCount === 0"
                      @click="showAllColumns"
                    >
                      显示全部列
                    </button>
                    <button
                      type="button"
                      class="text-button"
                      :disabled="visibleColumns.length === 0"
                      @click="clearAllColumns"
                    >
                      取消全选
                    </button>
                    <button
                      type="button"
                      class="text-button"
                      :disabled="allColumns.length === 0"
                      @click="invertColumns"
                    >
                      反选
                    </button>
                  </div>
                </div>
              </div>
              <div class="toolbar-menu">
                <button
                  type="button"
                  class="filter-toggle"
                  :class="{ active: freezeOpen || effectiveFrozenCount > 0 }"
                  @click="toggleFreezeMenu"
                >
                  冻结列
                  <span v-if="effectiveFrozenCount">{{ effectiveFrozenCount }}</span>
                </button>
                <div v-if="freezeOpen" class="toolbar-popover freeze-popover">
                  <div class="popover-head">
                    <strong>锁定左侧列</strong>
                    <span>{{ effectiveFrozenCount }} 列</span>
                  </div>
                  <p class="popover-hint">按当前可见列顺序，从第一列锁定到所选列。</p>
                  <div v-if="maxFrozenColumns > 0" class="freeze-option-list">
                    <button
                      v-for="(item, index) in visibleColumns.slice(0, maxFrozenColumns)"
                      :key="item.column.name"
                      type="button"
                      class="freeze-option"
                      :class="{ active: index < effectiveFrozenCount }"
                      @click="freezeThrough(index)"
                    >
                      <span class="freeze-index">{{ index + 1 }}</span>
                      <strong>{{ item.column.name }}</strong>
                      <em>{{ index < effectiveFrozenCount ? "已锁定" : "锁定至此列" }}</em>
                    </button>
                  </div>
                  <p v-else class="popover-hint">当前只有一个可见列，无需冻结。</p>
                  <div class="popover-actions">
                    <button
                      type="button"
                      class="text-button"
                      :disabled="effectiveFrozenCount === 0"
                      @click="clearFrozenColumns"
                    >
                      取消冻结
                    </button>
                  </div>
                </div>
              </div>
              <div class="toolbar-menu">
                <button
                  type="button"
                  class="filter-toggle"
                  :class="{ active: settingsOpen || customSettingCount > 0 }"
                  aria-haspopup="dialog"
                  :aria-expanded="settingsOpen"
                  title="调整合计显示单位、导出汇总行和数据颜色强调"
                  @click="toggleSettingsMenu"
                >
                  设置
                  <span v-if="customSettingCount">{{ customSettingCount }}</span>
                </button>
                <div
                  v-if="settingsOpen"
                  class="toolbar-popover display-settings-popover"
                  role="dialog"
                  aria-label="显示设置"
                >
                  <ShareDisplaySettingsPanel v-model="displaySettings" />
                </div>
              </div>
              <div class="toolbar-menu">
                <button
                  type="button"
                  class="filter-toggle"
                  :class="{ active: exportOpen || exportBusy !== '' }"
                  :disabled="!queryResult || queryBusy || exportBusy !== ''"
                  title="按当前搜索、筛选和排序导出全部匹配数据"
                  @click="toggleExportMenu"
                >
                  {{
                    exportBusy === "csv"
                      ? "导出 CSV…"
                      : exportBusy === "xlsx"
                        ? "导出 Excel…"
                        : exportBusy === "pdf"
                          ? "生成 PDF…"
                          : "导出"
                  }}
                </button>
                <div v-if="exportOpen" class="toolbar-popover export-popover">
                  <div class="popover-head">
                    <strong>导出筛选数据</strong>
                    <span>{{ (queryResult?.total ?? 0).toLocaleString() }} 行</span>
                  </div>
                  <p class="popover-hint">
                    按当前搜索、筛选和排序导出全部匹配数据，仅包含当前可见列。
                  </p>
                  <ExportLayoutControls />
                  <button
                    type="button"
                    class="export-option"
                    :disabled="exportBusy !== ''"
                    @click="exportFiltered('csv')"
                  >
                    <strong>CSV</strong>
                    <small>UTF-8 编码，可直接用 Excel 打开</small>
                  </button>
                  <button
                    type="button"
                    class="export-option"
                    :disabled="exportBusy !== ''"
                    @click="exportFiltered('xlsx')"
                  >
                    <strong>Excel</strong>
                    <small>.xlsx 工作簿，默认冻结表头</small>
                  </button>
                  <button
                    type="button"
                    class="export-option"
                    :disabled="exportBusy !== ''"
                    @click="exportFiltered('pdf')"
                  >
                    <strong>PDF</strong>
                    <small>按所选纸张与方向自动分页</small>
                  </button>
                  <button
                    type="button"
                    class="export-option"
                    :disabled="!queryResult || queryBusy || exportBusy !== ''"
                    @click="printVisibleTable"
                  >
                    <strong>快速打印</strong>
                    <small>按所选纸张与方向打开打印预览</small>
                  </button>
                </div>
              </div>
              <label class="page-size-control">
                每页
                <select v-model.number="pageSize" @change="changePageSize">
                  <option :value="20">20</option>
                  <option :value="50">50</option>
                  <option :value="100">100</option>
                  <option :value="200">200</option>
                </select>
                行
              </label>
            </div>

            <div v-if="filtersOpen" class="filter-panel">
              <div v-for="(filter, index) in filters" :key="filter.key" class="filter-row">
                <span v-if="index === 0" class="filter-connector-label">条件</span>
                <select
                  v-else
                  v-model="filter.logic"
                  class="filter-connector"
                  aria-label="与上一条件的关系"
                >
                  <option value="and">且</option>
                  <option value="or">或</option>
                </select>
                <select v-model="filter.column">
                  <option
                    v-for="column in activeDataset?.columns ?? []"
                    :key="column.name"
                    :value="column.name"
                  >
                    {{ column.name }}
                  </option>
                </select>
                <select v-model="filter.operator">
                  <option
                    v-for="operator in filterOperators"
                    :key="operator.value"
                    :value="operator.value"
                  >
                    {{ operator.label }}
                  </option>
                </select>
                <input
                  v-model="filter.value"
                  :disabled="filter.operator === 'is_null' || filter.operator === 'not_null'"
                  placeholder="筛选值"
                  @keydown.enter.prevent="applyFilters"
                />
                <button type="button" class="icon-button danger" @click="removeFilter(index)">×</button>
              </div>
              <div class="filter-actions">
                <button type="button" class="text-button" @click="addFilter">＋ 添加条件</button>
                <span class="filter-spacer"></span>
                <button type="button" class="text-button" @click="clearFilters">清空</button>
                <button type="button" class="primary-button" @click="applyFilters">应用</button>
              </div>
            </div>

            <div v-if="queryError" class="query-error">
              {{ queryError }}
              <button type="button" @click="runQuery">重试</button>
            </div>

            <div
              ref="tableFrameRef"
              class="table-frame"
              :class="{ loading: queryBusy }"
            >
              <div v-if="queryBusy" class="table-loading">
                <div class="boot-spinner small"></div>
                正在查询…
              </div>
              <table
                v-if="queryResult"
                ref="tableElement"
                :style="{ width: tableWidth }"
              >
                <colgroup>
                  <col
                    v-for="item in visibleColumns"
                    :key="`col-${item.column.name}`"
                    :style="{
                      width: `${renderedColumnWidth(item.column.name)}px`,
                    }"
                  />
                </colgroup>
                <thead>
                  <tr>
                    <th
                      v-for="(item, visibleIndex) in visibleColumns"
                      :key="item.column.name"
                      :class="{
                        frozen: isFrozenColumn(visibleIndex),
                        'frozen-edge': isFrozenEdge(visibleIndex),
                      }"
                      :style="columnCellStyle(visibleIndex)"
                    >
                      <div class="column-heading">
                        <button
                          type="button"
                          class="column-sort"
                          :title="`${item.column.name} · ${item.column.type}`"
                          @click="toggleSort(item.column.name)"
                        >
                          <strong>{{ item.column.name }}</strong>
                          <em>{{ sortMark(item.column.name) }}</em>
                        </button>
                        <button
                          type="button"
                          class="column-filter-trigger"
                          :class="{
                            active:
                              headerFilterColumn === item.column.name ||
                              columnFilterCount(item.column.name) > 0,
                          }"
                          :aria-label="`筛选列「${item.column.name}」`"
                          :title="`筛选「${item.column.name}」`"
                          @click.stop="
                            openColumnFilter($event, item.column.name)
                          "
                        >
                          <svg viewBox="0 0 20 20" aria-hidden="true">
                            <path
                              d="M3 4h14l-5.4 6.2v4.3l-3.2 1.6v-5.9L3 4Z"
                              fill="currentColor"
                            />
                          </svg>
                          <span v-if="columnFilterCount(item.column.name)">
                            {{ columnFilterCount(item.column.name) }}
                          </span>
                        </button>
                      </div>
                      <span
                        class="column-resizer"
                        :class="{
                          active: resizingColumn === item.column.name,
                        }"
                        role="separator"
                        aria-orientation="vertical"
                        :aria-label="`调整「${item.column.name}」列宽`"
                        :aria-valuemin="MIN_COLUMN_WIDTH"
                        :aria-valuemax="MAX_COLUMN_WIDTH"
                        :aria-valuenow="
                          Math.round(renderedColumnWidth(item.column.name))
                        "
                        :title="`拖动调整「${item.column.name}」列宽；双击自动适应内容`"
                        tabindex="0"
                        @pointerdown="
                          startColumnResize($event, item.column.name)
                        "
                        @dblclick.prevent.stop="
                          autoFitColumn(item.column.name)
                        "
                        @click.stop
                        @keydown="
                          adjustColumnWidthByKeyboard($event, item.column.name)
                        "
                      ></span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  <template v-if="visibleColumns.length">
                    <tr
                      v-for="(row, rowIndex) in queryResult.rows"
                      :key="rowIndex"
                    >
                      <td
                        v-for="(item, visibleIndex) in visibleColumns"
                        :key="item.column.name"
                        :class="[
                          cellWarningClass(item.column.name, row[item.index]),
                          {
                            null:
                              row[item.index] === null ||
                              row[item.index] === undefined,
                            frozen: isFrozenColumn(visibleIndex),
                            'frozen-edge': isFrozenEdge(visibleIndex),
                          },
                        ]"
                        :style="columnCellStyle(visibleIndex)"
                        :title="cellTitle(item.column.name, row[item.index])"
                      >
                        {{ formatCell(row[item.index]) }}
                      </td>
                    </tr>
                  </template>
                  <tr
                    v-if="
                      visibleColumns.length === 0 ||
                      queryResult.rows.length === 0
                    "
                  >
                    <td
                      :colspan="Math.max(1, visibleColumns.length)"
                      class="empty-cell"
                    >
                      {{
                        visibleColumns.length === 0
                          ? "请先在“选择列”中勾选要显示的列"
                          : "没有符合条件的数据"
                      }}
                    </td>
                  </tr>
                </tbody>
                <tfoot v-if="summaryCells.length">
                  <tr class="summary-row">
                    <td
                      v-for="(cell, visibleIndex) in summaryCells"
                      :key="`summary-${visibleColumns[visibleIndex]?.column.name}`"
                      :class="{
                        frozen: isFrozenColumn(visibleIndex),
                        'frozen-edge': isFrozenEdge(visibleIndex),
                        'summary-label-cell': Boolean(cell.label),
                        'summary-numeric': Boolean(cell.kind),
                      }"
                      :style="columnCellStyle(visibleIndex)"
                      :title="cell.title || undefined"
                    >
                      <span v-if="cell.label" class="summary-label">{{ cell.label }}</span>
                      <span v-if="cell.kind" class="summary-reading">
                        <span class="summary-kind">{{ cell.kind }}</span>
                        <strong>{{ cell.value }}</strong>
                      </span>
                      <span v-if="cell.count" class="summary-count">{{ cell.count }}</span>
                    </td>
                  </tr>
                </tfoot>
              </table>
              <div v-else-if="!queryError" class="table-loading static">
                <div class="boot-spinner small"></div>
                正在准备数据…
              </div>
            </div>

            <footer class="table-footer">
              <span v-if="queryResult" class="table-range">
                <span>
                  {{ rangeStart }}–{{ rangeEnd }} /
                  {{ queryResult.total.toLocaleString() }}
                </span>
                <small class="column-resize-hint">
                  拖动表头右缘调整列宽，双击自动适应
                </small>
              </span>
              <span v-else></span>
              <div class="pagination">
                <button type="button" :disabled="page <= 1 || queryBusy" @click="changePage(page - 1)">
                  上一页
                </button>
                <strong>{{ page }} / {{ totalPages }}</strong>
                <button
                  type="button"
                  :disabled="page >= totalPages || queryBusy"
                  @click="changePage(page + 1)"
                >
                  下一页
                </button>
              </div>
            </footer>
            <ColumnFilterPopover
              v-if="headerFilterColumn && headerFilterAnchor"
              :columns="activeDataset?.columns ?? []"
              :model-value="filters"
              :active-column="headerFilterColumn"
              :anchor="headerFilterAnchor"
              @apply="applyColumnFilters"
              @close="closeColumnFilter"
            />
          </template>
        </section>

        <section v-show="activeTab === 'query'" class="query-stage">
          <div v-if="queryPanels.length === 0" class="data-empty">该分享未授权任何参数化查询页面。</div>
          <template v-else>
            <div
              v-for="panel in queryPanels"
              v-show="panel.index === activeQueryIndex"
              :key="panel.query.id"
              class="shared-query-panel"
            >
            <div class="shared-query-head">
              <div>
                <span>PARAMETERIZED QUERY</span>
                <h2>{{ panel.query.name }}</h2>
                <p v-if="panel.query.description">{{ panel.query.description }}</p>
              </div>
              <button type="button" :disabled="panel.busy" @click="runQueryPage(panel.query)">
                {{ panel.busy ? "正在查询…" : "执行查询" }}
              </button>
            </div>
            <div
              v-if="panel.query.parameters.length"
              class="shared-query-fields"
            >
              <label v-for="parameter in panel.query.parameters" :key="parameter.key">
                <span>
                  {{ parameter.label }}
                  <em v-if="parameter.required">*</em>
                </span>
                <textarea
                  v-if="parameter.type === 'textarea'"
                  v-model="queryPageValues[panel.query.id][parameter.key]"
                  rows="2"
                  :placeholder="parameter.placeholder"
                ></textarea>
                <select
                  v-else-if="parameter.type === 'select'"
                  v-model="queryPageValues[panel.query.id][parameter.key]"
                >
                  <option value="">请选择</option>
                  <option v-for="option in parameter.options ?? []" :key="option" :value="option">
                    {{ option }}
                  </option>
                </select>
                <input
                  v-else
                  v-model="queryPageValues[panel.query.id][parameter.key]"
                  :type="parameter.type === 'number' ? 'number' : parameter.type === 'date' ? 'date' : 'text'"
                  :placeholder="parameter.placeholder"
                />
              </label>
            </div>
            <p v-else class="shared-query-note">该查询无需输入参数。</p>
            <p v-if="panel.error" class="shared-query-error">{{ panel.error }}</p>
            <div v-if="panel.result" class="shared-query-result">
              <div class="shared-query-result-meta">
                <span>{{ panel.result.rowCount.toLocaleString() }} 行</span>
                <span>{{ panel.result.elapsedMs }} ms</span>
                <span v-if="panel.result.truncated">结果已按页面配置截断</span>
              </div>
              <SharedQueryTable
                :result="panel.result"
                :share-id="shareId"
                :share-name="meta.name"
                :label="panel.query.name"
                :busy="panel.busy"
                :reconnect-token="reconnectToken"
                @session-error="handleQuerySessionError"
                @connection-error="markConnectionLost"
              />
            </div>
            </div>
          </template>
        </section>
      </main>
    </template>
  </div>
</template>
