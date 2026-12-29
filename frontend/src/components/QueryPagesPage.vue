<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import { backend, errorMessage } from "../api";
import { extractSQLParameters } from "../sqlParameters";
import type {
  FileRef,
  QueryPage,
  QueryPageParameter,
  QueryPageParameterType,
  QueryResult,
  SQLCompletionFunction,
  SQLCompletionTable,
  SQLParserSuggestion,
} from "../types";
import AppIcon from "./AppIcon.vue";
import ResultGrid from "./ResultGrid.vue";
import SqlEditor from "./SqlEditor.vue";

const props = defineProps<{
  sqlFiles: FileRef[];
  queryPages: QueryPage[];
  tables: SQLCompletionTable[];
  functions: SQLCompletionFunction[];
  keywords: string[];
}>();

const emit = defineEmits<{
  changed: [];
}>();

const sourceMode = ref<"inline" | "file">("inline");
const effectiveSQL = ref("");
const effectiveSQLFile = ref("");
const loading = ref(false);
const saving = ref(false);
const running = ref(false);
const error = ref("");
const feedback = ref("");
const result = ref<QueryResult | null>(null);
const resultSource = ref("");
const sqlEditorRef = ref<{ getValue(): string } | null>(null);
const runValues = reactive<Record<string, string>>({});
const parameterOptions = reactive<Record<string, string>>({});
const optionLoading = reactive<Record<string, boolean>>({});
const optionErrors = reactive<Record<string, string>>({});
const optionTimers = new Map<string, number>();
const optionRequests = new Map<string, number>();
let optionRequestSequence = 0;
let sqlSyncTimer: number | undefined;
const QUERY_EDITOR_HEIGHT_KEY = "duckdb-report-query-editor-height";
const QUERY_EDITOR_DEFAULT_HEIGHT = 260;
const QUERY_EDITOR_MIN_HEIGHT = 160;
const QUERY_EDITOR_MAX_HEIGHT = 560;
const QUERY_EDITOR_KEYBOARD_STEP = 24;
const sqlEditorHeight = ref(QUERY_EDITOR_DEFAULT_HEIGHT);
const resizingSQLEditor = ref(false);
let editorResizePointerId: number | null = null;
let editorResizeStartY = 0;
let editorResizeStartHeight = QUERY_EDITOR_DEFAULT_HEIGHT;

function emptyPage(): QueryPage {
  return {
    id: "",
    name: "",
    description: "",
    sqlFile: "",
    sql: "",
    parameters: [],
    maxRows: 500,
    createdAt: "",
    updatedAt: "",
  };
}

const form = reactive<QueryPage>(emptyPage());

function clampSQLEditorHeight(value: number): number {
  return Math.min(
    QUERY_EDITOR_MAX_HEIGHT,
    Math.max(QUERY_EDITOR_MIN_HEIGHT, Math.round(value)),
  );
}

function restoreSQLEditorHeight() {
  try {
    const stored = Number(window.localStorage.getItem(QUERY_EDITOR_HEIGHT_KEY));
    if (Number.isFinite(stored) && stored > 0) {
      sqlEditorHeight.value = clampSQLEditorHeight(stored);
    }
  } catch {
    sqlEditorHeight.value = QUERY_EDITOR_DEFAULT_HEIGHT;
  }
}

function persistSQLEditorHeight() {
  try {
    window.localStorage.setItem(
      QUERY_EDITOR_HEIGHT_KEY,
      String(sqlEditorHeight.value),
    );
  } catch {
    // Layout remains usable when local storage is unavailable.
  }
}

function beginSQLEditorResize(event: PointerEvent) {
  const handle = event.currentTarget;
  if (event.button !== 0 || !(handle instanceof HTMLElement)) {
    return;
  }
  event.preventDefault();
  handle.setPointerCapture(event.pointerId);
  editorResizePointerId = event.pointerId;
  editorResizeStartY = event.clientY;
  editorResizeStartHeight = sqlEditorHeight.value;
  resizingSQLEditor.value = true;
}

function updateSQLEditorResize(event: PointerEvent) {
  if (editorResizePointerId !== event.pointerId) return;
  sqlEditorHeight.value = clampSQLEditorHeight(
    editorResizeStartHeight + event.clientY - editorResizeStartY,
  );
}

function finishSQLEditorResize(event: PointerEvent) {
  if (editorResizePointerId !== event.pointerId) return;
  const handle = event.currentTarget;
  if (
    handle instanceof HTMLElement &&
    handle.hasPointerCapture(event.pointerId)
  ) {
    handle.releasePointerCapture(event.pointerId);
  }
  editorResizePointerId = null;
  resizingSQLEditor.value = false;
  persistSQLEditorHeight();
}

function onSQLEditorResizeKeydown(event: KeyboardEvent) {
  let next = sqlEditorHeight.value;
  switch (event.key) {
    case "ArrowUp":
      next -= QUERY_EDITOR_KEYBOARD_STEP;
      break;
    case "ArrowDown":
      next += QUERY_EDITOR_KEYBOARD_STEP;
      break;
    case "Home":
      next = QUERY_EDITOR_MIN_HEIGHT;
      break;
    case "End":
      next = QUERY_EDITOR_MAX_HEIGHT;
      break;
    default:
      return;
  }
  event.preventDefault();
  sqlEditorHeight.value = clampSQLEditorHeight(next);
  persistSQLEditorHeight();
}

function quoteSQLPathPart(value: string): string {
  if (/^[A-Za-z_][A-Za-z0-9_]*$/.test(value)) return value;
  return `"${value.replaceAll('"', '""')}"`;
}

