<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import {
  downloadExportTicket,
  type ExportTicketResponse,
} from "./exportDownload";
import ColumnFilterPopover from "./ColumnFilterPopover.vue";
import ExportLayoutControls from "./ExportLayoutControls.vue";
import ShareDisplaySettingsPanel from "./ShareDisplaySettingsPanel.vue";
import {
  defaultFilterOperator,
  filterOperators,
  filterValueRequired,
  isCompleteFilter,
  normalizeFilters,
  type FilterColumn,
  type FilterRow,
} from "./filters";
import { printLayout } from "./printLayout";
import { printTable } from "./tablePrint";
import {
  createShareDisplaySettings,
  customDisplaySettingCount,
  detectCellHighlight,
  formatSummaryValue,
  isCellHighlightEnabled,
  printableSummaryRow,
  summaryDisplayUnit,
} from "./displaySettings";
import { isConnectionError, shareFetch } from "./http";

interface QueryPageResult {
  queryId: string;
  resultId: string;
  columns: string[];
  columnMetadata: Array<{
    name: string;
    type: string;
    nullable: boolean;
  }>;
  rows: unknown[][];
  summary: ServerColumnSummary[];
  total: number;
  page: number;
  pageSize: number;
  rowCount: number;
  truncated: boolean;
  elapsedMs: number;
  parameters: string[];
}

interface QueryColumn {
  name: string;
  index: number;
  type: string;
}

interface VisibleColumn {
  column: QueryColumn;
  index: number;
}

interface SummaryStats {
  count: number;
  numericCount: number;
  sum: unknown;
  avg: unknown;
  min: unknown;
  max: unknown;
}

interface ServerColumnSummary extends SummaryStats {
  column: string;
}

interface QueryFilterResponse {
  datasetId: string;
  columns: Array<{ name: string; type: string; nullable: boolean }>;
  rows: unknown[][];
  summary: ServerColumnSummary[];
  total: number;
  page: number;
  pageSize: number;
  elapsedMs: number;
}

interface SummaryCell {
  label: string;
  kind: string;
  value: string;
  count: string;
  title: string;
}

const props = defineProps<{
  result: QueryPageResult;
  shareId: string;
  shareName: string;
  label: string;
  busy?: boolean;
  reconnectToken?: number;
}>();

const emit = defineEmits<{
  "session-error": [message: string];
  "connection-error": [message: string];
}>();

const DEFAULT_COLUMN_WIDTH = 160;
const MIN_COLUMN_WIDTH = 72;
const MAX_COLUMN_WIDTH = 1600;
const AUTO_FIT_MAX_COLUMN_WIDTH = 640;
const KEYBOARD_COLUMN_WIDTH_STEP = 16;
const RATE_COLUMN_PATTERN = /(?:率|比例|占比|百分比|rate|ratio|percent)/i;
const AVERAGE_COLUMN_PATTERN = /(?:平均|均值|avg|average)/i;
const IDENTIFIER_COLUMN_PATTERN = /(?:^id$|编号|序号|代码|行号|标识)/i;
const search = ref("");
const sortColumn = ref("");
const sortDirection = ref<"" | "asc" | "desc">("");
const filters = ref<FilterRow[]>([]);
const filtersOpen = ref(false);
const columnsOpen = ref(false);
const freezeOpen = ref(false);
const settingsOpen = ref(false);
const exportOpen = ref(false);
const exportBusy = ref<"" | "csv" | "xlsx" | "pdf">("");
const exportError = ref("");
const queryError = ref("");
const needsReconnectRetry = ref(false);
const filtering = ref(false);
const tableResult = ref<QueryPageResult>({ ...props.result });
const headerFilterColumn = ref("");
const headerFilterAnchor = ref<{
  left: number;
  top: number;
  right: number;
  bottom: number;
} | null>(null);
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
let nextFilterKey = 1;
let querySequence = 0;
let searchTimer = 0;
let activeColumnResizeCleanup: (() => void) | null = null;
let measurementCanvas: HTMLCanvasElement | null = null;

const allColumns = computed<QueryColumn[]>(() =>
  tableResult.value.columns.map((name, index) => {
    const metadata = tableResult.value.columnMetadata?.find(
      (column) => column.name === name,
    );
    return {
      name,
      index,
      type: metadata?.type ?? "查询字段",
    };
  }),
);

