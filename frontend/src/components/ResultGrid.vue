<script setup lang="ts">
import { computed, ref, watch } from "vue";
import type { QueryResult } from "../types";
import { backend, errorMessage, formatNumber } from "../api";
import AppIcon from "./AppIcon.vue";
import ColumnFilterPopover from "../share/ColumnFilterPopover.vue";
import {
  isCompleteFilter,
  matchesFilterGroup,
  normalizeFilters,
  type FilterColumn,
  type FilterRow,
} from "../share/filters";

const props = defineProps<{
  result: QueryResult | null;
  emptyText?: string;
  editable?: boolean;
}>();

const emit = defineEmits<{
  "edit-row": [row: unknown[], originalIndex: number];
}>();

const page = ref(1);
const pageSize = 50;
const expanded = ref(false);
const exportBusy = ref<"csv" | "parquet" | null>(null);
const exportNote = ref("");
const searchQuery = ref("");
const sortColumn = ref<number | null>(null);
const sortDirection = ref<"asc" | "desc" | null>(null);
const filters = ref<FilterRow[]>([]);
const headerFilterColumn = ref("");
const headerFilterAnchor = ref<{
  left: number;
  top: number;
  right: number;
  bottom: number;
} | null>(null);
let nextFilterKey = 1;

watch(
  () => props.result,
  () => {
    page.value = 1;
    expanded.value = false;
    exportNote.value = "";
    searchQuery.value = "";
    sortColumn.value = null;
    sortDirection.value = null;
    filters.value = [];
    headerFilterColumn.value = "";
    headerFilterAnchor.value = null;
  },
);

watch(
  [searchQuery, sortColumn, sortDirection, filters],
  () => {
    page.value = 1;
  },
  { deep: true },
);

const indexedRows = computed(() =>
  (props.result?.rows ?? []).map((row, originalIndex) => ({
    row,
    originalIndex,
  })),
);

const filterColumns = computed<FilterColumn[]>(() =>
  (props.result?.columns ?? []).map((name, columnIndex) => {
    const sample = props.result?.rows.find(
      (row) => row[columnIndex] !== null && row[columnIndex] !== undefined,
    )?.[columnIndex];
    return {
      name,
      type:
        typeof sample === "number"
          ? "DOUBLE"
          : typeof sample === "boolean"
            ? "BOOLEAN"
            : "VARCHAR",
    };
  }),
);

const activeFilterCount = computed(
  () => filters.value.filter(isCompleteFilter).length,
);

function numericValue(value: unknown): number | null {
  if (typeof value === "number") {
    return Number.isFinite(value) ? value : null;
  }
  if (typeof value !== "string") return null;
  const normalized = value.replace(/,/g, "").replace(/%$/, "").trim();
  if (!normalized) return null;
  const parsed = Number(normalized);
  return Number.isFinite(parsed) ? parsed : null;
}

function matchesFilter(value: unknown, filter: FilterRow): boolean {
  if (filter.operator === "is_null") {
    return value === null || value === undefined;
  }
  if (filter.operator === "not_null") {
    return value !== null && value !== undefined;
  }
  if (value === null || value === undefined) return false;
  const actual = String(value);
  const expected = filter.value.trim();
  const actualLower = actual.toLocaleLowerCase();
  const expectedLower = expected.toLocaleLowerCase();
  if (filter.operator === "contains") {
    return actualLower.includes(expectedLower);
  }
  if (filter.operator === "not_contains") {
    return !actualLower.includes(expectedLower);
  }
  const leftNumber = numericValue(value);
  const rightNumber = numericValue(expected);
  const bothNumeric = leftNumber !== null && rightNumber !== null;
  const equal = bothNumeric
    ? leftNumber === rightNumber
    : actualLower === expectedLower;
  if (filter.operator === "eq") return equal;
  if (filter.operator === "neq") return !equal;
  const comparison = bothNumeric
    ? Math.sign((leftNumber ?? 0) - (rightNumber ?? 0))
    : actual.localeCompare(expected, "zh-CN", {
        numeric: true,
        sensitivity: "base",
      });
  if (filter.operator === "gt") return comparison > 0;
  if (filter.operator === "gte") return comparison >= 0;
  if (filter.operator === "lt") return comparison < 0;
  if (filter.operator === "lte") return comparison <= 0;
  return true;
}

