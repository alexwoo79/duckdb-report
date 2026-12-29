<script setup lang="ts">
import {
  computed,
  defineAsyncComponent,
  onMounted,
  ref,
  watch,
} from "vue";
import {
  backend,
  errorMessage,
  formatNumber,
} from "../api";
import type {
  ColumnRef,
  DatabaseRef,
  ERDiagramInfo,
  QueryResult,
  SQLCompletionTable,
  TableEditorInfo,
  TableFilter,
  TableRelation,
  TableRef,
  TableStructureOperation,
  TableStructurePreview,
  TableStructureRequest,
  TableStructureResult,
  TableWriteOperation,
  TableWriteResult,
} from "../types";
import AppIcon from "./AppIcon.vue";
import ErDiagram from "./ErDiagram.vue";
import ResultGrid from "./ResultGrid.vue";

const TableWriteForm = defineAsyncComponent(
  () => import("./TableWriteForm.vue"),
);
const SqlPreview = defineAsyncComponent(
  () => import("./SqlPreview.vue"),
);

const props = defineProps<{
  tables: SQLCompletionTable[];
  databases: DatabaseRef[];
  activeTable: TableRef | null;
  scopeKey?: string;
}>();

const emit = defineEmits<{
  saved: [result: TableWriteResult];
  "schema-changed": [result: TableStructureResult];
  "select-table": [table: TableRef];
}>();

type EditorTab = "properties" | "structure" | "data" | "diagram";
type DiagramView = "fields" | "workflow";
type FieldDiagramScope = "current" | "all";

const activeTab = ref<EditorTab>("data");
const diagramView = ref<DiagramView>("fields");
const fieldDiagramScope = ref<FieldDiagramScope>("current");
const allFieldRelations = ref<TableRelation[] | null>(null);
const allFieldRelationsLoading = ref(false);
const allFieldRelationsError = ref("");
const erDiagramData = ref<ERDiagramInfo | null>(null);
const erDiagramLoading = ref(false);
const erDiagramError = ref("");
const selectedTableKey = ref("");
const info = ref<TableEditorInfo | null>(null);
const dataResult = ref<QueryResult | null>(null);
const dataRowLimit = ref(200);
const loading = ref(false);
const refreshing = ref(false);
const errorNote = ref("");
const saveNote = ref("");
const rowEditorOpen = ref(false);
const rowEditorMode = ref<TableWriteOperation>("update");
const rowEditorValues = ref<Record<string, unknown>>({});
const rowEditorFilters = ref<TableFilter[]>([]);
const structureOperation = ref<TableStructureOperation>("add_column");
const structureColumn = ref("");
const structureKeyColumns = ref<string[]>([]);
const structureNewName = ref("");
const structureType = ref("VARCHAR");
const structurePreview = ref<TableStructurePreview | null>(null);
const structureBusy = ref(false);
const structureError = ref("");
const structureConfirm = ref(false);
const propertiesPanelRef = ref<HTMLElement | null>(null);
const propertiesOverviewRef = ref<HTMLElement | null>(null);
const propertiesOverviewHeight = ref<number | null>(null);
const resizingProperties = ref(false);
const PROPERTIES_OVERVIEW_HEIGHT_KEY =
  "duckdb-report-table-properties-overview-height";
const PROPERTIES_OVERVIEW_MIN_HEIGHT = 140;
const PROPERTIES_OVERVIEW_MAX_HEIGHT = 640;
const PROPERTIES_OVERVIEW_KEYBOARD_STEP = 24;
const PROPERTIES_SPLITTER_HEIGHT = 9;
const PROPERTIES_DDL_MIN_HEIGHT = 180;
let loadVersion = 0;
let diagramLoadVersion = 0;
let allFieldRelationsVersion = 0;
let loadedAllFieldRelationsSignature = "";
let propertiesResizePointerId: number | null = null;
let propertiesResizeStartY = 0;
let propertiesResizeStartHeight = PROPERTIES_OVERVIEW_MIN_HEIGHT;

const tabs: Array<{
  id: EditorTab;
  label: string;
  icon: string;
}> = [
  { id: "properties", label: "Properties", icon: "file" },
  { id: "structure", label: "Structure", icon: "edit" },
  { id: "data", label: "Data", icon: "table" },
  { id: "diagram", label: "Diagram", icon: "workflow" },
];

const dataRowLimitOptions = [50, 100, 200, 500, 1000];

function clampPropertiesOverviewHeight(value: number): number {
  return Math.min(
    maxPropertiesOverviewHeight(),
    Math.max(PROPERTIES_OVERVIEW_MIN_HEIGHT, Math.round(value)),
  );
}

function maxPropertiesOverviewHeight(): number {
  const panel = propertiesPanelRef.value;
  if (!panel) {
    return PROPERTIES_OVERVIEW_MAX_HEIGHT;
  }
  const style = window.getComputedStyle(panel);
  const padding =
    Number.parseFloat(style.paddingTop || "0") +
    Number.parseFloat(style.paddingBottom || "0");
  const available =
    panel.clientHeight -
    padding -
    PROPERTIES_SPLITTER_HEIGHT -
    PROPERTIES_DDL_MIN_HEIGHT;
  return Math.min(
    PROPERTIES_OVERVIEW_MAX_HEIGHT,
    Math.max(PROPERTIES_OVERVIEW_MIN_HEIGHT, available),
  );
}

function persistPropertiesOverviewHeight() {
  if (propertiesOverviewHeight.value === null) return;
  try {
    window.localStorage.setItem(
      PROPERTIES_OVERVIEW_HEIGHT_KEY,
      String(propertiesOverviewHeight.value),
    );
  } catch {
    // Resizing remains available when local storage is unavailable.
  }
}

function restorePropertiesOverviewHeight() {
  try {
    const stored = Number(
      window.localStorage.getItem(PROPERTIES_OVERVIEW_HEIGHT_KEY),
    );
    if (Number.isFinite(stored) && stored > 0) {
      propertiesOverviewHeight.value = Math.min(
        PROPERTIES_OVERVIEW_MAX_HEIGHT,
        Math.max(PROPERTIES_OVERVIEW_MIN_HEIGHT, Math.round(stored)),
      );
    }
  } catch {
    propertiesOverviewHeight.value = null;
  }
}

function beginPropertiesResize(event: PointerEvent) {
  const handle = event.currentTarget;
  if (event.button !== 0 || !(handle instanceof HTMLElement)) return;
  event.preventDefault();
  handle.setPointerCapture(event.pointerId);
  const currentHeight =
    propertiesOverviewRef.value?.getBoundingClientRect().height ??
    PROPERTIES_OVERVIEW_MIN_HEIGHT;
  propertiesResizePointerId = event.pointerId;
  propertiesResizeStartY = event.clientY;
  propertiesOverviewHeight.value =
    clampPropertiesOverviewHeight(currentHeight);
  propertiesResizeStartHeight = propertiesOverviewHeight.value;
  resizingProperties.value = true;
}

function updatePropertiesResize(event: PointerEvent) {
  if (propertiesResizePointerId !== event.pointerId) return;
  propertiesOverviewHeight.value = clampPropertiesOverviewHeight(
    propertiesResizeStartHeight + event.clientY - propertiesResizeStartY,
  );
}

function finishPropertiesResize(event: PointerEvent) {
  if (propertiesResizePointerId !== event.pointerId) return;
  const handle = event.currentTarget;
  if (
    handle instanceof HTMLElement &&
    handle.hasPointerCapture(event.pointerId)
  ) {
    handle.releasePointerCapture(event.pointerId);
  }
  propertiesResizePointerId = null;
  resizingProperties.value = false;
  persistPropertiesOverviewHeight();
}

function onPropertiesResizeKeydown(event: KeyboardEvent) {
  let next =
    propertiesOverviewHeight.value ??
    propertiesOverviewRef.value?.getBoundingClientRect().height ??
    PROPERTIES_OVERVIEW_MIN_HEIGHT;
  switch (event.key) {
    case "ArrowUp":
      next -= PROPERTIES_OVERVIEW_KEYBOARD_STEP;
      break;
    case "ArrowDown":
      next += PROPERTIES_OVERVIEW_KEYBOARD_STEP;
      break;
    case "Home":
      next = PROPERTIES_OVERVIEW_MIN_HEIGHT;
      break;
    case "End":
      next = maxPropertiesOverviewHeight();
      break;
    default:
      return;
  }
  event.preventDefault();
  propertiesOverviewHeight.value = clampPropertiesOverviewHeight(next);
  persistPropertiesOverviewHeight();
}