const visibleColumns = computed<VisibleColumn[]>(() =>
  allColumns.value
    .map((column, index) => ({ column, index }))
    .filter((item) => visibleColumnNames.value.has(item.column.name)),
);

const hiddenColumnCount = computed(
  () => Math.max(0, allColumns.value.length - visibleColumns.value.length),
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

const activeFilterCount = computed(
  () => filters.value.filter(isCompleteFilter).length,
);
const customSettingCount = computed(() =>
  customDisplaySettingCount(displaySettings.value),
);

const totalRows = computed(() => tableResult.value.total ?? 0);
const visibleRows = computed(() => tableResult.value.rows);

const totalPages = computed(() =>
  Math.max(1, Math.ceil(totalRows.value / tableResult.value.pageSize)),
);

const rangeStart = computed(() =>
  totalRows.value === 0
    ? 0
    : (tableResult.value.page - 1) * tableResult.value.pageSize + 1,
);

const rangeEnd = computed(() =>
  totalRows.value === 0
    ? 0
    : Math.min(
        tableResult.value.page * tableResult.value.pageSize,
        totalRows.value,
      ),
);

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

const summaryByColumn = computed(() => {
  const result = new Map<string, SummaryStats>();
  for (const summary of tableResult.value.summary ?? []) {
    result.set(summary.column, {
      count: summary.count,
      numericCount: summary.numericCount,
      sum: summary.sum,
      avg: summary.avg,
      min: summary.min,
      max: summary.max,
    });
  }
  return result;
});

const summaryCells = computed<SummaryCell[]>(() => {
  const label = `汇总 · ${totalRows.value.toLocaleString()} 条`;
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

watch(
  () => props.result,
  () => {
    querySequence += 1;
    if (searchTimer) window.clearTimeout(searchTimer);
    searchTimer = 0;
    search.value = "";
    sortColumn.value = "";
    sortDirection.value = "";
    filters.value = [];
    filtersOpen.value = false;
    columnsOpen.value = false;
    freezeOpen.value = false;
    settingsOpen.value = false;
    exportOpen.value = false;
    exportError.value = "";
    queryError.value = "";
    filtering.value = false;
    tableResult.value = { ...props.result };
    headerFilterColumn.value = "";
    headerFilterAnchor.value = null;
    visibleColumnNames.value = new Set(props.result.columns);
    frozenColumnCount.value = 0;
    columnWidths.value = {};
    page.value = props.result.page ?? 1;
    pageSize.value = props.result.pageSize ?? 50;
  },
  { immediate: true },
);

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

watch(totalPages, (maximum) => {
  if (page.value > maximum) page.value = maximum;
});

async function requestTableQuery() {
  const resultId = tableResult.value.resultId;
  if (!resultId) {
    queryError.value = "查询结果缺少结果标识，请重新执行查询。";
    return;
  }
  const sequence = ++querySequence;
  filtering.value = true;
  queryError.value = "";
  try {
    const response = await shareFetch(
      `/api/v1/shares/${encodeURIComponent(props.shareId)}/query-results/${encodeURIComponent(resultId)}/query`,
      {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          page: page.value,
          pageSize: pageSize.value,
          search: search.value,
          sort:
            sortColumn.value && sortDirection.value
              ? [{ column: sortColumn.value, direction: sortDirection.value }]
              : [],
          filters: normalizeFilters(filters.value).map((filter) => ({
            column: filter.column,
            operator: filter.operator,
            value: filter.value,
            connector: filter.logic,
          })),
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
      emit("session-error", message);
      return;
    }
    if (!response.ok) {
      let message = `筛选失败（${response.status}）`;
      try {
        const body = (await response.json()) as { error?: string };
        if (body.error) message = body.error;
      } catch {
        // Keep the HTTP status message.
      }
      throw new Error(message);
    }
    const data = (await response.json()) as QueryFilterResponse;
    if (sequence !== querySequence) return;
    const names = data.columns.map((column) => column.name);
    tableResult.value = {
      ...tableResult.value,
      columns: names,
      columnMetadata: data.columns,
      rows: data.rows,
      summary: data.summary,
      total: data.total,
      page: data.page,
      pageSize: data.pageSize,
    };
    page.value = data.page;
    pageSize.value = data.pageSize;
  } catch (caught) {
    if (sequence !== querySequence) return;
    if (isConnectionError(caught)) {
      queryError.value = "";
      needsReconnectRetry.value = true;
      emit("connection-error", caught.message);
      return;
    }
    queryError.value =
      caught instanceof Error ? caught.message : "筛选失败，请稍后重试";
  } finally {
    if (sequence === querySequence) filtering.value = false;
  }
}

function isAverageColumn(columnName: string): boolean {
  return (
    RATE_COLUMN_PATTERN.test(columnName) ||
    AVERAGE_COLUMN_PATTERN.test(columnName)
  );
}

function formatCell(value: unknown): string {
  if (value === null || value === undefined) return "NULL";
  if (typeof value === "number") {
    return new Intl.NumberFormat("zh-CN", { maximumFractionDigits: 6 }).format(
      value,
    );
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

function cellTitle(columnName: string, value: unknown): string {
  const warning = cellWarning(columnName, value);
  if (warning === "percentageAbove100") {
    return `${columnName} 超过 100%：${formatCell(value)}`;
  }
  if (warning === "negative") {
    return `${columnName} 为负数：${formatCell(value)}`;
  }
  return formatCell(value);
}

function sortMark(columnName: string): string {
  if (sortColumn.value !== columnName) return "↕";
  return sortDirection.value === "asc" ? "↑" : "↓";
}

function toggleSort(columnName: string) {
  if (sortColumn.value !== columnName) {
    sortColumn.value = columnName;
    sortDirection.value = "asc";
  } else if (sortDirection.value === "asc") {
    sortDirection.value = "desc";
  } else {
    sortColumn.value = "";
    sortDirection.value = "";
  }
  page.value = 1;
  void requestTableQuery();
}

function addFilter() {
  const firstColumn = allColumns.value[0];
  filters.value.push({
    key: nextFilterKey++,
    column: firstColumn?.name ?? "",
    operator: defaultFilterOperator(firstColumn?.type ?? ""),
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
    if (filters.value.length === 0) addFilter();
  }
}

function columnFilterCount(columnName: string): number {
  return filters.value.filter(
    (filter) => filter.column === columnName && isCompleteFilter(filter),
  ).length;
}

function openColumnFilter(event: MouseEvent, columnName: string) {
  const target = event.currentTarget;
  if (!(target instanceof HTMLElement)) return;
  const bounds = target.getBoundingClientRect();
  filtersOpen.value = false;
  columnsOpen.value = false;
  freezeOpen.value = false;
  settingsOpen.value = false;
  exportOpen.value = false;
  headerFilterColumn.value = columnName;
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
  page.value = 1;
  void requestTableQuery();
}

function applyFilters() {
  page.value = 1;
  void requestTableQuery();
}

function removeFilter(index: number) {
  filters.value.splice(index, 1);
  if (filters.value.length === 0) {
    filtersOpen.value = false;
    page.value = 1;
    void requestTableQuery();
  }
}

function clearFilters() {
  filters.value = [];
  filtersOpen.value = false;
  page.value = 1;
  void requestTableQuery();
}

function toggleColumnsMenu() {
  columnsOpen.value = !columnsOpen.value;
  if (columnsOpen.value) {
    freezeOpen.value = false;
    settingsOpen.value = false;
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
  visibleColumnNames.value = new Set(allColumns.value.map((column) => column.name));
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

function toggleFreezeMenu() {
  freezeOpen.value = !freezeOpen.value;
  if (freezeOpen.value) {
    columnsOpen.value = false;
    settingsOpen.value = false;
    exportOpen.value = false;
  }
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

function setColumnWidth(columnName: string, width: number) {
  columnWidths.value = {
    ...columnWidths.value,
    [columnName]: Math.max(
      MIN_COLUMN_WIDTH,
      Math.min(MAX_COLUMN_WIDTH, Math.round(width)),
    ),
  };
}

function resetColumnWidth(columnName: string) {
  const next = { ...columnWidths.value };
  delete next[columnName];
  columnWidths.value = next;
}

function frozenColumnOffset(visibleIndex: number): number {
  return visibleColumns.value
    .slice(0, visibleIndex)
    .reduce(
      (total, item) => total + renderedColumnWidth(item.column.name),
      0,
    );
}

function columnCellStyle(
  visibleIndex: number,
): Record<string, string> | undefined {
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

function autoFitColumn(columnName: string) {
  const table = tableElement.value;
  const visibleIndex = visibleColumns.value.findIndex(
    (item) => item.column.name === columnName,
  );
  if (!table || visibleIndex < 0) return;
  let targetWidth = MIN_COLUMN_WIDTH;
  const header = table.tHead?.rows[0]?.cells[visibleIndex];
  const label = header?.querySelector<HTMLElement>(".column-sort strong");
  if (label) {
    const style = window.getComputedStyle(label);
    targetWidth = Math.max(
      targetWidth,
      Math.ceil(
        measureTextWidth(
          label,
          (label.textContent ?? "").replace(/\s+/g, " ").trim(),
        ) +
          (Number.parseFloat(style.paddingLeft) || 0) +
          (Number.parseFloat(style.paddingRight) || 0) +
          44,
      ),
    );
  }
  const body = table.tBodies[0];
  if (body) {
    for (const row of Array.from(body.rows)) {
      const cell = row.cells[visibleIndex];
      if (!cell || cell.colSpan > 1) continue;
      const style = window.getComputedStyle(cell);
      targetWidth = Math.max(
        targetWidth,
        Math.ceil(
          measureTextWidth(
            cell,
            (cell.textContent ?? "").replace(/\s+/g, " ").trim(),
          ) +
            (Number.parseFloat(style.paddingLeft) || 0) +
            (Number.parseFloat(style.paddingRight) || 0) +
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

function closeToolbarMenus(event: PointerEvent) {
  const target = event.target;
  if (target instanceof Element && target.closest(".toolbar-menu")) return;
  columnsOpen.value = false;
  freezeOpen.value = false;
  settingsOpen.value = false;
  exportOpen.value = false;
}

function toggleExportMenu() {
  exportOpen.value = !exportOpen.value;
  if (exportOpen.value) {
    columnsOpen.value = false;
    freezeOpen.value = false;
    settingsOpen.value = false;
  }
}

function toggleSettingsMenu() {
  settingsOpen.value = !settingsOpen.value;
  if (settingsOpen.value) {
    columnsOpen.value = false;
    freezeOpen.value = false;
    exportOpen.value = false;
  }
}

function scheduleSearch() {
  if (searchTimer) window.clearTimeout(searchTimer);
  searchTimer = window.setTimeout(() => {
    page.value = 1;
    void requestTableQuery();
  }, 320);
}

function changePageSize() {
  page.value = 1;
  void requestTableQuery();
}

function changePage(next: number) {
  page.value = Math.min(totalPages.value, Math.max(1, next));
  void requestTableQuery();
}

async function exportFiltered(format: "csv" | "xlsx" | "pdf") {
  if (exportBusy.value) return;
  exportBusy.value = format;
  exportOpen.value = false;
  exportError.value = "";
  try {
    const columns = visibleColumns.value.map((item) => item.column.name);
    const response = await shareFetch(
      `/api/v1/shares/${encodeURIComponent(props.shareId)}/query-results/${encodeURIComponent(tableResult.value.resultId)}/export`,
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
          search: search.value,
          filters: normalizeFilters(filters.value).map((filter) => ({
            column: filter.column,
            operator: filter.operator,
            value: filter.value,
            connector: filter.logic,
          })),
          sort:
            sortColumn.value && sortDirection.value
              ? [{ column: sortColumn.value, direction: sortDirection.value }]
              : [],
          columns,
        }),
      },
    );
    if (response.status === 401) {
      let message = "分享会话已失效，请重新打开完整分享链接。";
      try {
        const body = (await response.json()) as { error?: string };
        if (body.error) message = body.error;
      } catch {
        // Keep the default message.
      }
      emit("session-error", message);
      return;
    }
    if (!response.ok) {
      let message = `导出失败（${response.status}）`;
      try {
        const body = (await response.json()) as { error?: string };
        if (body.error) message = body.error;
      } catch {
        // Keep the HTTP message.
      }
      throw new Error(message);
    }
    const ticket = (await response.json()) as ExportTicketResponse;
    downloadExportTicket(ticket);
  } catch (caught) {
    if (isConnectionError(caught)) {
      exportError.value = "";
      emit("connection-error", caught.message);
    } else {
      exportError.value = caught instanceof Error ? caught.message : "导出失败";
    }
  } finally {
    exportBusy.value = "";
  }
}

function printVisibleTable() {
  exportOpen.value = false;
  exportError.value = "";
  try {
    printTable({
      title:
        [props.shareName, props.label].filter(Boolean).join(" · ") ||
        "查询结果",
      subtitle: `筛选结果 ${totalRows.value.toLocaleString()} 行 · 当前打印第 ${tableResult.value.page} 页 · 显示 ${visibleColumns.value.length} 列`,
      columns: visibleColumns.value.map((item) => item.column.name),
      rows: tableResult.value.rows.map((row) =>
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
    exportError.value =
      caught instanceof Error ? caught.message : "无法打开打印预览";
  }
}

onMounted(() => {
  document.addEventListener("pointerdown", closeToolbarMenus);
});

watch(
  () => props.reconnectToken,
  () => {
    if (!needsReconnectRetry.value) return;
    needsReconnectRetry.value = false;
    void requestTableQuery();
  },
);

onBeforeUnmount(() => {
  if (searchTimer) window.clearTimeout(searchTimer);
  document.removeEventListener("pointerdown", closeToolbarMenus);
  activeColumnResizeCleanup?.();
});
</script>

<template>
  <div class="shared-query-table-shell">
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
          :disabled="busy || exportBusy !== ''"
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
            <span>{{ totalRows.toLocaleString() }} 行</span>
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
            :disabled="busy || exportBusy !== ''"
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
          <option v-for="column in allColumns" :key="column.name" :value="column.name">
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
          :disabled="!filterValueRequired(filter.operator)"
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

    <div v-if="exportError || queryError" class="query-error">
      {{ exportError || queryError }}
    </div>

    <div
      ref="tableFrameRef"
      class="table-frame"
      :class="{ loading: busy || filtering }"
    >
      <div v-if="busy || filtering" class="table-loading">
        <div class="boot-spinner small"></div>
        正在查询…
      </div>
      <table ref="tableElement" :style="{ width: tableWidth }">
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
                  @click.stop="openColumnFilter($event, item.column.name)"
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
                :class="{ active: resizingColumn === item.column.name }"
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
                @pointerdown="startColumnResize($event, item.column.name)"
                @dblclick.prevent.stop="autoFitColumn(item.column.name)"
                @click.stop
                @keydown="adjustColumnWidthByKeyboard($event, item.column.name)"
              ></span>
            </th>
          </tr>
        </thead>
        <tbody>
          <template v-if="visibleColumns.length">
            <tr v-for="(row, rowIndex) in visibleRows" :key="rowIndex">
              <td
                v-for="(item, visibleIndex) in visibleColumns"
                :key="item.column.name"
                :class="[
                  cellWarningClass(item.column.name, row[item.index]),
                  {
                    null:
                      row[item.index] === null || row[item.index] === undefined,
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
            v-if="visibleColumns.length === 0 || visibleRows.length === 0"
          >
            <td
              :colspan="Math.max(1, visibleColumns.length)"
              class="empty-cell"
            >
              {{
                visibleColumns.length === 0
                  ? "请先在“选择列”中勾选要显示的列"
                  : tableResult.truncated
                    ? "当前已返回结果中没有符合条件的数据"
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
    </div>

    <footer class="table-footer">
      <span class="table-range">
        <span>
          {{ rangeStart }}–{{ rangeEnd }} /
          {{ totalRows.toLocaleString() }}
        </span>
        <small class="column-resize-hint">
          拖动表头右缘调整列宽，双击自动适应
        </small>
      </span>
      <div class="pagination">
        <button
          type="button"
          :disabled="page <= 1 || filtering"
          @click="changePage(page - 1)"
        >
          上一页
        </button>
        <strong>{{ page }} / {{ totalPages }}</strong>
        <button
          type="button"
          :disabled="page >= totalPages || filtering"
          @click="changePage(page + 1)"
        >
          下一页
        </button>
      </div>
    </footer>
    <ColumnFilterPopover
      v-if="headerFilterColumn && headerFilterAnchor"
      :columns="allColumns"
      :model-value="filters"
      :active-column="headerFilterColumn"
      :anchor="headerFilterAnchor"
      @apply="applyColumnFilters"
      @close="closeColumnFilter"
    />
  </div>
</template>