const filteredRows = computed(() => {
  const query = searchQuery.value.trim().toLocaleLowerCase();
  const columnIndexes = new Map(
    (props.result?.columns ?? []).map((name, index) => [name, index]),
  );
  const completeFilters = normalizeFilters(filters.value);
  return indexedRows.value.filter(({ row }) => {
    if (
      query &&
      !row.some((value) =>
        formatNumber(value).toLocaleLowerCase().includes(query),
      )
    ) {
      return false;
    }
    const matches = (filter: FilterRow) => {
      const columnIndex = columnIndexes.get(filter.column);
      return (
        columnIndex === undefined ||
        matchesFilter(row[columnIndex], filter)
      );
    };
    return matchesFilterGroup(completeFilters, matches);
  });
});

const sortedRows = computed(() => {
  if (sortColumn.value === null || sortDirection.value === null) {
    return filteredRows.value;
  }
  const column = sortColumn.value;
  const direction = sortDirection.value === "asc" ? 1 : -1;
  return [...filteredRows.value].sort((left, right) => {
    const a = left.row[column] ?? null;
    const b = right.row[column] ?? null;
    if (a === null && b === null) return 0;
    if (a === null) return 1;
    if (b === null) return -1;
    if (typeof a === "number" && typeof b === "number") {
      return (a - b) * direction;
    }
    const aNumber = Number(a);
    const bNumber = Number(b);
    if (Number.isFinite(aNumber) && Number.isFinite(bNumber)) {
      return (aNumber - bNumber) * direction;
    }
    return String(a).localeCompare(String(b), "zh-CN", {
      numeric: true,
      sensitivity: "base",
    }) * direction;
  });
});

const totalPages = computed(() => {
  const count = sortedRows.value.length;
  return Math.max(1, Math.ceil(count / pageSize));
});

const visibleRows = computed(() => {
  const start = (page.value - 1) * pageSize;
  return sortedRows.value.slice(start, start + pageSize);
});