const optionColumnSuggestions = computed(() => {
  const suggestions = new Set<string>();
  for (const table of props.tables) {
    if (!table.name) continue;
    const relations: string[][] = [];
    if (table.schema) {
      relations.push([table.schema, table.name]);
    }
    if (table.catalog && table.schema) {
      relations.push([table.catalog, table.schema, table.name]);
    }
    if (!table.schema || table.schema === "main") {
      relations.push([table.name]);
    }
    for (const column of table.columns) {
      for (const relation of relations) {
        suggestions.add(
          [...relation, column.name].map(quoteSQLPathPart).join("."),
        );
      }
    }
  }
  return [...suggestions].sort((left, right) =>
    left.localeCompare(right, "zh-CN"),
  );
});

function parameterTypeLabel(type: QueryPageParameterType): string {
  switch (type) {
    case "textarea":
      return "多行文本";
    case "number":
      return "数字";
    case "date":
      return "日期";
    case "select":
      return "下拉选项";
    default:
      return "单行文本";
  }
}

function resetRunValues() {
  for (const key of Object.keys(runValues)) delete runValues[key];
  for (const parameter of form.parameters) {
    runValues[parameter.key] = parameter.defaultValue ?? "";
  }
}

function syncParametersFromSQL(sql: string) {
  const names = extractSQLParameters(sql);
  const existing = new Map(form.parameters.map((parameter) => [parameter.key, parameter]));
  form.parameters = names.map((name) => {
    const current = existing.get(name);
    const parameter: QueryPageParameter = current
      ? { ...current, options: [...(current.options ?? [])] }
      : {
          key: name,
          label: name,
          type: "text",
          required: true,
          defaultValue: "",
          placeholder: "",
          optionSource: "manual",
          optionColumn: "",
        };
    parameter.optionSource =
      parameter.optionSource === "distinct" ? "distinct" : "manual";
    parameter.optionColumn = parameter.optionColumn ?? "";
    parameterOptions[name] = (parameter.options ?? []).join(", ");
    if (!(name in runValues)) {
      runValues[name] = parameter.defaultValue ?? "";
    }
    return parameter;
  });
  for (const key of Object.keys(runValues)) {
    if (!names.includes(key)) delete runValues[key];
  }
}

function applyPage(page: QueryPage) {
  Object.assign(form, {
    ...page,
    parameters: page.parameters.map((parameter) => ({
      ...parameter,
      options: [...(parameter.options ?? [])],
      optionSource:
        parameter.optionSource === "distinct" ? "distinct" : "manual",
      optionColumn: parameter.optionColumn ?? "",
    })),
  });
  sourceMode.value = page.sqlFile ? "file" : "inline";
  effectiveSQL.value = page.sql ?? "";
  effectiveSQLFile.value = page.sqlFile ?? "";
  for (const key of Object.keys(parameterOptions)) delete parameterOptions[key];
  for (const key of Object.keys(optionLoading)) delete optionLoading[key];
  for (const key of Object.keys(optionErrors)) delete optionErrors[key];
  for (const timer of optionTimers.values()) window.clearTimeout(timer);
  optionTimers.clear();
  optionRequests.clear();
  optionRequestSequence += 1;
  for (const parameter of form.parameters) {
    parameterOptions[parameter.key] = (parameter.options ?? []).join(", ");
  }
  resetRunValues();
  result.value = null;
  error.value = "";
  feedback.value = "";
}

function newPage() {
  applyPage(emptyPage());
  sourceMode.value = "inline";
  form.name = "";
}

async function loadSQLFile(showError = true) {
  const path = form.sqlFile.trim();
  if (!path) {
    effectiveSQL.value = "";
    effectiveSQLFile.value = "";
    return "";
  }
  try {
    const file = await backend().ReadText(path);
    effectiveSQL.value = file.content;
    effectiveSQLFile.value = file.path;
    syncParametersFromSQL(file.content);
    return file.content;
  } catch (caught) {
    if (showError) error.value = errorMessage(caught);
    return "";
  }
}

async function selectSavedPage(id: string) {
  if (!id) {
    newPage();
    return;
  }
  const page = props.queryPages.find((candidate) => candidate.id === id);
  if (!page) return;
  loading.value = true;
  error.value = "";
  feedback.value = "";
  try {
    applyPage(page);
    if (page.sqlFile) {
      await loadSQLFile();
    } else {
      effectiveSQL.value = page.sql;
      syncParametersFromSQL(page.sql);
    }
    void refreshAllDistinctOptions();
  } finally {
    loading.value = false;
  }
}

function setSourceMode(mode: "inline" | "file") {
  if (sourceMode.value === mode) return;
  sourceMode.value = mode;
  if (mode === "inline") {
    form.sql = effectiveSQL.value || form.sql;
    syncParametersFromSQL(form.sql);
  } else if (form.sqlFile) {
    void loadSQLFile();
  } else {
    effectiveSQL.value = form.sql;
  }
}

function onSQLEditorInput(value: string) {
  form.sql = value;
  if (sourceMode.value !== "inline") return;
  effectiveSQL.value = value;
  effectiveSQLFile.value = "";
  if (sqlSyncTimer) window.clearTimeout(sqlSyncTimer);
  sqlSyncTimer = window.setTimeout(() => {
    sqlSyncTimer = undefined;
    syncParametersFromSQL(value);
  }, 180);
}

function completeSQLParser(query: string): Promise<SQLParserSuggestion[]> {
  return backend().SQLParserCompletions(query);
}

function completeSQLFiles(): Promise<string[]> {
  return backend().ListSQLCompletionFiles();
}

function setParameterOptions(key: string, event: Event) {
  const value = event.target instanceof HTMLInputElement ? event.target.value : "";
  parameterOptions[key] = value;
  const parameter = form.parameters.find((candidate) => candidate.key === key);
  if (!parameter) return;
  parameter.options = value
    .split(/[,，\n]/)
    .map((option) => option.trim())
    .filter(Boolean);
}

