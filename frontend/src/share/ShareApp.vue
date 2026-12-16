<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";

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

interface ShareMeta {
  name: string;
  reportFile: string;
  dataUpdatedAt: string;
  datasets: ShareDataset[];
}

interface QueryResult {
  datasetId: string;
  columns: ShareColumn[];
  rows: unknown[][];
  total: number;
  page: number;
  pageSize: number;
  elapsedMs: number;
}

interface FilterRow {
  key: number;
  column: string;
  operator: string;
  value: string;
}

class SessionError extends Error {}

const shareId = decodeURIComponent(
  window.location.pathname.match(/^\/s\/([^/]+)/)?.[1] ?? "",
);
const phase = ref<"loading" | "ready" | "auth-error">("loading");
const bootError = ref("");
const meta = ref<ShareMeta | null>(null);
const activeTab = ref<"report" | "data">("report");
const activeDatasetIndex = ref(0);
const queryResult = ref<QueryResult | null>(null);
const queryBusy = ref(false);
const queryError = ref("");
const search = ref("");
const sortColumn = ref("");
const sortDirection = ref<"" | "asc" | "desc">("");
const filters = ref<FilterRow[]>([]);
const filtersOpen = ref(false);
const page = ref(1);
const pageSize = ref(50);
const iframeLoading = ref(true);
let querySequence = 0;
let searchTimer: number | undefined;
let nextFilterKey = 1;