const structureOperations: Array<{
  value: TableStructureOperation;
  label: string;
  description: string;
  category: "字段操作" | "约束与默认值" | "表操作";
  destructive?: boolean;
}> = [
  {
    value: "add_column",
    label: "添加字段",
    description: "向表末尾增加一个字段。",
    category: "字段操作",
  },
  {
    value: "rename_column",
    label: "重命名字段",
    description: "修改字段名，已有数据保留。",
    category: "字段操作",
  },
  {
    value: "alter_column_type",
    label: "修改字段类型",
    description: "将现有值转换到另一个 DuckDB 类型。",
    category: "字段操作",
  },
  {
    value: "drop_column",
    label: "删除字段",
    description: "永久删除字段及其数据。",
    category: "字段操作",
    destructive: true,
  },
  {
    value: "set_not_null",
    label: "设为 NOT NULL",
    description: "禁止该字段写入 NULL。",
    category: "约束与默认值",
  },
  {
    value: "drop_not_null",
    label: "移除 NOT NULL",
    description: "允许该字段写入 NULL。",
    category: "约束与默认值",
  },
  {
    value: "drop_default",
    label: "删除默认值",
    description: "后续新增行不再自动使用默认值。",
    category: "约束与默认值",
  },
  {
    value: "rename_table",
    label: "重命名表",
    description: "修改表名，已有数据和字段保留。",
    category: "表操作",
  },
  {
    value: "add_primary_key",
    label: "添加主键",
    description: "在一个或多个字段上建立 PRIMARY KEY 约束。",
    category: "约束与默认值",
  },
  {
    value: "add_unique_key",
    label: "添加唯一键",
    description: "在一个或多个字段上建立 UNIQUE 约束。",
    category: "约束与默认值",
  },
];

const selectedTable = computed(
  () =>
    props.tables.find(
      (table) => tableKey(table) === selectedTableKey.value,
    ) ?? null,
);

const selectedName = computed(() => {
  const table = info.value?.table ?? selectedTable.value;
  return table ? tableLabel(table) : "未选择数据表";
});

const hasStableKey = computed(
  () => Boolean(info.value?.keyColumns.length && info.value.keyType),
);

const editableRows = computed(
  () => Boolean(info.value?.writable && hasStableKey.value),
);

const fieldDiagramInfo = computed<TableEditorInfo | null>(() => {
  return info.value;
});

const fieldRelationCatalog = computed(
  () => info.value?.table.catalog ?? selectedTable.value?.catalog ?? "",
);

const allFieldRelationTables = computed(() =>
  props.tables
    .filter(
      (table) =>
        !/VIEW/i.test(table.type ?? "") &&
        (!fieldRelationCatalog.value ||
          table.catalog === fieldRelationCatalog.value),
    )
    .sort((left, right) => tableKey(left).localeCompare(tableKey(right))),
);

const allFieldRelationSignature = computed(() =>
  [
    props.scopeKey ?? "",
    fieldRelationCatalog.value,
    ...allFieldRelationTables.value.map((table) => tableKey(table)),
  ].join("|"),
);

const workflowDiagramInfo = computed<TableEditorInfo>(() => {
  const scope = info.value?.table ?? selectedTable.value;
  const fallbackTable: TableRef = scope
    ? {
        ...scope,
        name: "ER_DIAGRAM",
        type: "TABLE",
      }
    : {
        catalog: "",
        schema: "",
        name: "ER_DIAGRAM",
        type: "TABLE",
      };
  const data = erDiagramData.value;
  return {
    table: data?.table ?? fallbackTable,
    columns: [],
    keys: [],
    keyColumns: [],
    keyType: "",
    writable: false,
    estimatedRows: 0,
    columnCount: 0,
    indexCount: 0,
    comment: "",
    sql: "",
    relations: (data?.relations ?? []).map((relation) => ({
      ...relation,
      sourceColumns: [],
      targetColumns: [],
    })),
  };
});

const activeDiagramInfo = computed<TableEditorInfo | null>(() =>
  diagramView.value === "workflow"
    ? workflowDiagramInfo.value
    : fieldDiagramInfo.value,
);

const currentDiagramLoading = computed(
  () => diagramView.value === "workflow" && erDiagramLoading.value,
);

const currentDiagramHasData = computed(
  () => diagramView.value !== "workflow" || Boolean(erDiagramData.value),
);

const currentDiagramError = computed(
  () => diagramView.value === "workflow" && erDiagramError.value,
);

const currentDiagramErrorTitle = "整体流程加载失败";

const diagramEmptyTitle = computed(() => {
  if (diagramView.value === "fields") return "";
  if (erDiagramData.value && !erDiagramData.value.available) {
    return "尚未构造 ER_DIAGRAM";
  }
  if (
    erDiagramData.value?.available &&
    erDiagramData.value.relations.length === 0
  ) {
    return "ER_DIAGRAM 暂无关系";
  }
  return "";
});

const diagramEmptyDescription = computed(() => {
  if (diagramView.value === "fields") return "";
  if (erDiagramData.value && !erDiagramData.value.available) {
    return "在当前数据库创建符合约定的 ER_DIAGRAM 关系表后，这里会按来源 → 目标展示整体流程与层次。";
  }
  if (
    erDiagramData.value?.available &&
    erDiagramData.value.relations.length === 0
  ) {
    return "ER_DIAGRAM 已经存在，但还没有可展示的逻辑关系记录。";
  }
  return "";
});

const keyLabel = computed(() => {
  if (!info.value?.keyColumns.length) return "None";
  return `${info.value.keyType} (${info.value.keyColumns.join(", ")})`;
});

const selectedStructureOperation = computed(
  () =>
    structureOperations.find(
      (operation) => operation.value === structureOperation.value,
    ) ?? structureOperations[0],
);

const structureOperationGroups = computed(() =>
  (["字段操作", "约束与默认值", "表操作"] as const).map((label) => ({
    label,
    operations: structureOperations.filter(
      (operation) => operation.category === label,
    ),
  })),
);

const structureConfigHint = computed(() => {
  switch (structureOperation.value) {
    case "add_column":
      return "填写新字段名和目标类型";
    case "rename_column":
      return "选择原字段，再填写新字段名";
    case "alter_column_type":
      return "选择字段后会自动带入当前类型";
    case "rename_table":
      return "填写新的表名";
    case "add_primary_key":
    case "add_unique_key":
      return "选择组成键的字段";
    default:
      return "选择要修改的字段";
  }
});

function structureOperationDisabled(
  operation: (typeof structureOperations)[number],
): boolean {
  if (!info.value) return true;
  if (operation.value === "drop_column" && info.value.columns.length <= 1) {
    return true;
  }
  return (
    operation.value === "add_primary_key" &&
    info.value.keys.some((key) => key.type === "PRIMARY KEY")
  );
}

function syncStructureColumnDefaults() {
  if (structureOperation.value !== "alter_column_type") return;
  const column = info.value?.columns.find(
    (candidate) => candidate.name === structureColumn.value,
  );
  if (column) {
    structureType.value = column.type;
  }
}

const structureNeedsColumn = computed(
  () =>
    structureOperation.value !== "rename_table" &&
    structureOperation.value !== "add_column" &&
    structureOperation.value !== "add_primary_key" &&
    structureOperation.value !== "add_unique_key",
);

const structureNeedsKeyColumns = computed(
  () =>
    structureOperation.value === "add_primary_key" ||
    structureOperation.value === "add_unique_key",
);

const structureNeedsNewName = computed(
  () =>
    structureOperation.value === "rename_table" ||
    structureOperation.value === "rename_column",
);

const structureNeedsType = computed(
  () =>
    structureOperation.value === "add_column" ||
    structureOperation.value === "alter_column_type",
);

const structureReady = computed(() => {
  if (!info.value?.writable) return false;
  if (structureOperation.value === "rename_table") {
    return structureNewName.value.trim().length > 0;
  }
  if (structureOperation.value === "add_column") {
    return (
      structureColumn.value.trim().length > 0 &&
      structureType.value.trim().length > 0
    );
  }
  if (structureNeedsKeyColumns.value) {
    return structureKeyColumns.value.length > 0;
  }
  if (!structureColumn.value) return false;
  if (structureNeedsNewName.value) {
    return structureNewName.value.trim().length > 0;
  }
  if (structureNeedsType.value) {
    return structureType.value.trim().length > 0;
  }
  return true;
});