async function refreshDistinctOptions(key: string): Promise<boolean> {
  const parameter = form.parameters.find((candidate) => candidate.key === key);
  if (!parameter) return true;
  if (
    parameter.type !== "select" ||
    parameter.optionSource !== "distinct"
  ) {
    optionLoading[key] = false;
    optionErrors[key] = "";
    return true;
  }
  const column = (parameter.optionColumn ?? "").trim();
  const requestID = ++optionRequestSequence;
  optionRequests.set(key, requestID);
  optionErrors[key] = "";
  if (!column) {
    optionLoading[key] = false;
    optionErrors[key] = "请填写来源列，例如 contracts.business_type";
    parameter.options = [];
    return false;
  }
  if (!column.includes(".")) {
    optionLoading[key] = false;
    optionErrors[key] = "来源列需包含表名，例如 contracts.business_type";
    parameter.options = [];
    return false;
  }
  optionLoading[key] = true;
  try {
    const values = await backend().LoadDistinctColumnValues(column);
    if (optionRequests.get(key) !== requestID) return true;
    const current = form.parameters.find(
      (candidate) => candidate.key === key,
    );
    if (
      !current ||
      current.type !== "select" ||
      current.optionSource !== "distinct" ||
      (current.optionColumn ?? "").trim() !== column
    ) {
      return true;
    }
    current.options = values;
    const selected = runValues[key] ?? "";
    if (selected && !values.includes(selected)) {
      runValues[key] =
        current.defaultValue && values.includes(current.defaultValue)
          ? current.defaultValue
          : "";
    } else if (
      !selected &&
      current.defaultValue &&
      values.includes(current.defaultValue)
    ) {
      runValues[key] = current.defaultValue;
    }
    return true;
  } catch (caught) {
    if (optionRequests.get(key) !== requestID) return true;
    const current = form.parameters.find(
      (candidate) => candidate.key === key,
    );
    if (current) current.options = [];
    optionErrors[key] = errorMessage(caught);
    return false;
  } finally {
    if (optionRequests.get(key) === requestID) {
      optionLoading[key] = false;
    }
  }
}

async function refreshAllDistinctOptions(): Promise<boolean> {
  const parameters = form.parameters.filter(
    (parameter) =>
      parameter.type === "select" && parameter.optionSource === "distinct",
  );
  const results = await Promise.all(
    parameters.map((parameter) => refreshDistinctOptions(parameter.key)),
  );
  return results.every(Boolean);
}

function onOptionColumnInput(parameter: QueryPageParameter, event: Event) {
  const value = event.target instanceof HTMLInputElement ? event.target.value : "";
  parameter.optionColumn = value;
  optionErrors[parameter.key] = "";
  const existing = optionTimers.get(parameter.key);
  if (existing) window.clearTimeout(existing);
  if (!value.trim()) {
    parameter.options = [];
    optionLoading[parameter.key] = false;
    return;
  }
  optionTimers.set(
    parameter.key,
    window.setTimeout(() => {
      optionTimers.delete(parameter.key);
      void refreshDistinctOptions(parameter.key);
    }, 320),
  );
}

function onOptionSourceChange(parameter: QueryPageParameter, event: Event) {
  const value = event.target instanceof HTMLSelectElement ? event.target.value : "";
  parameter.optionSource = value === "distinct" ? "distinct" : "manual";
  optionErrors[parameter.key] = "";
  optionLoading[parameter.key] = false;
  if (parameter.optionSource === "distinct") {
    parameter.options = [];
    void refreshDistinctOptions(parameter.key);
  } else {
    parameterOptions[parameter.key] = (parameter.options ?? []).join(", ");
  }
}

function onParameterTypeChange(parameter: QueryPageParameter) {
  if (parameter.type !== "select") {
    parameter.options = [];
    parameter.optionSource = "manual";
    parameter.optionColumn = "";
    parameterOptions[parameter.key] = "";
    optionErrors[parameter.key] = "";
    optionLoading[parameter.key] = false;
    return;
  }
  parameter.optionSource =
    parameter.optionSource === "distinct" ? "distinct" : "manual";
  parameter.optionColumn = parameter.optionColumn ?? "";
  parameter.options = parameter.options ?? [];
  parameterOptions[parameter.key] = parameter.options.join(", ");
  if (parameter.optionSource === "distinct") {
    void refreshDistinctOptions(parameter.key);
  }
}

function firstDistinctOptionError(): string {
  for (const parameter of form.parameters) {
    if (
      parameter.type === "select" &&
      parameter.optionSource === "distinct" &&
      optionErrors[parameter.key]
    ) {
      return optionErrors[parameter.key];
    }
  }
  return "";
}

function updateParameterDefault(parameter: QueryPageParameter, value: string) {
  parameter.defaultValue = value;
  if (!(parameter.key in runValues) || runValues[parameter.key] === "") {
    runValues[parameter.key] = value;
  }
}

function onParameterDefaultInput(parameter: QueryPageParameter, event: Event) {
  const value = event.target instanceof HTMLInputElement ? event.target.value : "";
  updateParameterDefault(parameter, value);
}