const activeDataset = computed<ShareDataset | null>(
  () => meta.value?.datasets[activeDatasetIndex.value] ?? null,
);
const totalPages = computed(() => {
  const total = queryResult.value?.total ?? 0;
  return Math.max(1, Math.ceil(total / pageSize.value));
});
const reportURL = computed(() => {
  if (!meta.value) return "";
  return `/s/${encodeURIComponent(shareId)}/report/${encodeURIComponent(meta.value.reportFile)}`;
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

async function requestJSON<T>(url: string, init?: RequestInit): Promise<T> {
  const response = await fetch(url, {
    credentials: "same-origin",
    ...init,
    headers: {
      ...(init?.body ? { "Content-Type": "application/json" } : {}),
      ...(init?.headers ?? {}),
    },
  });
  if (response.status === 401) {
    let message = "分享会话已失效，请重新打开完整分享链接。";
    try {
      const body = (await response.json()) as { error?: string };
      if (body.error) message = body.error;
    } catch {
      // Keep the default message when the response is not JSON.
    }
    throw new SessionError(message);
  }
  if (!response.ok) {
    let message = `请求失败（${response.status}）`;
    try {
      const body = (await response.json()) as { error?: string };
      if (body.error) message = body.error;
    } catch {
      // Keep the generic HTTP message.
    }
    throw new Error(message);
  }
  return (await response.json()) as T;
}

async function exchangeToken(token: string) {
  await requestJSON(`/api/v1/shares/${encodeURIComponent(shareId)}/session`, {
    method: "POST",
    body: JSON.stringify({ token }),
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

async function loadMeta() {
  meta.value = await requestJSON<ShareMeta>(
    `/api/v1/shares/${encodeURIComponent(shareId)}/meta`,
  );
  const hash = new URLSearchParams(window.location.hash.replace(/^#/, ""));
  const requestedDataset = hash.get("dataset") ?? "";
  const requestedIndex = meta.value.datasets.findIndex(
    (dataset) => dataset.id === requestedDataset,
  );
  if (requestedIndex >= 0) {
    activeDatasetIndex.value = requestedIndex;
    activeTab.value = "data";
  } else if (meta.value.reportFile) {
    activeDatasetIndex.value = 0;
    activeTab.value = "report";
  } else if (meta.value.datasets.length) {
    activeDatasetIndex.value = 0;
    activeTab.value = "data";
  }
}

async function boot() {
  try {
    const hash = new URLSearchParams(window.location.hash.replace(/^#/, ""));
    const token = hash.get("t") ?? hash.get("token") ?? "";
    if (!shareId) throw new SessionError("分享地址不完整。");
    if (token) await exchangeToken(token);
    await loadMeta();
    phase.value = "ready";
    if (activeTab.value === "data") await runQuery();
  } catch (caught) {
    phase.value = "auth-error";
    bootError.value =
      caught instanceof SessionError
        ? caught.message
        : caught instanceof Error
          ? caught.message
          : "无法打开分享。";
  }
}

async function runQuery() {
  const dataset = activeDataset.value;
  if (!dataset) return;
  const sequence = ++querySequence;
  queryBusy.value = true;
  queryError.value = "";
  try {
    const requestFilters = filters.value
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
      }));
    const result = await requestJSON<QueryResult>(
      `/api/v1/shares/${encodeURIComponent(shareId)}/datasets/${encodeURIComponent(dataset.id)}/query`,
      {
        method: "POST",
        body: JSON.stringify({
          page: page.value,
          pageSize: pageSize.value,
          search: search.value.trim(),
          sort:
            sortColumn.value && sortDirection.value
              ? [{ column: sortColumn.value, direction: sortDirection.value }]
              : [],
          filters: requestFilters,
        }),
      },
    );
    if (sequence !== querySequence) return;
    queryResult.value = result;
  } catch (caught) {
    if (sequence !== querySequence) return;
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
    activeDatasetIndex.value = index;
    search.value = "";
    sortColumn.value = "";
    sortDirection.value = "";
    filters.value = [];
    filtersOpen.value = false;
    page.value = 1;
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
  const column = activeDataset.value?.columns[0]?.name ?? "";
  filters.value.push({
    key: nextFilterKey++,
    column,
    operator: "contains",
    value: "",
  });
}

function toggleFilters() {
  filtersOpen.value = !filtersOpen.value;
  if (filtersOpen.value && filters.value.length === 0) addFilter();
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

function sortMark(column: string): string {
  if (sortColumn.value !== column) return "↕";
  return sortDirection.value === "asc" ? "↑" : "↓";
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

onMounted(() => {
  void boot();
});

onBeforeUnmount(() => {
  if (searchTimer) window.clearTimeout(searchTimer);
});
</script>

<template>
  <div class="share-shell">
    <div v-if="phase === 'loading'" class="share-boot">
      <div class="boot-spinner"></div>
      <p>正在验证分享链接…</p>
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
        </nav>
      </header>

      <main class="share-main">
        <section v-show="activeTab === 'report'" class="report-stage">
          <div v-if="iframeLoading" class="report-loading">
            <div class="boot-spinner small"></div>
            正在加载报告…
          </div>
          <iframe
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

            <div class="table-frame" :class="{ loading: queryBusy }">
              <div v-if="queryBusy" class="table-loading">
                <div class="boot-spinner small"></div>
                正在查询…
              </div>
              <table v-if="queryResult">
                <thead>
                  <tr>
                    <th v-for="column in queryResult.columns" :key="column.name">
                      <button
                        type="button"
                        class="column-sort"
                        :title="column.type"
                        @click="toggleSort(column.name)"
                      >
                        <strong>{{ column.name }}</strong>
                        <em>{{ sortMark(column.name) }}</em>
                      </button>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="(row, rowIndex) in queryResult.rows" :key="rowIndex">
                    <td
                      v-for="(value, columnIndex) in row"
                      :key="columnIndex"
                      :class="{ null: value === null || value === undefined }"
                    >
                      {{ formatCell(value) }}
                    </td>
                  </tr>
                  <tr v-if="queryResult.rows.length === 0">
                    <td :colspan="queryResult.columns.length" class="empty-cell">
                      没有符合条件的数据
                    </td>
                  </tr>
                </tbody>
              </table>
              <div v-else-if="!queryError" class="table-loading static">
                <div class="boot-spinner small"></div>
                正在准备数据…
              </div>
            </div>

            <footer class="table-footer">
              <span v-if="queryResult">
                {{ rangeStart }}–{{ rangeEnd }} / {{ queryResult.total.toLocaleString() }}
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
          </template>
        </section>
      </main>
    </template>
  </div>
</template>