watch(
  () => [props.activeTable, props.tables] as const,
  () => {
    if (
      props.activeTable &&
      props.tables.some(
        (table) => tableKey(table) === tableKey(props.activeTable!),
      )
    ) {
      selectedTableKey.value = tableKey(props.activeTable);
      return;
    }
    if (
      !selectedTableKey.value ||
      !props.tables.some(
        (table) => tableKey(table) === selectedTableKey.value,
      )
    ) {
      selectedTableKey.value = props.tables[0]
        ? tableKey(props.tables[0])
        : "";
    }
  },
  { immediate: true },
);

watch(
  selectedTableKey,
  () => {
    const table = selectedTable.value;
    if (!table) return;
    diagramLoadVersion += 1;
    erDiagramData.value = null;
    erDiagramError.value = "";
    erDiagramLoading.value = false;
    emit("select-table", table);
    void loadSelectedTable();
  },
  { immediate: true },
);

watch(allFieldRelationSignature, () => {
  loadedAllFieldRelationsSignature = "";
  allFieldRelations.value = null;
  allFieldRelationsError.value = "";
  allFieldRelationsLoading.value = false;
  if (
    activeTab.value === "diagram" &&
    diagramView.value === "fields" &&
    fieldDiagramScope.value === "all"
  ) {
    void loadAllFieldRelations();
  }
});

watch(
  [activeTab, diagramView, selectedTableKey],
  ([tab, view]) => {
    if (tab !== "diagram") return;
    if (view === "workflow") {
      void loadWorkflowDiagram();
    } else if (
      fieldDiagramScope.value === "all" &&
      allFieldRelations.value === null
    ) {
      void loadAllFieldRelations();
    }
  },
);

watch(
  [
    structureOperation,
    structureColumn,
    structureKeyColumns,
    structureNewName,
    structureType,
  ],
  () => {
    structurePreview.value = null;
    structureConfirm.value = false;
    structureError.value = "";
  },
  { deep: true },
);

watch(structureOperation, () => {
  structureNewName.value = "";
  structureKeyColumns.value = [];
  if (
    structureNeedsColumn.value &&
    !info.value?.columns.some(
      (column) => column.name === structureColumn.value,
    )
  ) {
    structureColumn.value = info.value?.columns[0]?.name ?? "";
  }
  if (structureOperation.value === "alter_column_type") {
    const column = info.value?.columns.find(
      (candidate) => candidate.name === structureColumn.value,
    );
    structureType.value = column?.type ?? "VARCHAR";
  } else if (structureNeedsType.value) {
    structureType.value = "VARCHAR";
  }
});

watch(info, () => {
  structureKeyColumns.value = structureKeyColumns.value.filter((name) =>
    info.value?.columns.some((column) => column.name === name),
  );
  if (
    structureNeedsColumn.value &&
    !info.value?.columns.some(
      (column) => column.name === structureColumn.value,
    )
  ) {
    structureColumn.value = info.value?.columns[0]?.name ?? "";
  }
  syncStructureColumnDefaults();
});

function tableKey(
  table: Pick<TableRef, "catalog" | "schema" | "name">,
) {
  return `${table.catalog}\u0000${table.schema}\u0000${table.name}`;
}

function tableLabel(table: Pick<TableRef, "catalog" | "schema" | "name">) {
  return `${table.catalog}.${table.schema}.${table.name}`;
}

function quoteIdentifier(value: string) {
  return `"${value.replaceAll('"', '""')}"`;
}

function selectStatement(table: TableRef, limit = dataRowLimit.value) {
  const qualified = [table.catalog, table.schema, table.name]
    .map(quoteIdentifier)
    .join(".");
  return `SELECT *\nFROM ${qualified}\nLIMIT ${limit};`;
}

async function loadSelectedTable() {
  const table = selectedTable.value;
  if (!table) {
    info.value = null;
    dataResult.value = null;
    return;
  }
  const version = ++loadVersion;
  loading.value = true;
  errorNote.value = "";
  saveNote.value = "";
  structurePreview.value = null;
  structureConfirm.value = false;
  structureError.value = "";
  try {
    const [details, result] = await Promise.all([
      backend().LoadTableEditorInfo(table),
      backend().RunSQL(
        selectStatement(table),
        dataRowLimit.value,
        "",
      ),
    ]);
    if (version !== loadVersion) return;
    info.value = details;
    dataResult.value = result;
  } catch (error) {
    if (version !== loadVersion) return;
    info.value = null;
    dataResult.value = null;
    errorNote.value = errorMessage(error);
  } finally {
    if (version === loadVersion) loading.value = false;
  }
}

async function loadWorkflowDiagram() {
  const scope = selectedTable.value ?? info.value?.table;
  if (!scope) {
    erDiagramData.value = null;
    return;
  }
  const version = ++diagramLoadVersion;
  erDiagramLoading.value = true;
  erDiagramError.value = "";
  try {
    const result = await backend().LoadERDiagramInfo(scope);
    if (version !== diagramLoadVersion) return;
    erDiagramData.value = result ?? {
      available: false,
      table: {
        ...scope,
        name: "ER_DIAGRAM",
        type: "TABLE",
      },
      relations: [],
    };
  } catch (error) {
    if (version !== diagramLoadVersion) return;
    erDiagramData.value = null;
    erDiagramError.value = errorMessage(error);
  } finally {
    if (version === diagramLoadVersion) {
      erDiagramLoading.value = false;
    }
  }
}

function relationIdentity(relation: TableRelation) {
  return [
    relation.source.catalog,
    relation.source.schema,
    relation.source.name,
    relation.name,
    relation.sourceColumns.join("\u001f"),
    relation.target.catalog,
    relation.target.schema,
    relation.target.name,
    relation.targetColumns.join("\u001f"),
  ].join("\u0000");
}

async function loadAllFieldRelations(force = false) {
  const signature = allFieldRelationSignature.value;
  if (
    !force &&
    allFieldRelations.value !== null &&
    loadedAllFieldRelationsSignature === signature
  ) {
    return;
  }
  const version = ++allFieldRelationsVersion;
  allFieldRelationsLoading.value = true;
  allFieldRelationsError.value = "";
  const tables = allFieldRelationTables.value;
  if (tables.length === 0) {
    allFieldRelations.value = [];
    loadedAllFieldRelationsSignature = signature;
    allFieldRelationsLoading.value = false;
    return;
  }
  try {
    const currentInfo = info.value;
    const results = await Promise.allSettled(
      tables.map((table) =>
        currentInfo &&
        tableKey(currentInfo.table) === tableKey(table)
          ? Promise.resolve(currentInfo)
          : backend().LoadTableEditorInfo(table),
      ),
    );
    if (version !== allFieldRelationsVersion) return;

    const seen = new Set<string>();
    const relations: TableRelation[] = [];
    let failed = 0;
    let firstError = "";
    for (const result of results) {
      if (result.status === "rejected") {
        failed += 1;
        if (!firstError) firstError = errorMessage(result.reason);
        continue;
      }
      for (const relation of result.value.relations) {
        if (
          fieldRelationCatalog.value &&
          (relation.source.catalog !== fieldRelationCatalog.value ||
            relation.target.catalog !== fieldRelationCatalog.value)
        ) {
          continue;
        }
        const key = relationIdentity(relation);
        if (seen.has(key)) continue;
        seen.add(key);
        relations.push({
          ...relation,
          direction: "outgoing",
        });
      }
    }
    relations.sort((left, right) =>
      relationIdentity(left).localeCompare(relationIdentity(right)),
    );
    if (failed === tables.length) {
      allFieldRelations.value = null;
      allFieldRelationsError.value =
        `全库字段关系加载失败：${firstError || "无法读取表元数据"}`;
      return;
    }
    allFieldRelations.value = relations;
    loadedAllFieldRelationsSignature = signature;
    allFieldRelationsError.value =
      failed > 0 ? `${failed} 张表的外键信息读取失败` : "";
  } catch (error) {
    if (version !== allFieldRelationsVersion) return;
    allFieldRelations.value = null;
    allFieldRelationsError.value = `全库字段关系加载失败：${errorMessage(error)}`;
  } finally {
    if (version === allFieldRelationsVersion) {
      allFieldRelationsLoading.value = false;
    }
  }
}

function changeFieldDiagramScope(scope: FieldDiagramScope) {
  fieldDiagramScope.value = scope;
  if (scope === "all") {
    void loadAllFieldRelations();
    return;
  }
  allFieldRelationsVersion += 1;
  allFieldRelationsLoading.value = false;
}