async function savePage(silent = false): Promise<boolean> {
  if (saving.value) return false;
  if (sourceMode.value === "inline") {
    const latest = sqlEditorRef.value?.getValue();
    if (latest !== undefined) form.sql = latest;
  }
  if (sqlSyncTimer) {
    window.clearTimeout(sqlSyncTimer);
    sqlSyncTimer = undefined;
  }
  saving.value = true;
  error.value = "";
  feedback.value = "";
  try {
    const payload: QueryPage = {
      ...form,
      sqlFile: sourceMode.value === "file" ? form.sqlFile.trim() : "",
      sql: form.sql,
      parameters: form.parameters.map((parameter) => ({
        ...parameter,
        label: parameter.label.trim() || parameter.key,
        type: parameter.type,
        required: parameter.required,
        defaultValue: parameter.defaultValue ?? "",
        placeholder: parameter.placeholder ?? "",
        optionSource:
          parameter.type === "select"
            ? parameter.optionSource === "distinct"
              ? "distinct"
              : "manual"
            : undefined,
        optionColumn:
          parameter.type === "select" && parameter.optionSource === "distinct"
            ? (parameter.optionColumn ?? "").trim()
            : undefined,
        options: parameter.type === "select" ? [...(parameter.options ?? [])] : undefined,
      })),
      maxRows: Number(form.maxRows) || 500,
    };
    const saved = await backend().SaveQueryPage(payload);
    const pendingValues = { ...runValues };
    applyPage(saved);
    Object.assign(runValues, pendingValues);
    await refreshAllDistinctOptions();
    if (!silent) feedback.value = "查询页面已保存。";
    emit("changed");
    return true;
  } catch (caught) {
    error.value = errorMessage(caught);
    return false;
  } finally {
    saving.value = false;
  }
}

async function deletePage() {
  if (!form.id || !window.confirm(`删除查询页面“${form.name}”？`)) return;
  error.value = "";
  feedback.value = "";
  try {
    await backend().DeleteQueryPage(form.id);
    newPage();
    feedback.value = "查询页面已删除。";
    emit("changed");
  } catch (caught) {
    error.value = errorMessage(caught);
  }
}

async function runPage() {
  if (running.value || saving.value) return;
  running.value = true;
  error.value = "";
  feedback.value = "";
  try {
    if (sourceMode.value === "file") {
      await loadSQLFile();
    } else {
      const latest = sqlEditorRef.value?.getValue();
      if (latest !== undefined) form.sql = latest;
      syncParametersFromSQL(form.sql);
    }
    if (!(await savePage(true))) return;
    const optionError = firstDistinctOptionError();
    if (optionError) {
      error.value = optionError;
      return;
    }
    const values = Object.fromEntries(
      form.parameters.map((parameter) => [
        parameter.key,
        runValues[parameter.key] ?? "",
      ]),
    );
    const next = await backend().RunQueryPage({ id: form.id, params: values });
    result.value = next;
    resultSource.value = next.resolvedSqlFile;
    feedback.value = `查询完成：${next.rowCount} 行 · ${next.elapsedMs} ms`;
  } catch (caught) {
    result.value = null;
    error.value = errorMessage(caught);
  } finally {
    running.value = false;
  }
}

watch(
  () => props.queryPages,
  (pages) => {
    if (!form.id) return;
    const latest = pages.find((page) => page.id === form.id);
    if (latest && latest.updatedAt !== form.updatedAt) {
      applyPage(latest);
      void refreshAllDistinctOptions();
    }
  },
);

onMounted(() => {
  restoreSQLEditorHeight();
  if (props.queryPages.length > 0) {
    void selectSavedPage(props.queryPages[0].id);
  } else {
    newPage();
  }
});

onBeforeUnmount(() => {
  if (sqlSyncTimer) window.clearTimeout(sqlSyncTimer);
  for (const timer of optionTimers.values()) window.clearTimeout(timer);
  optionTimers.clear();
});
</script>