function toggleSort(column: number) {
  if (sortColumn.value !== column) {
    sortColumn.value = column;
    sortDirection.value = "asc";
    return;
  }
  if (sortDirection.value === "asc") {
    sortDirection.value = "desc";
  } else if (sortDirection.value === "desc") {
    sortDirection.value = null;
    sortColumn.value = null;
  } else {
    sortDirection.value = "asc";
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
}

function clearColumnFilters() {
  filters.value = [];
  closeColumnFilter();
}

async function exportResult(format: "csv" | "parquet") {
  if (!props.result || exportBusy.value) return;
  exportBusy.value = format;
  exportNote.value = "";
  try {
    const client = backend();
    const result = {
      ...props.result,
      rows: sortedRows.value.map(({ row }) => row),
      rowCount: sortedRows.value.length,
      truncated: false,
    };
    const path =
      format === "csv"
        ? await client.ExportQueryCSV(result)
        : await client.ExportQueryParquet(result);
    if (path) exportNote.value = `已导出：${path}`;
  } catch (error) {
    exportNote.value = errorMessage(error);
  } finally {
    exportBusy.value = null;
  }
}
</script>

<template>
  <Teleport to="body" :disabled="!expanded">
    <div
      v-if="expanded"
      class="expanded-result-backdrop"
      @click="expanded = false"
    ></div>
    <div class="result-grid-wrap" :class="{ expanded }">
      <div v-if="expanded" class="expanded-result-head">
        <div>
          <span class="eyebrow">QUERY RESULT</span>
          <strong>{{ result?.rowCount.toLocaleString() }} 行 · {{ result?.columns.length }} 列</strong>
        </div>
        <button class="ghost-button small" @click="expanded = false">退出全屏</button>
      </div>
      <div v-if="!result" class="empty-state compact">
        <div class="empty-mark"><slot name="empty-icon">SQL</slot></div>
        <p>{{ emptyText ?? "运行查询后在这里查看结果" }}</p>
      </div>
      <template v-else>
        <div class="result-meta">
          <label class="result-search">
            <AppIcon name="search" :size="13" />
            <input v-model="searchQuery" type="search" placeholder="搜索当前结果" />
          </label>
          <span v-if="searchQuery.trim() || activeFilterCount">
            筛选 {{ sortedRows.length.toLocaleString() }} / {{ result.rowCount.toLocaleString() }} 行
          </span>
          <span v-else>{{ result.rowCount.toLocaleString() }} 行</span>
          <button
            v-if="activeFilterCount"
            type="button"
            class="result-filter-clear"
            :title="`清除 ${activeFilterCount} 个列筛选条件`"
            @click="clearColumnFilters"
          >
            {{ activeFilterCount }} 项列筛选 · 清除
          </button>
          <span v-if="result.truncated" class="warning-text">已截断</span>
          <span>{{ result.elapsedMs }} ms</span>
          <span>{{ result.columns.length }} 列</span>
          <span v-if="exportNote" class="export-note">{{ exportNote }}</span>
          <div class="result-actions">
            <button
              class="text-button"
              :disabled="exportBusy !== null"
              @click="exportResult('csv')"
            >
              <AppIcon name="file" :size="13" />
              {{ exportBusy === "csv" ? "导出 CSV 中…" : "导出 CSV" }}
            </button>
            <button
              class="text-button"
              :disabled="exportBusy !== null"
              @click="exportResult('parquet')"
            >
              <AppIcon name="file" :size="13" />
              {{ exportBusy === "parquet" ? "导出 Parquet 中…" : "导出 Parquet" }}
            </button>
            <button class="text-button" @click="expanded = !expanded">
              <AppIcon name="external" :size="13" />
              {{ expanded ? "恢复" : "放大" }}
            </button>
          </div>
        </div>
        <div class="result-scroll">
          <table class="result-table">
            <thead>
              <tr>
                <th v-if="editable" class="row-action" aria-label="行操作"></th>
                <th class="row-index">#</th>
                <th
                  v-for="(column, columnIndex) in result.columns"
                  :key="column"
                  :aria-sort="sortColumn === columnIndex ? (sortDirection === 'asc' ? 'ascending' : sortDirection === 'desc' ? 'descending' : 'none') : 'none'"
                >
                  <div class="result-heading">
                    <button class="result-sort" @click="toggleSort(columnIndex)">
                      <span>{{ column }}</span>
                      <span class="sort-indicator">
                        {{ sortColumn === columnIndex && sortDirection === "asc" ? "↑" : sortColumn === columnIndex && sortDirection === "desc" ? "↓" : "↕" }}
                      </span>
                    </button>
                    <button
                      type="button"
                      class="result-filter-trigger"
                      :class="{
                        active:
                          headerFilterColumn === column ||
                          columnFilterCount(column) > 0,
                      }"
                      :aria-label="`筛选列「${column}」`"
                      :title="`筛选「${column}」`"
                      @click.stop="openColumnFilter($event, column)"
                    >
                      <svg viewBox="0 0 20 20" aria-hidden="true">
                        <path
                          d="M3 4h14l-5.4 6.2v4.3l-3.2 1.6v-5.9L3 4Z"
                          fill="currentColor"
                        />
                      </svg>
                      <span v-if="columnFilterCount(column)">
                        {{ columnFilterCount(column) }}
                      </span>
                    </button>
                  </div>
                </th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="{ row, originalIndex } in visibleRows" :key="originalIndex">
                <td v-if="editable" class="row-action">
                  <button
                    type="button"
                    class="row-edit-button"
                    title="更新此行"
                    aria-label="更新此行"
                    @click="emit('edit-row', row, originalIndex)"
                  >
                    <AppIcon name="edit" :size="13" />
                  </button>
                </td>
                <td class="row-index">{{ originalIndex + 1 }}</td>
                <td
                  v-for="(value, columnIndex) in row"
                  :key="columnIndex"
                  :class="{ 'null-cell': value === null }"
                >
                  {{ formatNumber(value) }}
                </td>
              </tr>
              <tr v-if="visibleRows.length === 0">
                <td :colspan="result.columns.length + 1 + (editable ? 1 : 0)" class="table-empty">
                  {{ searchQuery.trim() || activeFilterCount ? "没有符合当前搜索或筛选条件的数据。" : "查询执行成功，没有返回记录。" }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-if="totalPages > 1" class="pagination">
          <button class="ghost-button small" :disabled="page <= 1" @click="page -= 1">
            上一页
          </button>
          <span>{{ page }} / {{ totalPages }}</span>
          <button class="ghost-button small" :disabled="page >= totalPages" @click="page += 1">
            下一页
          </button>
        </div>
      </template>
      <ColumnFilterPopover
        v-if="headerFilterColumn && headerFilterAnchor"
        :columns="filterColumns"
        :model-value="filters"
        :active-column="headerFilterColumn"
        :anchor="headerFilterAnchor"
        @apply="applyColumnFilters"
        @close="closeColumnFilter"
      />
    </div>
  </Teleport>
</template>