async function refreshCurrentView() {
  if (activeTab.value === "diagram" && diagramView.value === "workflow") {
    await loadWorkflowDiagram();
    return;
  }
  if (
    activeTab.value === "diagram" &&
    diagramView.value === "fields" &&
    fieldDiagramScope.value === "all"
  ) {
    await loadAllFieldRelations(true);
    return;
  }
  await loadSelectedTable();
}

async function refreshData() {
  const table = selectedTable.value;
  if (!table || refreshing.value) return;
  refreshing.value = true;
  errorNote.value = "";
  try {
    dataResult.value = await backend().RunSQL(
      selectStatement(table),
      dataRowLimit.value,
      "",
    );
  } catch (error) {
    errorNote.value = errorMessage(error);
  } finally {
    refreshing.value = false;
  }
}

function structureRequest(): TableStructureRequest | null {
  const table = info.value?.table ?? selectedTable.value;
  if (!table) return null;
  return {
    operation: structureOperation.value,
    table,
    column: structureColumn.value.trim(),
    columns: [...structureKeyColumns.value],
    newName: structureNewName.value.trim(),
    columnType: structureType.value.trim(),
  };
}

async function previewStructureChange() {
  const request = structureRequest();
  if (!request || !structureReady.value || structureBusy.value) return;
  structureBusy.value = true;
  structureError.value = "";
  structureConfirm.value = false;
  try {
    structurePreview.value =
      await backend().PreviewTableStructure(request);
  } catch (error) {
    structurePreview.value = null;
    structureError.value = errorMessage(error);
  } finally {
    structureBusy.value = false;
  }
}

function requestStructureExecution() {
  if (!structurePreview.value || !structureReady.value) return;
  structureConfirm.value = true;
}

async function executeStructureChange() {
  const request = structureRequest();
  if (
    !request ||
    !structurePreview.value ||
    !structureConfirm.value ||
    structureBusy.value
  ) {
    return;
  }
  structureBusy.value = true;
  structureError.value = "";
  try {
    const result = await backend().AlterTableStructure(request);
    structurePreview.value = null;
    structureConfirm.value = false;
    structureNewName.value = "";
    saveNote.value = "表结构已更新";
    emit("schema-changed", result);
    info.value = await backend().LoadTableEditorInfo(result.table);
    dataResult.value = await backend().RunSQL(
      selectStatement(result.table),
      dataRowLimit.value,
      "",
    );
  } catch (error) {
    structureError.value = errorMessage(error);
  } finally {
    structureBusy.value = false;
  }
}

function defaultFilterValue(
  columnName: string,
  value: unknown,
): TableFilter {
  return {
    column: columnName,
    operator: value === null ? "is_null" : "eq",
    value: value === null ? "" : String(value),
  };
}

function openInsertEditor() {
  rowEditorMode.value = "insert";
  rowEditorValues.value = {};
  rowEditorFilters.value = [];
  rowEditorOpen.value = true;
}

function openRowEditor(row: unknown[]) {
  const details = info.value;
  if (!details || !editableRows.value || !dataResult.value) return;
  const values: Record<string, unknown> = {};
  for (let index = 0; index < dataResult.value.columns.length; index += 1) {
    values[dataResult.value.columns[index]] = row[index];
  }
  rowEditorValues.value = values;
  rowEditorFilters.value = details.keyColumns.map((column) =>
    defaultFilterValue(column, values[column]),
  );
  rowEditorMode.value = "update";
  rowEditorOpen.value = true;
}

async function handleSaved(result: TableWriteResult) {
  rowEditorOpen.value = false;
  activeTab.value = "data";
  saveNote.value = `${result.operation === "insert" ? "新增" : "更新"}成功，受影响 ${result.rowsAffected} 行`;
  emit("saved", result);
  await refreshData();
}

function columnPosition(column: ColumnRef) {
  return (
    info.value?.columns.findIndex((item) => item.name === column.name) ?? -1
  ) + 1;
}

onMounted(restorePropertiesOverviewHeight);

</script>