<template>
  <div
    class="query-pages-page view-panel"
    :class="{ 'is-resizing-sql': resizingSQLEditor }"
    :style="{ '--query-sql-editor-height': `${sqlEditorHeight}px` }"
  >
    <header class="page-head compact-head query-pages-head">
      <div>
        <span class="eyebrow">PARAMETERIZED QUERY</span>
        <h1>参数化查询</h1>
        <p>保存单条只读 SQL，按 $参数 自动生成输入项，作为可重复使用的下钻查询页面。</p>
      </div>
      <div class="page-actions">
        <button type="button" class="ghost-button" @click="newPage">
          <AppIcon name="plus" :size="15" /> 新建页面
        </button>
        <button type="button" class="primary-button" :disabled="saving" @click="savePage()">
          <AppIcon name="save" :size="15" />
          {{ saving ? "保存中…" : "保存页面" }}
        </button>
      </div>
    </header>

    <div class="query-pages-layout">
      <aside class="query-page-list card">
        <div class="query-panel-head">
          <div>
            <span class="eyebrow">SAVED</span>
            <strong>查询页面</strong>
          </div>
          <span>{{ queryPages.length }}</span>
        </div>
        <div v-if="queryPages.length" class="query-page-list-items">
          <button
            v-for="page in queryPages"
            :key="page.id"
            type="button"
            class="query-page-list-item"
            :class="{ active: page.id === form.id }"
            @click="selectSavedPage(page.id)"
          >
            <strong>{{ page.name }}</strong>
            <small>{{ page.parameters.length }} 个参数 · {{ page.sqlFile ? "SQL 文件" : "内联 SQL" }}</small>
          </button>
        </div>
        <div v-else class="query-empty">尚未保存查询页面。</div>
      </aside>

      <div class="query-pages-main">
        <section class="card query-config-card">
          <div class="query-panel-head">
            <div>
              <span class="eyebrow">DEFINITION</span>
              <strong>页面与 SQL 配置</strong>
            </div>
            <div class="query-config-actions">
              <div class="query-source-switch">
                <button
                  type="button"
                  :class="{ active: sourceMode === 'inline' }"
                  @click="setSourceMode('inline')"
                >
                  内联 SQL
                </button>
                <button
                  type="button"
                  :class="{ active: sourceMode === 'file' }"
                  @click="setSourceMode('file')"
                >
                  引用 SQL 文件
                </button>
              </div>
              <button
                v-if="form.id"
                type="button"
                class="text-button danger-text"
                @click="deletePage"
              >
                <AppIcon name="trash" :size="13" /> 删除
              </button>
            </div>
          </div>
          <div class="query-form-grid">
            <label class="query-name-field">
              <span>页面名称</span>
              <input v-model="form.name" maxlength="80" placeholder="例如：合同来源穿透" />
            </label>
            <label class="query-rows-field">
              <span>最大返回行数</span>
              <input v-model.number="form.maxRows" type="number" min="1" max="5000" />
            </label>
          </div>
          <label class="query-full-field query-description-field">
            <span>页面说明</span>
            <textarea
              v-model="form.description"
              rows="1"
              placeholder="说明这个查询页面用于核查什么"
            ></textarea>
          </label>
          <template v-if="sourceMode === 'file'">
            <label class="query-full-field">
              <span>SQL 文件（工作区内可选）</span>
              <select v-model="form.sqlFile" @change="loadSQLFile()">
                <option value="">请选择 .sql 文件</option>
                <option v-for="file in sqlFiles" :key="file.path" :value="file.path">
                  {{ file.path }}
                </option>
              </select>
            </label>
            <p class="query-note">
              运行时始终读取该文件的最新内容；保存页面时会把当前内容作为只读校验和参数识别依据。
            </p>
          </template>
          <div v-else class="query-full-field">
            <span>内联 SQL（只读单条 SELECT / WITH 语句）</span>
            <div class="query-sql-editor">
              <SqlEditor
                ref="sqlEditorRef"
                :model-value="form.sql"
                :tables="tables"
                :functions="functions"
                :keywords="keywords"
                :busy="running"
                :complete-parser="completeSQLParser"
                :complete-files="completeSQLFiles"
                @update:model-value="onSQLEditorInput"
                @run="runPage"
                @save="savePage()"
              />
            </div>
          </div>
          <p class="query-sql-preview">
            当前有效 SQL：{{ effectiveSQLFile || (sourceMode === 'file' ? "尚未选择文件" : "内联内容") }}
            · 识别到 {{ form.parameters.length }} 个参数
          </p>
        </section>

        <div
          v-if="sourceMode === 'inline' && form.parameters.length"
          class="query-sql-splitter"
          :class="{ dragging: resizingSQLEditor }"
          role="separator"
          aria-label="调整 SQL 编辑器高度"
          aria-orientation="horizontal"
          :aria-valuemin="QUERY_EDITOR_MIN_HEIGHT"
          :aria-valuemax="QUERY_EDITOR_MAX_HEIGHT"
          :aria-valuenow="Math.round(sqlEditorHeight)"
          :aria-valuetext="`${Math.round(sqlEditorHeight)} 像素`"
          tabindex="0"
          @pointerdown="beginSQLEditorResize"
          @pointermove="updateSQLEditorResize"
          @pointerup="finishSQLEditorResize"
          @pointercancel="finishSQLEditorResize"
          @keydown="onSQLEditorResizeKeydown"
        >
          <span aria-hidden="true"></span>
        </div>

        <section v-if="form.parameters.length" class="card query-parameter-card">
          <div class="query-panel-head">
            <div>
              <span class="eyebrow">CONTROLS</span>
              <strong>参数控件</strong>
            </div>
            <small>每个参数独立配置 · 名称来自 SQL 中的 $参数</small>
          </div>
          <div class="query-parameter-rows" role="list">
            <article
              v-for="(parameter, index) in form.parameters"
              :key="parameter.key"
              class="query-parameter-item"
              :class="{ 'is-select': parameter.type === 'select' }"
              role="listitem"
            >
              <header class="query-parameter-item-head">
                <div class="query-parameter-item-title">
                  <span class="query-parameter-item-index">
                    {{ String(index + 1).padStart(2, "0") }}
                  </span>
                  <div>
                    <span>SQL 参数</span>
                    <code>${{ parameter.key }}</code>
                  </div>
                </div>
                <div class="query-parameter-item-actions">
                  <span class="query-parameter-type-pill">
                    {{ parameterTypeLabel(parameter.type) }}
                  </span>
                  <label class="query-required-toggle">
                    <input v-model="parameter.required" type="checkbox" />
                    <span>必填</span>
                  </label>
                </div>
              </header>

              <div class="query-parameter-grid">
                <label class="query-parameter-field">
                  <span>显示名称</span>
                  <input v-model="parameter.label" placeholder="显示名称" />
                </label>
                <label class="query-parameter-field">
                  <span>控件类型</span>
                  <select
                    v-model="parameter.type"
                    @change="onParameterTypeChange(parameter)"
                  >
                    <option value="text">{{ parameterTypeLabel("text") }}</option>
                    <option value="textarea">{{ parameterTypeLabel("textarea") }}</option>
                    <option value="number">{{ parameterTypeLabel("number") }}</option>
                    <option value="date">{{ parameterTypeLabel("date") }}</option>
                    <option value="select">{{ parameterTypeLabel("select") }}</option>
                  </select>
                </label>
                <label class="query-parameter-field">
                  <span>默认值</span>
                  <input
                    :value="parameter.defaultValue"
                    placeholder="可选"
                    @input="onParameterDefaultInput(parameter, $event)"
                  />
                </label>
                <label class="query-parameter-field">
                  <span>输入提示</span>
                  <input v-model="parameter.placeholder" placeholder="可选" />
                </label>
              </div>

              <section
                v-if="parameter.type === 'select'"
                class="query-parameter-options-panel"
              >
                <div class="query-parameter-section-head">
                  <strong>下拉选项</strong>
                  <small>手动维护或读取去重值</small>
                </div>
                <div class="query-parameter-options-grid">
                  <label class="query-parameter-field">
                    <span>选项来源</span>
                    <select
                      :value="parameter.optionSource === 'distinct' ? 'distinct' : 'manual'"
                      @change="onOptionSourceChange(parameter, $event)"
                    >
                      <option value="manual">手动输入</option>
                      <option value="distinct">数据列去重</option>
                    </select>
                  </label>
                  <label
                    v-if="parameter.optionSource !== 'distinct'"
                    class="query-parameter-field"
                  >
                    <span>选项列表</span>
                    <input
                      :value="parameterOptions[parameter.key] ?? ''"
                      placeholder="用逗号分隔"
                      @input="setParameterOptions(parameter.key, $event)"
                    />
                  </label>
                  <div
                    v-else
                    class="query-parameter-field query-option-column-field"
                  >
                    <div class="query-parameter-field-head">
                      <label :for="`query-option-column-${parameter.key}`">
                        来源列（表.列）
                      </label>
                      <button
                        type="button"
                        class="query-option-refresh"
                        :disabled="optionLoading[parameter.key]"
                        @click="refreshDistinctOptions(parameter.key)"
                      >
                        {{ optionLoading[parameter.key] ? "读取中…" : "刷新" }}
                      </button>
                    </div>
                    <input
                      :id="`query-option-column-${parameter.key}`"
                      :value="parameter.optionColumn ?? ''"
                      :list="`query-option-columns-${parameter.key}`"
                      placeholder="例如 contracts.business_type"
                      @input="onOptionColumnInput(parameter, $event)"
                    />
                    <datalist :id="`query-option-columns-${parameter.key}`">
                      <option
                        v-for="suggestion in optionColumnSuggestions"
                        :key="suggestion"
                        :value="suggestion"
                      />
                    </datalist>
                    <small
                      v-if="optionErrors[parameter.key]"
                      class="query-option-hint error"
                    >
                      {{ optionErrors[parameter.key] }}
                    </small>
                    <small v-else class="query-option-hint">
                      {{
                        optionLoading[parameter.key]
                          ? "正在自动读取 DISTINCT 值…"
                          : `已自动加载 ${parameter.options?.length ?? 0} 个选项，最多 500 项`
                      }}
                    </small>
                  </div>
                </div>
              </section>
            </article>
          </div>
        </section>

        <section class="card query-run-card">
          <div class="query-panel-head">
            <div>
              <span class="eyebrow">RUN</span>
              <strong>参数输入与结果</strong>
            </div>
            <button
              type="button"
              class="primary-button"
              :disabled="running || saving"
              @click="runPage"
            >
              <AppIcon name="play" :size="14" />
              {{ running ? "执行中…" : "执行查询" }}
            </button>
          </div>
          <div v-if="form.parameters.length" class="query-run-inputs">
            <label v-for="parameter in form.parameters" :key="parameter.key">
              <span>{{ parameter.label || parameter.key }}</span>
              <textarea
                v-if="parameter.type === 'textarea'"
                v-model="runValues[parameter.key]"
                rows="2"
                :placeholder="parameter.placeholder"
              ></textarea>
              <select
                v-else-if="parameter.type === 'select'"
                v-model="runValues[parameter.key]"
                :disabled="optionLoading[parameter.key]"
              >
                <option value="">
                  {{ optionLoading[parameter.key] ? "正在加载选项…" : "请选择" }}
                </option>
                <option v-for="option in parameter.options ?? []" :key="option" :value="option">
                  {{ option }}
                </option>
              </select>
              <input
                v-else
                v-model="runValues[parameter.key]"
                :type="parameter.type === 'number' ? 'number' : parameter.type === 'date' ? 'date' : 'text'"
                :placeholder="parameter.placeholder"
                @keydown.enter.prevent="runPage"
              />
            </label>
          </div>
          <p v-else class="query-note">当前 SQL 没有命名参数，可直接执行。</p>
          <div v-if="error" class="query-message error">{{ error }}</div>
          <div v-if="feedback" class="query-message success">{{ feedback }}</div>
          <p v-if="resultSource" class="query-note">结果来源：{{ resultSource }}</p>
          <div v-if="result" class="query-result-wrap">
            <ResultGrid :result="result" />
          </div>
          <div v-else-if="!loading" class="query-empty query-result-empty">
            输入参数并执行后，将在这里显示通用表格结果。
          </div>
        </section>
      </div>
    </div>
  </div>
