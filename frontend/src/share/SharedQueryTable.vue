<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { printTable } from "./tablePrint";

interface QueryPageResult {
  queryId: string;
  columns: string[];
  rows: unknown[][];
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

interface FilterRow {
  key: number;
  column: string;
  operator: string;
  value: string;
}

interface SummaryStats {
  count: number;
  numericCount: number;
  sum: number;
  avg: number | null;
  min: number | null;
  max: number | null;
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
}>();

const emit = defineEmits<{
  "session-error": [message: string];
}>();

const DEFAULT_COLUMN_WIDTH = 160;
const MIN_COLUMN_WIDTH = 72;
const MAX_COLUMN_WIDTH = 1600;
const AUTO_FIT_MAX_COLUMN_WIDTH = 640;
const KEYBOARD_COLUMN_WIDTH_STEP = 16;
const RATE_COLUMN_PATTERN = /(?:率|比例|占比|百分比|rate|ratio|percent)/i;
const AVERAGE_COLUMN_PATTERN = /(?:平均|均值|avg|average)/i;
const IDENTIFIER_COLUMN_PATTERN = /(?:^id$|编号|序号|代码|行号|标识)/i;
const numberFormatter = new Intl.NumberFormat("zh-CN", {
  minimumFractionDigits: 0,
  maximumFractionDigits: 2,
});
const wanFormatter = new Intl.NumberFormat("zh-CN", {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
});

const search = ref("");
const sortColumn = ref("");
const sortDirection = ref<"" | "asc" | "desc">("");
const filters = ref<FilterRow[]>([]);
const filtersOpen = ref(false);
const columnsOpen = ref(false);
const freezeOpen = ref(false);
const exportOpen = ref(false);
const exportBusy = ref<"" | "csv" | "xlsx" | "pdf">("");
const exportError = ref("");
const visibleColumnNames = ref<Set<string>>(new Set());
const frozenColumnCount = ref(0);
const columnWidths = ref<Record<string, number>>({});
const resizingColumn = ref<string | null>(null);
const tableElement = ref<HTMLTableElement | null>(null);
const tableFrameRef = ref<HTMLElement | null>(null);
const tableFrameWidth = ref(0);
const summaryInWan = ref(false);
const page = ref(1);
const pageSize = ref(50);
let nextFilterKey = 1;
let activeColumnResizeCleanup: (() => void) | null = null;
let measurementCanvas: HTMLCanvasElement | null = null;

const allColumns = computed<QueryColumn[]>(() =>
  props.result.columns.map((name, index) => ({
    name,
    index,
    type: "查询字段",
  })),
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

const indexedRows = computed(() =>
  props.result.rows.map((row, originalIndex) => ({ row, originalIndex })),
);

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

const filteredRows = computed(() => {
  const query = search.value.trim().toLocaleLowerCase();
  return indexedRows.value.filter(({ row }) => {
    if (
      query &&
      !row.some((value) =>
        formatCell(value).toLocaleLowerCase().includes(query),
      )
    ) {
      return false;
    }
    return filters.value.every((filter) => {
      if (!filter.column) return true;
      const column = allColumns.value.find(
        (candidate) => candidate.name === filter.column,
      );
      if (!column) return true;
      return matchesFilter(row[column.index], filter);
    });
  });
});

const sortedRows = computed(() => {
  if (!sortColumn.value || !sortDirection.value) return filteredRows.value;
  const column = allColumns.value.find(
    (candidate) => candidate.name === sortColumn.value,
  );
  if (!column) return filteredRows.value;
  const direction = sortDirection.value === "asc" ? 1 : -1;
  return [...filteredRows.value].sort((left, right) => {
    const a = left.row[column.index] ?? null;
    const b = right.row[column.index] ?? null;
    if (a === null && b === null) return 0;
    if (a === null) return 1;
    if (b === null) return -1;
    const aNumber = numericCellValue(a);
    const bNumber = numericCellValue(b);
    if (aNumber !== null && bNumber !== null) {
      return (aNumber - bNumber) * direction;
    }
    return (
      formatCell(a).localeCompare(formatCell(b), "zh-CN", {
        numeric: true,
        sensitivity: "base",
      }) * direction
    );
  });
});

const totalPages = computed(() =>
  Math.max(1, Math.ceil(sortedRows.value.length / pageSize.value)),
);

const visibleRows = computed(() => {
  const start = (page.value - 1) * pageSize.value;
  return sortedRows.value.slice(start, start + pageSize.value);
});

const rangeStart = computed(() =>
  sortedRows.value.length === 0
    ? 0
    : (page.value - 1) * pageSize.value + 1,
);

const rangeEnd = computed(() =>
  sortedRows.value.length === 0
    ? 0
    : Math.min(page.value * pageSize.value, sortedRows.value.length),
);

const tableWidth = computed(
  () =>
    `${Math.max(
      1,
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
  for (const column of allColumns.value) {
    let count = 0;
    const numericValues: number[] = [];
    for (const { row } of filteredRows.value) {
      const value = row[column.index];
      if (value === null || value === undefined) continue;
      count += 1;
      const numeric = numericCellValue(value);
      if (numeric !== null) numericValues.push(numeric);
    }
    const sum = numericValues.reduce((total, value) => total + value, 0);
    result.set(column.name, {
      count,
      numericCount: numericValues.length,
      sum,
      avg:
        numericValues.length > 0 ? sum / numericValues.length : null,
      min: numericValues.length > 0 ? Math.min(...numericValues) : null,
      max: numericValues.length > 0 ? Math.max(...numericValues) : null,
    });
  }
  return result;
});

const summaryCells = computed<SummaryCell[]>(() => {
  const label = `汇总 · ${filteredRows.value.length.toLocaleString()} 条`;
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
    const useWan = !isAverage && summaryInWan.value;
    const rawValue = isAverage ? summary.avg : summary.sum;
    const value = useWan
      ? formatSummaryInWan(rawValue)
      : formatSummaryNumber(rawValue);
    const kind = isAverage ? "均值" : useWan ? "合计（万）" : "合计";
    return {
      label: cellLabel,
      kind,
      value,
      count: `非空 ${nonNullCount}`,
      title: `${kind} ${value} · 最小 ${formatSummaryNumber(summary.min)} · 最大 ${formatSummaryNumber(summary.max)} · 非空 ${summary.count.toLocaleString()} 条`,
    };
  });
});

watch(
  () => props.result,
  () => {
    search.value = "";
    sortColumn.value = "";
    sortDirection.value = "";
    filters.value = [];
    filtersOpen.value = false;
    columnsOpen.value = false;
    freezeOpen.value = false;
    exportOpen.value = false;
    exportError.value = "";
    visibleColumnNames.value = new Set(props.result.columns);
    frozenColumnCount.value = 0;
    columnWidths.value = {};
    summaryInWan.value = false;
    page.value = 1;
  },
  { immediate: true },
);

watch(
  [search, filters, sortColumn, sortDirection, pageSize],
  () => {
    page.value = 1;
  },
  { deep: true },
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

function isAverageColumn(columnName: string): boolean {
  return (
    RATE_COLUMN_PATTERN.test(columnName) ||
    AVERAGE_COLUMN_PATTERN.test(columnName)
  );
}

function numericCellValue(value: unknown): number | null {
  if (typeof value === "number") {
    return Number.isFinite(value) ? value : null;
  }
  if (typeof value !== "string") return null;
  const normalized = value.replace(/,/g, "").replace(/%/g, "").trim();
  if (!normalized) return null;
  const numericValue = Number(normalized);
  return Number.isFinite(numericValue) ? numericValue : null;
}

function formatSummaryNumber(value: unknown): string {
  if (value === null || value === undefined || value === "") return "—";
  const numericValue = typeof value === "number" ? value : Number(value);
  if (!Number.isFinite(numericValue)) return String(value);
  return numberFormatter.format(numericValue);
}

function formatSummaryInWan(value: unknown): string {
  if (value === null || value === undefined || value === "") return "—";
  const numericValue = typeof value === "number" ? value : Number(value);
  if (!Number.isFinite(numericValue)) return String(value);
  return wanFormatter.format(numericValue / 10000);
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
): "high" | "negative" | null {
  const numericValue = numericCellValue(value);
  if (numericValue === null) return null;
  if (RATE_COLUMN_PATTERN.test(columnName) && numericValue > 100) {
    return "high";
  }
  if (numericValue < 0) return "negative";
  return null;
}

function cellWarningClass(columnName: string, value: unknown): string {
  const warning = cellWarning(columnName, value);
  if (warning === "high") return "warning-high";
  if (warning === "negative") return "warning-negative";
  return "";
}

function cellTitle(columnName: string, value: unknown): string {
  const warning = cellWarning(columnName, value);
  if (warning === "high") {
    return `${columnName} 超过 100%：${formatCell(value)}`;
  }
  if (warning === "negative") {
    return `${columnName} 为负数：${formatCell(value)}`;
  }
  return formatCell(value);
}

function matchesFilter(value: unknown, filter: FilterRow): boolean {
  if (filter.operator === "is_null") {
    return value === null || value === undefined;
  }
  if (filter.operator === "not_null") {
    return value !== null && value !== undefined;
  }
  if (filter.value === "") return true;
  const actual = formatCell(value).toLocaleLowerCase();
  const expected = filter.value.toLocaleLowerCase();
  if (filter.operator === "contains") return actual.includes(expected);
  const left = numericCellValue(value);
  const right = numericCellValue(filter.value);
  const equal =
    left !== null && right !== null ? left === right : actual === expected;
  switch (filter.operator) {
    case "eq":
      return equal;
    case "neq":
      return !equal;
    case "gt":
      return left !== null && right !== null
        ? left > right
        : actual.localeCompare(expected) > 0;
    case "gte":
      return left !== null && right !== null
        ? left >= right
        : actual.localeCompare(expected) >= 0;
    case "lt":
      return left !== null && right !== null
        ? left < right
        : actual.localeCompare(expected) < 0;
    case "lte":
      return left !== null && right !== null
        ? left <= right
        : actual.localeCompare(expected) <= 0;
    default:
      return true;
  }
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
}

function addFilter() {
  filters.value.push({
    key: nextFilterKey++,
    column: allColumns.value[0]?.name ?? "",
    operator: "contains",
    value: "",
  });
}

function toggleFilters() {
  filtersOpen.value = !filtersOpen.value;
  if (filtersOpen.value) {
    columnsOpen.value = false;
    freezeOpen.value = false;
    exportOpen.value = false;
    if (filters.value.length === 0) addFilter();
  }
}

function removeFilter(index: number) {
  filters.value.splice(index, 1);
  if (filters.value.length === 0) filtersOpen.value = false;
}

function clearFilters() {
  filters.value = [];
  filtersOpen.value = false;
}

function toggleColumnsMenu() {
  columnsOpen.value = !columnsOpen.value;
  if (columnsOpen.value) {
    freezeOpen.value = false;
    exportOpen.value = false;
  }
}

function toggleColumn(name: string) {
  const next = new Set(visibleColumnNames.value);
  if (next.has(name)) {
    if (next.size <= 1) return;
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

function toggleFreezeMenu() {
  freezeOpen.value = !freezeOpen.value;
  if (freezeOpen.value) {
    columnsOpen.value = false;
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
  exportOpen.value = false;
}

function toggleExportMenu() {
  exportOpen.value = !exportOpen.value;
  if (exportOpen.value) {
    columnsOpen.value = false;
    freezeOpen.value = false;
  }
}

function toggleSummaryUnit() {
  summaryInWan.value = !summaryInWan.value;
}

function changePage(next: number) {
  page.value = Math.min(totalPages.value, Math.max(1, next));
}

function exportFileName(format: "csv" | "xlsx" | "pdf"): string {
  const base = [props.shareName, props.label]
    .map((value) => (value ?? "").trim())
    .filter(Boolean)
    .join("-")
    .replace(/[\\/:*?"<>|\r\n\t]/g, "_")
    .slice(0, 100);
  const now = new Date();
  const stamp = [
    now.getFullYear(),
    String(now.getMonth() + 1).padStart(2, "0"),
    String(now.getDate()).padStart(2, "0"),
    "-",
    String(now.getHours()).padStart(2, "0"),
    String(now.getMinutes()).padStart(2, "0"),
    String(now.getSeconds()).padStart(2, "0"),
  ].join("");
  return `${base || "duckdb-share-export"}-${stamp}.${format}`;
}

async function exportFiltered(format: "csv" | "xlsx" | "pdf") {
  if (exportBusy.value) return;
  exportBusy.value = format;
  exportOpen.value = false;
  exportError.value = "";
  try {
    const columns = visibleColumns.value.map((item) => item.column.name);
    const rows = sortedRows.value.map(({ row }) =>
      visibleColumns.value.map((item) => row[item.index] ?? null),
    );
    const response = await fetch(
      `/api/v1/shares/${encodeURIComponent(props.shareId)}/exports/table`,
      {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          format,
          label: props.label,
          columns,
          rows,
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
    const blob = await response.blob();
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = exportFileName(format);
    document.body.appendChild(link);
    link.click();
    link.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  } catch (caught) {
    exportError.value = caught instanceof Error ? caught.message : "导出失败";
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
      subtitle: `筛选结果 ${sortedRows.value.length.toLocaleString()} 行 · 当前显示 ${visibleColumns.value.length} 列`,
      columns: visibleColumns.value.map((item) => item.column.name),
      rows: sortedRows.value.map(({ row }) =>
        visibleColumns.value.map((item) => formatCell(row[item.index])),
      ),
    });
  } catch (caught) {
    exportError.value =
      caught instanceof Error ? caught.message : "无法打开打印预览";
  }
}

onMounted(() => {
  document.addEventListener("pointerdown", closeToolbarMenus);
});

onBeforeUnmount(() => {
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
                :disabled="
                  visibleColumnNames.has(column.name) &&
                  visibleColumns.length <= 1
                "
                @change="toggleColumn(column.name)"
              />
              <span>{{ column.name }}</span>
              <small>{{ column.type }}</small>
            </label>
          </div>
          <div class="popover-actions">
            <button
              type="button"
              class="text-button"
              :disabled="hiddenColumnCount === 0"
              @click="showAllColumns"
            >
              显示全部列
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
      <button
        type="button"
        class="filter-toggle"
        :class="{ active: summaryInWan }"
        :aria-pressed="summaryInWan"
        title="将汇总行中的合计值除以 10,000 显示；均值和其他数据不变"
        @click="toggleSummaryUnit"
      >
        合计按万
      </button>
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
            <span>{{ sortedRows.length.toLocaleString() }} 行</span>
          </div>
          <p class="popover-hint">
            按当前搜索、筛选和排序导出全部匹配数据，仅包含当前可见列。
          </p>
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
            <small>A4 横向自动分页，可直接下载</small>
          </button>
          <button
            type="button"
            class="export-option"
            :disabled="busy || exportBusy !== ''"
            @click="printVisibleTable"
          >
            <strong>快速打印</strong>
            <small>按当前筛选与排序打开打印预览</small>
          </button>
        </div>
      </div>
      <label class="page-size-control">
        每页
        <select v-model.number="pageSize">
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
        <select v-model="filter.column">
          <option v-for="column in allColumns" :key="column.name" :value="column.name">
            {{ column.name }}
          </option>
        </select>
        <select v-model="filter.operator">
          <option value="contains">包含</option>
          <option value="eq">等于</option>
          <option value="neq">不等于</option>
          <option value="gt">大于</option>
          <option value="gte">大于等于</option>
          <option value="lt">小于</option>
          <option value="lte">小于等于</option>
          <option value="is_null">为空</option>
          <option value="not_null">非空</option>
        </select>
        <input
          v-model="filter.value"
          :disabled="filter.operator === 'is_null' || filter.operator === 'not_null'"
          placeholder="筛选值"
          @keydown.enter.prevent="page = 1"
        />
        <button type="button" class="icon-button danger" @click="removeFilter(index)">×</button>
      </div>
      <div class="filter-actions">
        <button type="button" class="text-button" @click="addFilter">＋ 添加条件</button>
        <span class="filter-spacer"></span>
        <button type="button" class="text-button" @click="clearFilters">清空</button>
        <button type="button" class="primary-button" @click="page = 1">应用</button>
      </div>
    </div>

    <div v-if="exportError" class="query-error">
      {{ exportError }}
    </div>

    <div
      ref="tableFrameRef"
      class="table-frame"
      :class="{ loading: busy }"
    >
      <div v-if="busy" class="table-loading">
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
              <button
                type="button"
                class="column-sort"
                :title="`${item.column.name} · ${item.column.type}`"
                @click="toggleSort(item.column.name)"
              >
                <strong>{{ item.column.name }}</strong>
                <em>{{ sortMark(item.column.name) }}</em>
              </button>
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
          <tr v-for="{ row, originalIndex } in visibleRows" :key="originalIndex">
            <td
              v-for="(item, visibleIndex) in visibleColumns"
              :key="item.column.name"
              :class="[
                cellWarningClass(item.column.name, row[item.index]),
                {
                  null: row[item.index] === null || row[item.index] === undefined,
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
          <tr v-if="visibleRows.length === 0">
            <td :colspan="visibleColumns.length" class="empty-cell">
              没有符合条件的数据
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
          {{ sortedRows.length.toLocaleString() }}
        </span>
        <small class="column-resize-hint">
          拖动表头右缘调整列宽，双击自动适应
        </small>
      </span>
      <div class="pagination">
        <button type="button" :disabled="page <= 1" @click="changePage(page - 1)">
          上一页
        </button>
        <strong>{{ page }} / {{ totalPages }}</strong>
        <button
          type="button"
          :disabled="page >= totalPages"
          @click="changePage(page + 1)"
        >
          下一页
        </button>
      </div>
    </footer>
  </div>
</template>