<template>
  <section class="view-panel table-editor-view">
    <div class="page-head compact-head">
      <div>
        <span class="eyebrow">TABLE EDITOR</span>
        <h1>表数据工作台</h1>
      </div>
      <div class="page-actions">
        <select
          v-model="selectedTableKey"
          class="select-control table-editor-picker"
          aria-label="选择数据表"
        >
          <option v-if="tables.length === 0" value="">无可编辑表</option>
          <option
            v-for="table in tables"
            :key="tableKey(table)"
            :value="tableKey(table)"
          >
            {{ tableLabel(table) }}
          </option>
        </select>
        <button
          class="ghost-button"
          :disabled="loading || currentDiagramLoading || !selectedTable"
          @click="refreshCurrentView"
        >
          <AppIcon name="refresh" :size="14" />
          {{ currentDiagramLoading ? "刷新中…" : "刷新" }}
        </button>
        <button
          class="primary-button"
          :disabled="loading || !info?.writable"
          @click="openInsertEditor"
        >
          <AppIcon name="plus" :size="14" />
          新增记录
        </button>
      </div>
    </div>

    <div v-if="tables.length === 0" class="table-editor-empty">
      <AppIcon name="database" :size="34" />
      <strong>尚未接入数据表</strong>
      <p>导入 CSV、Excel、Parquet 或连接 DuckDB 后，可在这里浏览和编辑表。</p>
    </div>

    <div v-else class="table-editor-shell">
      <header class="table-editor-identity">
        <div class="table-editor-name">
          <div class="editor-table-icon">
            <AppIcon name="table" :size="18" />
          </div>
          <div>
            <span class="eyebrow">CURRENT TABLE</span>
            <h2>{{ selectedName }}</h2>
          </div>
        </div>
        <div class="table-editor-badges">
          <span>{{ info?.table.type || selectedTable?.type }}</span>
          <span v-if="info?.keyType" class="key-badge">{{ keyLabel }}</span>
          <span v-else class="warning-badge">无稳定行键</span>
          <span v-if="info && !info.writable" class="readonly-badge">READ ONLY</span>
        </div>
      </header>

      <div class="table-editor-tabs" role="tablist" aria-label="表编辑器视图">
        <button
          v-for="tab in tabs"
          :key="tab.id"
          type="button"
          role="tab"
          :aria-selected="activeTab === tab.id"
          :class="{ active: activeTab === tab.id }"
          @click="activeTab = tab.id"
        >
          <AppIcon :name="tab.icon" :size="14" />
          {{ tab.label }}
        </button>
      </div>

      <div v-if="errorNote" class="table-editor-error">
        <strong>表加载失败</strong>
        <span>{{ errorNote }}</span>
      </div>
      <div v-else-if="loading && !info" class="table-editor-loading">
        <div class="duck-loader compact"><span></span><span></span><span></span></div>
        <p>正在读取表结构与数据…</p>
      </div>

      <div v-else-if="info" class="table-editor-tab-body">
        <div
          v-if="activeTab === 'properties'"
          ref="propertiesPanelRef"
          class="properties-panel"
          :class="{ 'is-resizing-properties': resizingProperties }"
          :style="
            propertiesOverviewHeight === null
              ? undefined
              : {
                  '--properties-overview-height': `${propertiesOverviewHeight}px`,
                }
          "
        >
          <div ref="propertiesOverviewRef" class="properties-overview">
            <div class="property-card-grid">
              <article class="property-card">
                <span>Database</span>
                <strong>{{ info.table.catalog }}</strong>
                <small>{{ info.writable ? "Writable" : "Read only" }}</small>
              </article>
              <article class="property-card">
                <span>Schema</span>
                <strong>{{ info.table.schema }}</strong>
                <small>{{ info.table.type }}</small>
              </article>
              <article class="property-card">
                <span>Estimated rows</span>
                <strong>{{ formatNumber(info.estimatedRows) }}</strong>
                <small>DuckDB metadata estimate</small>
              </article>
              <article class="property-card">
                <span>Columns</span>
                <strong>{{ formatNumber(info.columnCount) }}</strong>
                <small>{{ info.indexCount }} indexes</small>
              </article>
              <article class="property-card wide">
                <span>Row identity</span>
                <strong>{{ keyLabel }}</strong>
                <small>
                  {{
                    hasStableKey
                      ? "行编辑使用该键生成更新条件"
                      : "没有主键或非空唯一键，行首更新按钮将保持禁用"
                  }}
                </small>
              </article>
            </div>

            <section v-if="info.comment" class="editor-property-section">
              <div class="editor-section-title">
                <span class="eyebrow">COMMENT</span>
                <h3>表说明</h3>
              </div>
              <p class="table-comment">{{ info.comment }}</p>
            </section>

            <section class="editor-property-section">
              <div class="editor-section-title">
                <span class="eyebrow">COLUMNS</span>
                <h3>字段结构</h3>
                <span>{{ info.columns.length }} 列</span>
              </div>
              <div class="property-table-scroll">
                <table class="property-table">
                  <thead>
                    <tr>
                      <th>#</th>
                      <th>字段</th>
                      <th>类型</th>
                      <th>可空</th>
                      <th>键</th>
                      <th>默认值</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="column in info.columns" :key="column.name">
                      <td>{{ columnPosition(column) }}</td>
                      <td><code>{{ column.name }}</code></td>
                      <td><span class="type-chip">{{ column.type }}</span></td>
                      <td>{{ column.nullable ? "YES" : "NO" }}</td>
                      <td>
                        <span
                          v-if="info.keys.some((key) => key.columns.includes(column.name))"
                          class="key-chip"
                        >KEY</span>
                        <span v-else class="muted-value">—</span>
                      </td>
                      <td>
                        <code class="default-value">{{ column.defaultValue || "—" }}</code>
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </section>
          </div>

          <div
            class="properties-splitter"
            :class="{ dragging: resizingProperties }"
            role="separator"
            aria-label="调整字段结构与表定义区域高度"
            aria-orientation="horizontal"
            :aria-valuemin="PROPERTIES_OVERVIEW_MIN_HEIGHT"
            :aria-valuemax="PROPERTIES_OVERVIEW_MAX_HEIGHT"
            :aria-valuenow="
              propertiesOverviewHeight === null
                ? undefined
                : Math.round(propertiesOverviewHeight)
            "
            tabindex="0"
            @pointerdown="beginPropertiesResize"
            @pointermove="updatePropertiesResize"
            @pointerup="finishPropertiesResize"
            @pointercancel="finishPropertiesResize"
            @keydown="onPropertiesResizeKeydown"
          >
            <span aria-hidden="true"></span>
          </div>

          <section class="editor-property-section ddl-property-section">
            <div class="editor-section-title">
              <span class="eyebrow">DDL</span>
              <h3>定义</h3>
            </div>
            <div class="ddl-preview-frame">
              <SqlPreview
                :sql="info.sql"
                empty-text="DuckDB 未返回该对象的 DDL。"
                aria-label="表定义 DDL"
                fill-height
              />
            </div>
          </section>
        </div>

        <div v-else-if="activeTab === 'structure'" class="structure-panel">
          <div class="structure-head">
            <div>
              <span class="eyebrow">SCHEMA CHANGE</span>
              <h3>编辑表结构</h3>
              <p>每次只执行一个明确的 ALTER TABLE 操作。DDL 会先预览，再要求确认。</p>
            </div>
            <span class="structure-safety-badge">
              <AppIcon name="database" :size="13" />
              Explicit DDL
            </span>
          </div>

          <div v-if="!info.writable" class="structure-blocked">
            <AppIcon name="database" :size="24" />
            <strong>结构编辑不可用</strong>
            <p>当前对象是视图，或所在数据库为只读。</p>
          </div>

          <template v-else>
            <div class="structure-workbench">
              <div class="structure-flow">
                <section class="structure-step">
                  <header class="structure-step-head">
                    <span class="structure-step-number">1</span>
                    <div>
                      <strong>选择操作</strong>
                      <small>{{ selectedStructureOperation.description }}</small>
                    </div>
                    <span
                      v-if="selectedStructureOperation.destructive"
                      class="structure-risk-badge"
                    >
                      破坏性操作
                    </span>
                  </header>
                  <label class="form-field structure-operation-field">
                    <span>结构操作</span>
                    <select v-model="structureOperation">
                      <optgroup
                        v-for="group in structureOperationGroups"
                        :key="group.label"
                        :label="group.label"
                      >
                        <option
                          v-for="operation in group.operations"
                          :key="operation.value"
                          :value="operation.value"
                          :disabled="structureOperationDisabled(operation)"
                        >
                          {{ operation.label }}
                        </option>
                      </optgroup>
                    </select>
                  </label>
                </section>

                <section class="structure-step">
                  <header class="structure-step-head">
                    <span class="structure-step-number">2</span>
                    <div>
                      <strong>配置参数</strong>
                      <small>{{ structureConfigHint }}</small>
                    </div>
                  </header>
                  <form
                    class="structure-form"
                    @submit.prevent="previewStructureChange"
                  >
                    <label
                      v-if="structureOperation === 'add_column'"
                      class="form-field"
                    >
                      <span>新字段名</span>
                      <input
                        v-model="structureColumn"
                        type="text"
                        placeholder="例如 customer_note"
                        autocomplete="off"
                      />
                    </label>

                    <label
                      v-else-if="structureNeedsColumn"
                      class="form-field"
                    >
                      <span>字段</span>
                      <select
                        v-model="structureColumn"
                        @change="syncStructureColumnDefaults"
                      >
                        <option
                          v-for="column in info.columns"
                          :key="column.name"
                          :value="column.name"
                        >
                          {{ column.name }} · {{ column.type }}
                        </option>
                      </select>
                    </label>

                    <label v-if="structureNeedsNewName" class="form-field">
                      <span>{{ structureOperation === "rename_table" ? "新表名" : "新字段名" }}</span>
                      <input
                        v-model="structureNewName"
                        type="text"
                        placeholder="输入新的名称"
                        autocomplete="off"
                      />
                    </label>

                    <label v-if="structureNeedsType" class="form-field">
                      <span>DuckDB 类型</span>
                      <input
                        v-model="structureType"
                        type="text"
                        placeholder="VARCHAR / BIGINT / DECIMAL(18,2)"
                        autocomplete="off"
                      />
                    </label>

                    <fieldset
                      v-if="structureNeedsKeyColumns"
                      class="structure-key-columns"
                    >
                      <legend>键字段</legend>
                      <label
                        v-for="column in info.columns"
                        :key="column.name"
                        :class="{ selected: structureKeyColumns.includes(column.name) }"
                      >
                        <input
                          v-model="structureKeyColumns"
                          type="checkbox"
                          :value="column.name"
                        />
                        <span>
                          <strong>{{ column.name }}</strong>
                          <code>{{ column.type }}</code>
                        </span>
                      </label>
                    </fieldset>

                    <div class="structure-form-actions">
                      <p>先检查生成的 DDL，确认无误后再执行。</p>
                      <button
                        type="submit"
                        class="secondary-button"
                        :disabled="!structureReady || structureBusy"
                      >
                        <AppIcon name="search" :size="14" />
                        {{ structureBusy ? "正在检查…" : "检查 DDL" }}
                      </button>
                    </div>
                  </form>
                </section>

                <section
                  v-if="structurePreview"
                  class="structure-step structure-preview-step"
                >
                  <header class="structure-step-head">
                    <span class="structure-step-number">3</span>
                    <div>
                      <strong>检查并执行</strong>
                      <small>确认 DDL 和风险提示后再写入 DuckDB</small>
                    </div>
                    <code class="structure-preview-operation">
                      {{ structurePreview.operation }}
                    </code>
                  </header>
                  <SqlPreview
                    :sql="structurePreview.sql"
                    aria-label="即将执行的结构变更 DDL"
                  />

                  <div
                    v-if="structurePreview.warnings.length"
                    class="structure-warnings"
                  >
                    <strong>执行前注意</strong>
                    <ul>
                      <li
                        v-for="warning in structurePreview.warnings"
                        :key="warning"
                      >
                        {{ warning }}
                      </li>
                    </ul>
                  </div>

                  <div v-if="structureConfirm" class="structure-confirm">
                    <div>
                      <strong>确认修改表结构？</strong>
                      <p>该操作会立即写入 DuckDB，并刷新表元数据。</p>
                    </div>
                    <div class="modal-action-group">
                      <button
                        type="button"
                        class="ghost-button"
                        :disabled="structureBusy"
                        @click="structureConfirm = false"
                      >
                        返回检查
                      </button>
                      <button
                        type="button"
                        :class="selectedStructureOperation.destructive ? 'danger-button' : 'primary-button'"
                        :disabled="structureBusy"
                        @click="executeStructureChange"
                      >
                        {{ structureBusy ? "正在执行…" : "确认执行" }}
                      </button>
                    </div>
                  </div>
                  <div v-else class="structure-execute-row">
                    <span>DDL 已生成，确认后将立即执行。</span>
                    <button
                      type="button"
                      :class="selectedStructureOperation.destructive ? 'danger-button' : 'primary-button'"
                      :disabled="structureBusy"
                      @click="requestStructureExecution"
                    >
                      准备执行
                    </button>
                  </div>
                </section>

                <div v-if="structureError" class="structure-error">
                  {{ structureError }}
                </div>
              </div>

              <aside class="structure-context">
                <section class="structure-existing-keys">
                  <div class="structure-existing-keys-head">
                    <div>
                      <span class="eyebrow">KEY CONSTRAINTS</span>
                      <h3>现有键</h3>
                    </div>
                    <span>{{ info.keys.length }} 个</span>
                  </div>
                  <div v-if="info.keys.length" class="structure-key-list">
                    <article v-for="key in info.keys" :key="key.name">
                      <span>{{ key.type }}</span>
                      <strong>{{ key.columns.join(" + ") }}</strong>
                      <code>{{ key.name }}</code>
                    </article>
                  </div>
                  <p v-else>当前表没有主键或唯一键。</p>
                  <small>已有主键或唯一约束不能通过 ALTER TABLE 删除，这里只提供新增键。</small>
                </section>

                <div class="structure-snapshot-note">
                  <AppIcon name="download" :size="15" />
                  <div>
                    <strong>需要回退保障？</strong>
                    <p>删列或改类型前，可先从左侧工作区“导出数据库”保存快照。</p>
                  </div>
                </div>
              </aside>
            </div>
          </template>
        </div>

        <div v-else-if="activeTab === 'data'" class="data-panel">
          <div class="data-toolbar">
            <div>
              <span class="eyebrow">TABLE DATA</span>
              <strong>
                {{ formatNumber(dataResult?.rowCount ?? 0) }} 行 ·
                {{ formatNumber(dataResult?.columns.length ?? 0) }} 列
              </strong>
            </div>
            <div class="data-toolbar-actions">
              <span v-if="saveNote" class="save-note">{{ saveNote }}</span>
              <label class="data-row-limit">
                <span>预览行数</span>
                <select
                  v-model.number="dataRowLimit"
                  :disabled="refreshing || loading"
                  @change="refreshData"
                >
                  <option
                    v-for="limit in dataRowLimitOptions"
                    :key="limit"
                    :value="limit"
                  >
                    {{ limit }}
                  </option>
                </select>
              </label>
              <button
                type="button"
                class="ghost-button small"
                :disabled="refreshing || loading"
                @click="refreshData"
              >
                <AppIcon name="refresh" :size="13" />
                {{ refreshing ? "刷新中…" : "刷新数据" }}
              </button>
              <button
                type="button"
                class="ghost-button small"
                :disabled="!info.writable"
                @click="openInsertEditor"
              >
                <AppIcon name="plus" :size="13" />
                新增
              </button>
            </div>
          </div>
          <div
            class="row-edit-note"
            :class="{ blocked: !editableRows }"
          >
            <AppIcon :name="editableRows ? 'edit' : 'database'" :size="14" />
            <span v-if="editableRows">
              点击每行最左侧的编辑按钮可按 {{ info.keyColumns.join(" + ") }} 更新该行。
            </span>
            <span v-else-if="!info.writable">
              当前数据库或对象为只读，表数据只能查看。
            </span>
            <span v-else>
              未找到主键或非空唯一键，为避免误更新多行，行编辑已禁用。
            </span>
          </div>
          <ResultGrid
            :result="dataResult"
            :editable="editableRows"
            :searchable="false"
            empty-text="这张表当前没有数据"
            @edit-row="openRowEditor"
          />
        </div>

        <div v-else class="diagram-panel">
          <div
            class="diagram-view-tabs"
            role="tablist"
            aria-label="关系图视图"
          >
            <button
              type="button"
              role="tab"
              :aria-selected="diagramView === 'fields'"
              :class="{ active: diagramView === 'fields' }"
              @click="diagramView = 'fields'"
            >
              <AppIcon name="table" :size="13" />
              字段关系
            </button>
            <button
              type="button"
              role="tab"
              :aria-selected="diagramView === 'workflow'"
              :class="{ active: diagramView === 'workflow' }"
              @click="diagramView = 'workflow'"
            >
              <AppIcon name="workflow" :size="13" />
              整体流程
            </button>
          </div>

          <div
            v-if="currentDiagramLoading && !currentDiagramHasData"
            class="diagram-view-state"
          >
            <div class="duck-loader compact">
              <span></span><span></span><span></span>
            </div>
            <p>正在读取 ER_DIAGRAM 清单…</p>
          </div>

          <div
            v-else-if="currentDiagramError"
            class="table-editor-error diagram-view-error"
          >
            <strong>{{ currentDiagramErrorTitle }}</strong>
            <span>{{ currentDiagramError }}</span>
          </div>

          <ErDiagram
            v-else-if="activeDiagramInfo"
            :info="activeDiagramInfo"
            :tables="tables"
            :mode="diagramView"
            :field-scope="fieldDiagramScope"
            :all-relations="allFieldRelations"
            :all-relation-tables="allFieldRelationTables"
            :all-relations-loading="allFieldRelationsLoading"
            :all-relations-error="allFieldRelationsError"
            :scope-key="scopeKey"
            :empty-title="diagramEmptyTitle"
            :empty-description="diagramEmptyDescription"
            @select-table="emit('select-table', $event)"
            @field-scope-change="changeFieldDiagramScope"
            @reload-all-relations="loadAllFieldRelations(true)"
          />
        </div>
      </div>
    </div>

    <TableWriteForm
      v-if="rowEditorOpen && selectedTable"
      :tables="tables"
      :databases="databases"
      :initial-table="selectedTable"
      :initial-mode="rowEditorMode"
      :initial-values="rowEditorValues"
      :initial-filters="rowEditorFilters"
      @close="rowEditorOpen = false"
      @saved="handleSaved"
    />
  </section>