</template>

<style scoped>
.query-pages-page {
  --query-control-height: 32px;
  --query-card-padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 8px;
  height: 100%;
  min-height: 0;
  overflow-x: hidden;
  overflow-y: auto;
}

.query-pages-page.is-resizing-sql {
  cursor: row-resize;
  user-select: none;
}

.query-pages-head {
  margin-bottom: 0;
}

.query-pages-head p {
  margin-top: 3px;
  line-height: 1.45;
}

.query-pages-layout {
  display: grid;
  grid-template-columns: 216px minmax(0, 1fr);
  align-items: stretch;
  flex: 0 0 auto;
  overflow: hidden;
  border: 1px solid var(--border);
  border-radius: 12px;
  background: var(--panel);
}

.query-pages-main {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.query-pages-layout > .query-page-list,
.query-pages-main > .card {
  min-width: 0;
  padding: var(--query-card-padding);
  border: 0;
  border-radius: 0;
  background: transparent;
}

.query-pages-layout > .query-page-list {
  border-right: 1px solid var(--border);
  border-radius: 11px 0 0 11px;
  background: color-mix(in srgb, var(--panel-2) 56%, var(--panel));
}

.query-pages-main > .card:first-child {
  border-radius: 0 11px 0 0;
}

.query-pages-main > .card:last-child {
  border-radius: 0 0 11px 0;
}

.query-pages-main > .card + .card {
  border-top: 1px solid var(--border);
}

.query-panel-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 8px;
}

.query-panel-head > div:first-child {
  display: flex;
  flex-direction: column;
  gap: 1px;
}

.query-panel-head strong {
  font-size: calc(12px * var(--ui-font-scale));
}

.query-panel-head small,
.query-panel-head > span {
  color: var(--subtle);
  font-size: calc(11px * var(--ui-font-scale));
}

.query-panel-head small {
  line-height: 1.35;
  text-align: right;
}

.query-page-list > .query-panel-head > span {
  min-width: 22px;
  padding: 1px 6px;
  border: 1px solid var(--border);
  border-radius: 999px;
  background: var(--panel);
  text-align: center;
}

.query-page-list-items {
  display: flex;
  flex-direction: column;
  gap: 5px;
  max-height: 560px;
  padding-right: 2px;
  overflow-y: auto;
}

.query-page-list-item {
  display: flex;
  flex-direction: column;
  gap: 2px;
  width: 100%;
  padding: 7px 9px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: transparent;
  text-align: left;
  cursor: pointer;
}

.query-page-list-item:hover {
  border-color: color-mix(in srgb, var(--blue) 28%, var(--border));
  background: color-mix(in srgb, var(--panel) 72%, transparent);
}

.query-page-list-item.active {
  border-color: color-mix(in srgb, var(--blue) 55%, var(--border));
  background: color-mix(in srgb, var(--blue) 9%, var(--panel-2));
  box-shadow: inset 2px 0 0 color-mix(in srgb, var(--blue) 78%, transparent);
}

.query-page-list-item strong,
.query-page-list-item small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.query-page-list-item small {
  color: var(--subtle);
  font-size: calc(11px * var(--ui-font-scale));
}

.query-form-grid,
.query-run-inputs {
  display: grid;
  gap: 8px;
}

.query-form-grid {
  grid-template-columns: minmax(0, 1fr) 112px;
}

.query-run-inputs {
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
}

.query-form-grid label,
.query-full-field,
.query-run-inputs label {
  display: flex;
  flex-direction: column;
  gap: 3px;
  color: var(--muted);
  font-size: calc(11px * var(--ui-font-scale));
}

.query-full-field {
  margin-top: 8px;
}

.query-description-field textarea {
  height: 32px;
  min-height: 32px;
}

input,
select {
  height: var(--query-control-height);
  min-width: 0;
  padding: 0 8px;
  border: 1px solid var(--border);
  border-radius: 7px;
  background-color: var(--panel-2);
  color: var(--text);
  font: inherit;
  font-size: calc(11px * var(--ui-font-scale));
}

select {
  padding-right: 26px;
}

textarea {
  min-width: 0;
  min-height: 32px;
  padding: 6px 8px;
  border: 1px solid var(--border);
  border-radius: 7px;
  background: var(--panel-2);
  color: var(--text);
  font: inherit;
  font-size: calc(11px * var(--ui-font-scale));
  resize: vertical;
  line-height: 1.4;
}

.query-sql-editor {
  height: var(--query-sql-editor-height, 260px);
  min-height: 160px;
  overflow: hidden;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: color-mix(in srgb, var(--bg-deep) 72%, var(--panel));
}

.query-sql-editor :deep(.sql-editor-shell) {
  height: 100%;
}

.query-source-switch {
  display: inline-flex;
  gap: 2px;
  padding: 2px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--panel-2);
}

.query-source-switch button {
  padding: 4px 8px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--muted);
  font-size: calc(10px * var(--ui-font-scale));
  line-height: 1.2;
  cursor: pointer;
}

.query-source-switch button.active {
  background: var(--panel);
  color: var(--text);
  box-shadow: 0 1px 4px color-mix(in srgb, var(--shadow) 25%, transparent);
}

.query-config-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  flex-wrap: wrap;
}

.query-sql-splitter {
  position: relative;
  display: flex;
  flex: 0 0 9px;
  align-items: center;
  justify-content: center;
  border-top: 1px solid var(--border);
  background: var(--panel);
  cursor: row-resize;
  outline: none;
  touch-action: none;
}

.query-sql-splitter > span {
  width: 36px;
  height: 3px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--border) 82%, var(--muted));
  transition:
    width 120ms ease,
    background 120ms ease;
}

.query-sql-splitter:hover > span,
.query-sql-splitter.dragging > span,
.query-sql-splitter:focus-visible > span {
  width: 48px;
  background: var(--blue);
}

.query-sql-splitter:focus-visible {
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--blue) 72%, transparent);
}

.query-note,
.query-sql-preview {
  margin: 6px 0 0;
  color: var(--subtle);
  font-size: calc(11px * var(--ui-font-scale));
  line-height: 1.35;
}

.query-parameter-rows {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 0;
  overflow: hidden;
  border: 1px solid var(--border);
  border-radius: 9px;
  background: var(--panel-2);
}

.query-parameter-item {
  display: flex;
  flex-direction: column;
  gap: 7px;
  width: 100%;
  min-width: 0;
  padding: 9px 10px 10px;
  border: 0;
  background: transparent;
}

.query-parameter-item + .query-parameter-item {
  border-top: 2px solid var(--border-strong);
}

.query-parameter-item-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
  padding-bottom: 6px;
  border-bottom: 1px solid color-mix(in srgb, var(--border) 76%, transparent);
}

.query-parameter-item-title {
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
}

.query-parameter-item-index {
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  border: 1px solid color-mix(in srgb, var(--blue) 28%, var(--border));
  border-radius: 7px;
  background: color-mix(in srgb, var(--blue) 9%, var(--panel));
  color: var(--blue);
  font-family: "SFMono-Regular", Consolas, "Liberation Mono", monospace;
  font-size: calc(10px * var(--ui-font-scale));
  font-weight: 800;
}

.query-parameter-item-title > div {
  display: flex;
  flex-direction: row;
  align-items: baseline;
  gap: 6px;
  min-width: 0;
}

.query-parameter-item-title > div > span {
  color: var(--subtle);
  font-size: calc(10px * var(--ui-font-scale));
  font-weight: 700;
  letter-spacing: 0.06em;
  text-transform: uppercase;
  white-space: nowrap;
}