</template>

<style scoped>
.table-editor-view {
  display: flex;
  flex-direction: column;
  overflow: hidden;
  padding-top: 12px;
}

.table-editor-view .page-head.compact-head {
  align-items: center;
  gap: 10px;
  margin-bottom: 8px;
}

.table-editor-view .page-head.compact-head > div:first-child {
  flex: 0 1 auto;
}

.table-editor-view .page-head.compact-head h1 {
  font-size: calc(22px * var(--ui-font-scale));
  line-height: 1.15;
}

.table-editor-view .page-actions {
  flex-wrap: nowrap;
  gap: 6px;
}

.table-editor-picker {
  width: min(300px, 30vw);
}

.table-editor-shell {
  height: 0;
  min-height: 0;
  flex: 1 1 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border: 1px solid var(--border);
  border-radius: 13px;
  background: var(--panel);
}

.table-editor-identity {
  flex: 0 0 auto;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 7px 12px;
  border-bottom: 1px solid var(--border);
  background: var(--panel-2);
}

.table-editor-name {
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 8px;
}

.table-editor-name > div:last-child {
  min-width: 0;
}

.table-editor-name h2 {
  margin: 0;
  overflow: hidden;
  font: calc(13px * var(--ui-font-scale)) var(--mono);
  line-height: 1.25;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.editor-table-icon {
  width: 30px;
  height: 30px;
  display: flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 auto;
  border: 1px solid color-mix(in srgb, var(--blue) 28%, var(--border));
  border-radius: 8px;
  color: var(--blue);
  background: var(--blue-soft);
}

.table-editor-badges {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  flex-wrap: wrap;
  gap: 4px;
}

.table-editor-badges span {
  padding: 2px 6px;
  border: 1px solid var(--border);
  border-radius: 999px;
  color: var(--subtle);
  background: var(--panel);
  font: calc(10px * var(--ui-font-scale)) var(--mono);
}

.table-editor-badges .key-badge {
  color: var(--teal);
  border-color: color-mix(in srgb, var(--teal) 32%, var(--border));
  background: var(--teal-soft);
}

.table-editor-badges .warning-badge {
  color: var(--orange);
  border-color: color-mix(in srgb, var(--orange) 30%, var(--border));
  background: var(--orange-soft);
}

.table-editor-badges .readonly-badge {
  color: var(--red);
  border-color: color-mix(in srgb, var(--red) 30%, var(--border));
  background: var(--red-soft);
}

.table-editor-tabs {
  flex: 0 0 auto;
  height: 34px;
  display: flex;
  gap: 2px;
  padding: 3px 8px 0;
  border-bottom: 1px solid var(--border);
  background: var(--panel-2);
}

.table-editor-tabs button {
  position: relative;
  min-width: 96px;
  height: 31px;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  padding: 0 10px;
  border: 1px solid transparent;
  border-bottom: 0;
  border-radius: 7px 7px 0 0;
  color: var(--subtle);
  background: transparent;
  font-size: calc(11px * var(--ui-font-scale));
  font-weight: 580;
  cursor: pointer;
}

.table-editor-tabs button:hover {
  color: var(--text);
}

.table-editor-tabs button.active {
  color: var(--text);
  border-color: var(--border);
  background: var(--panel);
}

.table-editor-tabs button.active::after {
  content: "";
  position: absolute;
  right: 0;
  bottom: -1px;
  left: 0;
  height: 2px;
  background: var(--panel);
}

.table-editor-tab-body {
  min-height: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.diagram-panel {
  min-height: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.diagram-view-tabs {
  flex: 0 0 auto;
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 4px 10px;
  border-bottom: 1px solid var(--border);
  background: var(--panel);
}

.diagram-view-tabs button {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 4px 9px;
  border: 1px solid transparent;
  border-radius: 999px;
  color: var(--subtle);
  background: transparent;
  font-size: calc(11px * var(--ui-font-scale));
  font-weight: 600;
  cursor: pointer;
}

.diagram-view-tabs button:hover {
  color: var(--text);
  background: var(--panel-2);
}

.diagram-view-tabs button.active {
  color: var(--text);
  border-color: color-mix(in srgb, var(--blue) 35%, var(--border));
  background: var(--blue-soft);
}

.diagram-view-state {
  min-height: 260px;
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  color: var(--subtle);
}

.diagram-view-state p {
  margin: 0;
  font-size: calc(11.5px * var(--ui-font-scale));
}

.diagram-view-error {
  flex: 0 0 auto;
}

.properties-panel {
  display: grid;
  grid-template-rows:
    minmax(140px, var(--properties-overview-height, 42%))
    9px
    minmax(180px, 1fr);
  min-height: 0;
  flex: 1;
  height: 100%;
  overflow: hidden;
  padding: 14px 16px 22px;
}

.properties-overview {
  min-height: 0;
  overflow: auto;
  padding-right: 2px;
}

.properties-panel.is-resizing-properties {
  cursor: row-resize;
  user-select: none;
}

.properties-splitter {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: row-resize;
  outline: none;
  touch-action: none;
}

.properties-splitter > span {
  width: 36px;
  height: 3px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--border) 78%, var(--muted));
  transition:
    width 120ms ease,
    background 120ms ease;
}

.properties-splitter:hover > span,
.properties-splitter.dragging > span,
.properties-splitter:focus-visible > span {
  width: 48px;
  background: var(--blue);
}

.properties-splitter:focus-visible {
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--blue) 72%, transparent);
}

.property-card-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 9px;
}

.property-card {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 11px 12px;
  border: 1px solid var(--border);
  border-radius: 9px;
  background: var(--panel-2);
}

.property-card.wide {
  grid-column: span 2;
}

.property-card > span {
  color: var(--subtle);
  font-size: calc(11px * var(--ui-font-scale));
  font-weight: 650;
  letter-spacing: 0.06em;
  text-transform: uppercase;
}

.property-card strong {
  overflow: hidden;
  font: calc(11px * var(--ui-font-scale)) var(--mono);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.property-card small {
  color: var(--subtle);
  font-size: calc(11px * var(--ui-font-scale));
}

.editor-property-section {
  margin-top: 16px;
}

.ddl-property-section {
  min-height: 0;
  margin-top: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.ddl-preview-frame {
  min-height: 0;
  flex: 1 1 0;
  display: flex;
}

.ddl-preview-frame :deep(.sql-preview) {
  min-height: 0;
  flex: 1 1 0;
}

.editor-section-title {
  display: flex;
  align-items: flex-end;
  gap: 9px;
  margin-bottom: 7px;
}

.editor-section-title h3 {
  margin: 0;
  font-size: calc(11px * var(--ui-font-scale));
}

.editor-section-title > span:last-child {
  margin-left: auto;
  color: var(--subtle);
  font: calc(11px * var(--ui-font-scale)) var(--mono);
}

.property-table-scroll {
  overflow: auto;
  border: 1px solid var(--border);
  border-radius: 8px;
}

.property-table {
  width: 100%;
  border-collapse: collapse;
  font: calc(11px * var(--ui-font-scale)) var(--mono);
}

.property-table th,
.property-table td {
  height: 31px;
  padding: 5px 9px;
  border-right: 1px solid var(--border);
  border-bottom: 1px solid var(--border);
  text-align: left;
  white-space: nowrap;
}

.property-table th {
  color: var(--muted);
  background: var(--panel-3);
  font-size: calc(11px * var(--ui-font-scale));
  font-weight: 620;
}

.property-table tr:last-child td {
  border-bottom: 0;
}

.type-chip,
.key-chip {
  padding: 2px 5px;
  border-radius: 4px;
  color: var(--blue);
  background: var(--blue-soft);
  font-size: calc(11px * var(--ui-font-scale));
}

.key-chip {
  color: var(--teal);
  background: var(--teal-soft);
}

.muted-value,
.default-value {
  color: var(--subtle);
}

.table-comment {
  margin: 0;
  padding: 10px 11px;
  border: 1px solid var(--border);
  border-radius: 8px;
  color: var(--muted);
  background: var(--panel-2);
  font-size: calc(11px * var(--ui-font-scale));
  line-height: 1.6;
}

.structure-panel {
  height: 100%;
  overflow: auto;
  padding: 10px 12px 16px;
}

.structure-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 8px;
}

.structure-head h3 {
  margin: 1px 0 0;
  font-size: calc(13px * var(--ui-font-scale));
}

.structure-head p {
  max-width: 650px;
  margin: 3px 0 0;
  color: var(--subtle);
  font-size: calc(11px * var(--ui-font-scale));
  line-height: 1.4;
}

.structure-safety-badge {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 3px 7px;
  border: 1px solid color-mix(in srgb, var(--orange) 30%, var(--border));
  border-radius: 999px;
  color: var(--orange);
  background: var(--orange-soft);
  font: calc(10px * var(--ui-font-scale)) var(--mono);
}

.structure-blocked {
  min-height: 180px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 7px;
  border: 1px dashed var(--border);
  border-radius: 10px;
  color: var(--subtle);
  text-align: center;
}

.structure-blocked strong {
  color: var(--text);
}

.structure-blocked p {
  margin: 0;
  font-size: calc(11px * var(--ui-font-scale));
}

.structure-workbench {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(230px, 290px);
  align-items: start;
  gap: 10px;
}

.structure-flow,
.structure-context {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.structure-step {
  padding: 10px 11px;
  border: 1px solid var(--border);
  border-radius: 9px;
  background: var(--panel-2);
}

.structure-step-head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
}

.structure-step-number {
  width: 22px;
  height: 22px;
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  border: 1px solid color-mix(in srgb, var(--blue) 28%, var(--border));
  border-radius: 6px;
  color: var(--blue);
  background: var(--blue-soft);
  font: calc(10px * var(--ui-font-scale)) var(--mono);
  font-weight: 700;
}

.structure-step-head > div {
  min-width: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 1px;
}

.structure-step-head strong {
  font-size: calc(12px * var(--ui-font-scale));
}

.structure-step-head small {
  color: var(--subtle);
  font-size: calc(11px * var(--ui-font-scale));
  line-height: 1.35;
}

.structure-risk-badge {
  padding: 2px 6px;
  border: 1px solid color-mix(in srgb, var(--red) 28%, var(--border));
  border-radius: 999px;
  color: var(--red);
  background: var(--red-soft);
  font-size: calc(10px * var(--ui-font-scale));
  font-weight: 650;
  white-space: nowrap;
}

.structure-operation-field {
  margin: 0;
}

.structure-operation-field select {
  width: 100%;
}

.structure-existing-keys {
  padding: 9px 10px;
  border: 1px solid var(--border);
  border-radius: 9px;
  background: var(--panel);
}

.structure-existing-keys-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.structure-existing-keys-head h3 {
  margin: 1px 0 0;
  font-size: calc(12px * var(--ui-font-scale));
}

.structure-existing-keys-head > span {
  color: var(--subtle);
  font: calc(10px * var(--ui-font-scale)) var(--mono);
}

.structure-key-list {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
  margin-top: 6px;
}

.structure-key-list article {
  min-width: 160px;
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  gap: 1px 6px;
  padding: 6px 7px;
  border: 1px solid color-mix(in srgb, var(--teal) 25%, var(--border));
  border-radius: 7px;
  background: var(--teal-soft);
}

.structure-key-list article > span {
  color: var(--teal);
  font: calc(9px * var(--ui-font-scale)) var(--mono);
}

.structure-key-list article strong {
  overflow: hidden;
  font: calc(11px * var(--ui-font-scale)) var(--mono);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.structure-key-list article code {
  grid-column: 1 / -1;
  overflow: hidden;
  color: var(--subtle);
  font-size: calc(9px * var(--ui-font-scale));
  text-overflow: ellipsis;
  white-space: nowrap;
}

.structure-existing-keys > p,
.structure-existing-keys > small {
  display: block;
  margin: 6px 0 0;
  color: var(--subtle);
  font-size: calc(11px * var(--ui-font-scale));
  line-height: 1.5;
}

.structure-existing-keys > small {
  color: var(--orange);
}

.structure-form {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
  gap: 8px 10px;
  margin-top: 0;
  padding: 0;
  border: 0;
  background: transparent;
}

.structure-form .form-field {
  margin: 0;
}

.structure-panel .form-field input,
.structure-panel .form-field select {
  height: 32px;
}

.structure-key-columns {
  grid-column: 1 / -1;
  margin: 0;
  padding: 6px;
  border: 1px solid var(--border);
  border-radius: 7px;
}

.structure-key-columns legend {
  padding: 0 5px;
  color: var(--muted);
  font-size: calc(11px * var(--ui-font-scale));
  font-weight: 620;
}

.structure-key-columns {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(130px, 1fr));
  gap: 4px;
}

.structure-key-columns label {
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 5px 6px;
  border: 1px solid var(--border);
  border-radius: 6px;
  color: var(--muted);
  background: var(--panel-2);
  cursor: pointer;
}

.structure-key-columns label.selected {
  color: var(--text);
  border-color: color-mix(in srgb, var(--teal) 40%, var(--border));
  background: var(--teal-soft);
}

.structure-key-columns input {
  width: 14px;
  height: 14px;
  margin: 0;
  accent-color: var(--teal);
}

.structure-key-columns label > span {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.structure-key-columns strong {
  overflow: hidden;
  font: calc(11px * var(--ui-font-scale)) var(--mono);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.structure-key-columns code {
  color: var(--subtle);
  font-size: calc(9px * var(--ui-font-scale));
}

.structure-form-actions {
  grid-column: 1 / -1;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding-top: 7px;
  border-top: 1px solid var(--border);
}

.structure-form-actions p {
  margin: 0;
  color: var(--subtle);
  font-size: calc(10px * var(--ui-font-scale));
  line-height: 1.4;
}

.structure-preview-card {
  margin-top: 0;
}

.structure-preview-step {
  border-color: color-mix(in srgb, var(--orange) 28%, var(--border));
  background: var(--panel);
}

.structure-preview-operation {
  color: var(--subtle);
  font: calc(10px * var(--ui-font-scale)) var(--mono);
}

.structure-preview-head {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 8px;
}

.structure-preview-head h3 {
  margin: 2px 0 0;
  font-size: calc(11px * var(--ui-font-scale));
}

.structure-preview-head > span {
  color: var(--subtle);
  font: calc(11px * var(--ui-font-scale)) var(--mono);
}

.structure-warnings {
  margin-top: 7px;
  padding: 7px 9px;
  border-radius: 8px;
  color: var(--muted);
  background: var(--orange-soft);
  font-size: calc(11px * var(--ui-font-scale));
}

.structure-warnings strong {
  color: var(--orange);
}

.structure-warnings ul {
  margin: 5px 0 0;
  padding-left: 18px;
  line-height: 1.55;
}

.structure-execute-row,
.structure-confirm {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-top: 7px;
  padding-top: 7px;
  border-top: 1px solid var(--border);
}

.structure-execute-row > span {
  color: var(--subtle);
  font-size: calc(11px * var(--ui-font-scale));
}

.structure-confirm strong {
  color: var(--red);
  font-size: calc(11px * var(--ui-font-scale));
}

.structure-confirm p {
  margin: 3px 0 0;
  color: var(--muted);
  font-size: calc(11px * var(--ui-font-scale));
}

.structure-error {
  margin-top: 0;
  padding: 9px 10px;
  border: 1px solid color-mix(in srgb, var(--red) 35%, var(--border));
  border-radius: 8px;
  color: var(--red);
  background: var(--red-soft);
  font-size: calc(11px * var(--ui-font-scale));
}

.structure-snapshot-note {
  display: flex;
  align-items: flex-start;
  gap: 7px;
  margin-top: 0;
  padding: 8px 9px;
  border: 1px solid var(--border);
  border-radius: 8px;
  color: var(--muted);
  background: var(--panel-2);
}

.structure-snapshot-note strong {
  font-size: calc(11px * var(--ui-font-scale));
}

.structure-snapshot-note p {
  margin: 2px 0 0;
  color: var(--subtle);
  font-size: calc(11px * var(--ui-font-scale));
}

.data-panel {
  height: auto;
  min-height: 0;
  flex: 1 1 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  padding: 10px 12px 12px;
}

.data-toolbar {
  flex: 0 0 auto;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 35px;
  margin-bottom: 6px;
}

.data-toolbar > div:first-child {
  display: flex;
  align-items: baseline;
  gap: 8px;
}

.data-toolbar strong {
  font: calc(11px * var(--ui-font-scale)) var(--mono);
}

.data-toolbar-actions {
  display: flex;
  align-items: center;
  gap: 7px;
}

.data-row-limit {
  height: 29px;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 0 7px;
  border: 1px solid var(--border);
  border-radius: 7px;
  color: var(--subtle);
  background: var(--panel-2);
  font-size: calc(11px * var(--ui-font-scale));
}

.data-row-limit select {
  height: 22px;
  padding: 0 26px 0 4px;
  border: 0;
  outline: none;
  color: var(--text);
  background-color: var(--panel-2);
  font: calc(11px * var(--ui-font-scale)) var(--mono);
}

.save-note {
  color: var(--teal);
  font-size: calc(11px * var(--ui-font-scale));
}

.row-edit-note {
  flex: 0 0 auto;
  display: flex;
  align-items: center;
  gap: 7px;
  margin-bottom: 7px;
  padding: 7px 9px;
  border: 1px solid color-mix(in srgb, var(--teal) 26%, var(--border));
  border-radius: 7px;
  color: var(--teal);
  background: var(--teal-soft);
  font-size: calc(11px * var(--ui-font-scale));
}

.row-edit-note.blocked {
  color: var(--orange);
  border-color: color-mix(in srgb, var(--orange) 26%, var(--border));
  background: var(--orange-soft);
}

.data-panel :deep(.result-grid-wrap) {
  height: auto;
  min-height: 0;
  flex: 1 1 0;
  overflow: hidden;
}

.data-panel :deep(.result-scroll) {
  min-height: 0;
  flex: 1 1 0;
  overflow: auto;
}

.data-panel :deep(.pagination) {
  flex: 0 0 auto;
}

.table-editor-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 7px;
  min-height: 280px;
  color: var(--subtle);
  text-align: center;
}

.table-editor-empty strong {
  color: var(--text);
  font-size: calc(12px * var(--ui-font-scale));
}

.table-editor-empty p {
  max-width: 430px;
  margin: 0;
  font-size: calc(11px * var(--ui-font-scale));
}

.table-editor-empty {
  flex: 1;
  border: 1px dashed var(--border);
  border-radius: 12px;
}

.table-editor-loading {
  min-height: 320px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  color: var(--subtle);
}

.table-editor-error {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 12px;
  padding: 10px 11px;
  border: 1px solid color-mix(in srgb, var(--red) 35%, var(--border));
  border-radius: 8px;
  color: var(--red);
  background: var(--red-soft);
  font-size: calc(11px * var(--ui-font-scale));
}

@media (max-width: 1080px) {
  .structure-workbench {
    grid-template-columns: minmax(0, 1fr);
  }

  .structure-context {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  }
}

@media (max-width: 900px) {
  .table-editor-view .page-actions {
    flex-wrap: wrap;
  }

  .table-editor-picker {
    width: min(300px, 60vw);
  }

  .property-card-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 720px) {
  .table-editor-identity,
  .data-toolbar {
    align-items: flex-start;
    flex-direction: column;
  }

  .property-card-grid {
    grid-template-columns: 1fr;
  }

  .property-card.wide {
    grid-column: auto;
  }

  .structure-form {
    grid-template-columns: 1fr;
  }

  .structure-context {
    grid-template-columns: 1fr;
  }

  .structure-form-actions,
  .structure-execute-row,
  .structure-confirm {
    align-items: stretch;
    flex-direction: column;
  }

}
</style>