.query-parameter-item-title code {
  overflow: hidden;
  color: var(--blue);
  font-size: calc(12px * var(--ui-font-scale));
  font-weight: 700;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.query-parameter-item-actions {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  gap: 5px;
  flex-wrap: wrap;
  justify-content: flex-end;
}

.query-parameter-type-pill {
  padding: 2px 6px;
  border: 1px solid var(--border);
  border-radius: 999px;
  background: color-mix(in srgb, var(--panel) 78%, transparent);
  color: var(--muted);
  font-size: calc(10px * var(--ui-font-scale));
  font-weight: 600;
  white-space: nowrap;
}

.query-parameter-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 8px;
  align-items: start;
}

.query-parameter-options-grid {
  display: contents;
}

.query-parameter-field {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.query-parameter-field > span {
  min-height: 16px;
  color: var(--subtle);
  font-size: calc(10px * var(--ui-font-scale));
  font-weight: 600;
  line-height: 16px;
}

.query-parameter-item input,
.query-parameter-item select {
  background-color: color-mix(in srgb, var(--panel) 90%, var(--bg-deep));
}

.query-parameter-options-panel {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  align-items: start;
  gap: 8px;
  padding: 7px 0 0;
  border-top: 1px solid color-mix(in srgb, var(--border) 72%, transparent);
  background: transparent;
}

.query-parameter-section-head {
  grid-column: 1;
  align-self: start;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
}

.query-parameter-options-grid > :first-child {
  grid-column: 2 / 3;
}

.query-parameter-options-grid > :last-child {
  grid-column: 3 / 5;
}

.query-parameter-section-head strong {
  color: var(--subtle);
  font-size: calc(10px * var(--ui-font-scale));
  font-weight: 600;
}

.query-parameter-section-head small {
  color: var(--subtle);
  font-size: calc(10px * var(--ui-font-scale));
  line-height: 1.3;
}

.query-option-column-field {
  gap: 3px;
}

.query-parameter-field-head {
  min-height: 16px;
  height: 16px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
}

.query-parameter-field-head label {
  color: var(--subtle);
  font-size: calc(10px * var(--ui-font-scale));
  font-weight: 600;
  line-height: 16px;
}

.query-option-refresh {
  height: 16px;
  padding: 0 5px;
  border: 1px solid color-mix(in srgb, var(--blue) 28%, var(--border));
  border-radius: 6px;
  background: color-mix(in srgb, var(--blue) 7%, var(--panel));
  color: var(--blue);
  font: inherit;
  font-size: calc(10px * var(--ui-font-scale));
  line-height: 14px;
  cursor: pointer;
}

.query-option-refresh:disabled {
  opacity: 0.55;
  cursor: wait;
}

.query-option-hint {
  color: var(--subtle);
  font-size: calc(10px * var(--ui-font-scale));
  line-height: 1.3;
}

.query-option-hint.error {
  color: var(--red);
}

.query-parameter-field input,
.query-parameter-field select {
  height: var(--query-control-height);
  width: 100%;
  max-width: 100%;
}

.query-required-toggle {
  height: 26px;
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 0 7px;
  border: 1px solid var(--border);
  border-radius: 999px;
  color: var(--muted);
  background: var(--panel);
  font-size: calc(10px * var(--ui-font-scale));
}

.query-required-toggle input {
  width: 14px;
  height: 14px;
  padding: 0;
  margin: 0;
  border: 0;
  background: transparent;
  accent-color: var(--blue);
}

.query-message {
  margin-top: 7px;
  padding: 7px 9px;
  border-radius: 7px;
  font-size: calc(11px * var(--ui-font-scale));
}

.query-message.error {
  border: 1px solid color-mix(in srgb, var(--red) 35%, var(--border));
  background: color-mix(in srgb, var(--red) 8%, transparent);
  color: var(--red);
}

.query-message.success {
  border: 1px solid color-mix(in srgb, var(--teal) 35%, var(--border));
  background: var(--teal-soft);
  color: var(--teal);
}

.query-result-wrap {
  margin-top: 8px;
  overflow: auto;
}

.query-empty {
  padding: 12px 10px;
  color: var(--subtle);
  text-align: center;
  font-size: calc(11px * var(--ui-font-scale));
}

.query-result-empty {
  margin-top: 7px;
  border: 1px dashed var(--border);
  border-radius: 8px;
}

@media (max-width: 1180px) {
  .query-pages-layout {
    grid-template-columns: minmax(0, 1fr);
  }

  .query-pages-layout > .query-page-list {
    border-right: 0;
    border-bottom: 1px solid var(--border);
    border-radius: 11px 11px 0 0;
  }

  .query-page-list-items {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
    max-height: none;
    padding-right: 0;
    overflow: visible;
  }

  .query-pages-main > .card:first-child {
    border-radius: 0;
  }

  .query-pages-main > .card:last-child {
    border-radius: 0 0 11px 11px;
  }
}

@media (max-width: 900px) {
  .query-form-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .query-parameter-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .query-parameter-options-panel {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .query-parameter-section-head {
    grid-column: 1 / -1;
    flex-direction: row;
    align-items: baseline;
    gap: 6px;
  }

  .query-parameter-options-grid > :first-child {
    grid-column: 1 / 2;
  }

  .query-parameter-options-grid > :last-child {
    grid-column: 2 / 3;
  }
}

@media (max-width: 720px) {
  .query-form-grid,
  .query-run-inputs,
  .query-parameter-grid {
    grid-template-columns: 1fr;
  }

  .query-parameter-options-panel {
    grid-template-columns: minmax(0, 1fr);
  }

  .query-parameter-options-grid > :first-child,
  .query-parameter-options-grid > :last-child {
    grid-column: 1 / -1;
  }

  .query-config-actions {
    align-items: flex-end;
  }
}
</style>
