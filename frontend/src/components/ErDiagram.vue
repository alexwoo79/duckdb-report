<script setup lang="ts">
import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  watch,
} from "vue";
import type {
  Backend,
  ColumnRef,
  SQLCompletionTable,
  TableEditorInfo,
  TableRef,
  TableRelation,
} from "../types";
import { backend, errorMessage } from "../api";
import AppIcon from "./AppIcon.vue";

const props = defineProps<{
  info: TableEditorInfo;
  tables: SQLCompletionTable[];
  scopeKey?: string;
  mode?: "fields" | "workflow";
  emptyTitle?: string;
  emptyDescription?: string;
}>();

const emit = defineEmits<{
  "select-table": [table: TableRef];
}>();

type Point = { x: number; y: number };
type StoredLayoutSnapshot = {
  version: 1;
  signature: string;
  nodePositions: Record<string, Point>;
  zoom: number;
  panX: number;
  panY: number;
  showAllFields: boolean;
  expandedNodeKeys: string[];
};
type DiagramMode = "fields" | "workflow";
type EdgeTypeKey = "load" | "map" | "agg" | "fill" | "view" | "fk";
type ForeignKeyColorKey = "fk-0" | "fk-1" | "fk-2" | "fk-3" | "fk-4";
type EdgeColorKey = EdgeTypeKey | ForeignKeyColorKey;
type CardinalityMarkerKey =
  | "many"
  | "one"
  | "zero-one"
  | "zero-many"
  | "one-many";

type ColumnView = {
  name: string;
  type: string;
  isKey: boolean;
  isRelevant: boolean;
};

type BaseNode = {
  key: string;
  table: TableRef;
  label: string;
  external: boolean;
  tableType: string;
  groupKey: string;
  groupLabel: string;
  rank: number;
  columns: ColumnView[];
  relevantColumnNames: string[];
};

type ColumnLayout = {
  visible: ColumnView[];
  hidden: number;
  height: number;
  hasFooter: boolean;
};

type LayoutNode = BaseNode &
  ColumnLayout & {
    x: number;
    y: number;
    width: number;
  };

type BaseEdge = {
  id: string;
  relation: TableRelation;
  sourceKey: string;
  targetKey: string;
  typeKey: EdgeTypeKey;
  colorKey: EdgeColorKey;
};

type LayoutEdge = BaseEdge & {
  source: LayoutNode;
  target: LayoutNode;
  path: string;
  labelX: number;
  labelY: number;
  highlighted: boolean;
  dimmed: boolean;
};

type GroupBox = {
  key: string;
  label: string;
  accent: string;
  left: number;
  top: number;
  width: number;
  height: number;
  nodeKeys: string[];
};

const NODE_WIDTH = 284;
const HEADER_HEIGHT = 46;
const COLUMNS_PADDING = 5;
const COLUMN_HEIGHT = 28;
const FOOTER_HEIGHT = 28;
const EMPTY_NODE_HEIGHT = 30;
const WORKFLOW_NODE_HEIGHT = HEADER_HEIGHT;
const COMPACT_COLUMNS = 8;
const COLUMN_GAP = 92;
const SELF_LOOP_COLUMN_GAP = 210;
const SELF_LOOP_BULGE = 44;
const SELF_LOOP_LABEL_SPACE = 170;
const NODE_GAP = 26;
// 同层多个分组垂直排列时，需同时容纳下一组的标题区（42px）
// 和上一组的底部留白（22px），否则相邻分层框会重叠。
const GROUP_GAP = 84;
const CANVAS_PADDING_X = 52;
const CANVAS_PADDING_Y = 62;
const GROUP_HEADER_SPACE = 42;
const MIN_ZOOM = 0.28;
const MAX_ZOOM = 2.2;

const GROUP_ACCENTS = [
  "var(--blue)",
  "var(--teal)",
  "var(--orange)",
  "var(--er-fk-3)",
  "color-mix(in srgb, var(--blue) 58%, var(--teal))",
  "var(--red)",
  "color-mix(in srgb, var(--teal) 58%, var(--orange))",
];

const FOREIGN_KEY_COLOR_KEYS: ForeignKeyColorKey[] = [
  "fk-0",
  "fk-1",
  "fk-2",
  "fk-3",
  "fk-4",
];

const EDGE_MARKER_COLORS: Record<EdgeColorKey, string> = {
  load: "var(--blue)",
  map: "var(--teal)",
  agg: "color-mix(in srgb, var(--teal) 72%, var(--blue))",
  fill: "var(--orange)",
  view: "color-mix(in srgb, var(--blue) 55%, var(--orange))",
  fk: "var(--muted)",
  "fk-0": "var(--er-fk-0)",
  "fk-1": "var(--er-fk-1)",
  "fk-2": "var(--er-fk-2)",
  "fk-3": "var(--er-fk-3)",
  "fk-4": "var(--er-fk-4)",
};

const EDGE_LEGEND_LABELS: Record<EdgeTypeKey, string> = {
  load: "加载 / 抽取",
  map: "映射 / 连接",
  agg: "汇总 / 聚合",
  fill: "回填 / 写入",
  view: "过滤 / 视图",
  fk: "外键 / 关联",
};

const CARDINALITY_MARKER_PATHS: Array<{
  key: CardinalityMarkerKey;
  path: string;
}> = [
  {
    key: "many",
    path: "M 4 7 L 15 2 M 4 7 L 15 7 M 4 7 L 15 12",
  },
  {
    key: "one",
    path: "M 12 2 V 12",
  },
  {
    key: "zero-one",
    path: "M 4.1 7 A 2.4 2.4 0 1 1 8.9 7 A 2.4 2.4 0 1 1 4.1 7 M 12 2 V 12",
  },
  {
    key: "zero-many",
    path: "M 1.8 7 A 2.2 2.2 0 1 1 6.2 7 A 2.2 2.2 0 1 1 1.8 7 M 8.5 7 L 15 2 M 8.5 7 L 15 7 M 8.5 7 L 15 12",
  },
  {
    key: "one-many",
    path: "M 5 2 V 12 M 9 7 L 15 2 M 9 7 L 15 7 M 9 7 L 15 12",
  },
];

const canvasRef = ref<HTMLElement | null>(null);
const minimapRef = ref<SVGSVGElement | null>(null);
const canvasSize = ref({ width: 0, height: 0 });
const zoom = ref(0.86);
const panX = ref(0);
const panY = ref(0);
const panning = ref(false);
const searchQuery = ref("");
const showAllFields = ref(false);
const expandedNodeKeys = ref<Set<string>>(new Set());
const focusedNodeKey = ref("");
const hoveredNodeKey = ref("");
const hoveredEdgeId = ref("");
const draggingGroupKey = ref("");
const exportOpen = ref(false);
const exportBusy = ref<"" | "svg" | "png">("");
const exportNote = ref("");
const exportError = ref(false);
const nodePositions = ref<Record<string, Point>>({});
const lastFittedSignature = ref("");
const stagedLayout = ref<StoredLayoutSnapshot | null>(null);
const layoutNote = ref("");
const layoutNoteError = ref(false);
const diagramMode = computed<DiagramMode>(() => props.mode ?? "fields");
const isWorkflowView = computed(() => diagramMode.value === "workflow");
const diagramEyebrow = computed(() =>
  isWorkflowView.value ? "DATA WORKFLOW" : "ER DIAGRAM",
);
const diagramTitle = computed(() =>
  isWorkflowView.value
    ? "整体流程与层次"
    : `${props.info.table.name} 字段关系`,
);
const emptyTitleText = computed(
  () =>
    props.emptyTitle ||
    (isWorkflowView.value
      ? "尚未构造 ER_DIAGRAM"
      : "没有检测到物理外键"),
);
const emptyDescriptionText = computed(
  () =>
    props.emptyDescription ||
    (isWorkflowView.value
      ? "在当前库创建 ER_DIAGRAM 关系表后，这里会按来源 → 目标展示整体流程与层次。"
      : "当前表未检测到数据库物理外键；逻辑加载、映射与汇总关系请在整体流程中查看。"),
);
const searchPlaceholder = computed(() =>
  isWorkflowView.value ? "查找表名…" : "查找表名或字段…",
);
const legendHint = computed(() =>
  isWorkflowView.value
    ? "层级方向：来源 → 目标 · 拖动分层块移动整层 · 拖动空白平移 · 滚轮缩放 · 双击表打开"
    : "端点：鸦脚=多，单杠=一，圆圈=可选 · 流光方向：来源 → 目标 · 拖动表格移动节点 · 拖动空白平移 · 滚轮缩放 · 双击表打开",
);
let resizeObserver: ResizeObserver | null = null;
let panDrag:
  | {
      pointerId: number;
      startX: number;
      startY: number;
      originX: number;
      originY: number;
      moved: boolean;
    }
  | null = null;
let nodeDrag:
  | {
      key: string;
      startX: number;
      startY: number;
      originX: number;
      originY: number;
      moved: boolean;
    }
  | null = null;
let groupDrag:
  | {
      groupKey: string;
      startX: number;
      startY: number;
      origins: Record<string, Point>;
      moved: boolean;
    }
  | null = null;
let minimapDragPointerId: number | null = null;

function tableKey(
  table: Pick<TableRef, "catalog" | "schema" | "name">,
) {
  return `${table.catalog}\u0000${table.schema}\u0000${table.name}`;
}

function normalizedRef(table: TableRef): TableRef {
  return {
    catalog: table.catalog ?? "",
    schema: table.schema ?? "",
    name: table.name,
    type: table.type ?? "",
  };
}

function containsEnglishToken(name: string, tokens: string[]) {
  const lower = name.toLowerCase();
  for (const token of tokens) {
    let offset = 0;
    while (offset < lower.length) {
      const index = lower.indexOf(token, offset);
      if (index < 0) break;
      const before = index === 0 ? "" : lower[index - 1];
      const afterIndex = index + token.length;
      const after = afterIndex >= lower.length ? "" : lower[afterIndex];
      const beforeIsLetter = /[a-z]/.test(before);
      const afterIsLetter = /[a-z]/.test(after);
      if (!beforeIsLetter && !afterIsLetter) return true;
      offset = afterIndex;
    }
  }
  return false;
}

function relationTypeKey(name: string): EdgeTypeKey {
  if (
    /过滤|视图/.test(name) ||
    containsEnglishToken(name, ["filter", "view"])
  ) {
    return "view";
  }
  if (
    /映射|连接/.test(name) ||
    containsEnglishToken(name, ["join", "map"])
  ) {
    return "map";
  }
  if (
    /回填|更新|写入/.test(name) ||
    containsEnglishToken(name, ["upsert", "update", "write", "fill"])
  ) {
    return "fill";
  }
  if (
    /汇总|聚合|分组/.test(name) ||
    containsEnglishToken(name, [
      "summary",
      "summarize",
      "aggregate",
      "agg",
    ])
  ) {
    return "agg";
  }
  if (
    /加载|抽取/.test(name) ||
    containsEnglishToken(name, ["load", "extract"])
  ) {
    return "load";
  }
  return "fk";
}

function foreignKeyColorKey(targetName: string): ForeignKeyColorKey {
  let hash = 0;
  for (const character of targetName.trim().toLowerCase()) {
    hash =
      (Math.imul(hash, 33) + (character.codePointAt(0) ?? 0)) >>>
      0;
  }
  return FOREIGN_KEY_COLOR_KEYS[hash % FOREIGN_KEY_COLOR_KEYS.length];
}

function relationEdgeColorKey(
  typeKey: EdgeTypeKey,
  targetName: string,
): EdgeColorKey {
  return typeKey === "fk"
    ? foreignKeyColorKey(targetName)
    : typeKey;
}

function relationLabel(relation: TableRelation) {
  return relation.label?.trim() || relation.name.trim() || "关系";
}

function relationCardinality(relation: TableRelation) {
  return relation.cardinality?.trim() ?? "";
}

function cardinalityMarkerKind(
  token: string,
): CardinalityMarkerKey | null {
  switch (token.trim().toUpperCase().replace(/\s+/g, "")) {
    case "N":
      return "many";
    case "1":
      return "one";
    case "0..1":
      return "zero-one";
    case "0..N":
      return "zero-many";
    case "1..N":
      return "one-many";
    default:
      return null;
  }
}

function cardinalityMarkerPair(
  relation: TableRelation,
): [CardinalityMarkerKey, CardinalityMarkerKey] | null {
  const parts = relationCardinality(relation)
    .split(":")
    .map((part) => part.trim());
  if (parts.length !== 2) return null;
  const start = cardinalityMarkerKind(parts[0]);
  const end = cardinalityMarkerKind(parts[1]);
  return start && end ? [start, end] : null;
}

function edgeMarkerStart(edge: LayoutEdge) {
  const pair = cardinalityMarkerPair(edge.relation);
  return pair
    ? `url(#er-card-${pair[0]}-${edge.colorKey})`
    : `url(#er-dot-${edge.colorKey})`;
}

function edgeMarkerEnd(edge: LayoutEdge) {
  const pair = cardinalityMarkerPair(edge.relation);
  return pair
    ? `url(#er-card-${pair[1]}-${edge.colorKey})`
    : `url(#er-arrow-${edge.colorKey})`;
}

function relationDisplayLabel(relation: TableRelation) {
  const cardinality = relationCardinality(relation);
  return cardinality
    ? `${relationLabel(relation)} · ${cardinality}`
    : relationLabel(relation);
}

function relationTitle(relation: TableRelation) {
  const parts = [relation.name.trim() || relationDisplayLabel(relation)];
  if (relationCardinality(relation)) {
    parts.push(`基数 ${relationCardinality(relation)}`);
  }
  if (
    relation.sourceColumns.length > 0 ||
    relation.targetColumns.length > 0
  ) {
    parts.push(
      `${relation.sourceColumns.join(" + ") || "—"} → ${
        relation.targetColumns.join(" + ") || "—"
      }`,
    );
  }
  return parts.join(" · ");
}

function edgeFlowDelay(index: number) {
  return `-${((index % 7) * 0.17).toFixed(2)}s`;
}

function columnTypeGroup(type: string) {
  const normalized = type.toUpperCase();
  if (
    /INT|DECIMAL|NUMERIC|DOUBLE|FLOAT|REAL|HUGEINT|BIGINT|SMALLINT|TINYINT/.test(
      normalized,
    )
  ) {
    return "number";
  }
  if (/DATE|TIME|TIMESTAMP/.test(normalized)) return "date";
  if (/BOOL/.test(normalized)) return "bool";
  if (/CHAR|TEXT|STRING|VARCHAR|UUID|JSON/.test(normalized)) return "text";
  return "other";
}

function columnTypeGlyph(type: string) {
  switch (columnTypeGroup(type)) {
    case "number":
      return "#";
    case "date":
      return "D";
    case "bool":
      return "✓";
    case "text":
      return "T";
    default:
      return "•";
  }
}

function groupLabelFor(
  name: string,
  tableType: string,
  external: boolean,
  rank: number,
) {
  if (external) return "数据源";
  if (/VIEW/i.test(tableType) || /^view_|视图/i.test(name)) return "视图层";
  if (/映射|map/i.test(name)) return "映射层";
  if (/汇总|summary|agg/i.test(name)) return "汇总层";
  if (/合同台账|成果|result/i.test(name)) return "成果层";
  if (/明细|detail|ledger/i.test(name)) return "采集层";
  return rank === 0 ? "基础表" : "数据表";
}

function nodeKindLabel(tableType: string, external: boolean) {
  if (external) return "SOURCE";
  if (/VIEW/i.test(tableType)) return "VIEW";
  if (/TABLE/i.test(tableType)) return "TABLE";
  return tableType || "TABLE";
}

function nodeKindClass(tableType: string, external: boolean) {
  if (external) return "kind-external";
  if (/VIEW/i.test(tableType)) return "kind-view";
  return "kind-table";
}

function nodeHeight(columnCount: number, hasFooter: boolean) {
  if (columnCount === 0) {
    return HEADER_HEIGHT + EMPTY_NODE_HEIGHT;
  }
  return (
    HEADER_HEIGHT +
    COLUMNS_PADDING * 2 +
    columnCount * COLUMN_HEIGHT +
    (hasFooter ? FOOTER_HEIGHT : 0)
  );
}

function columnAnchorY(node: LayoutNode, columnNames: string[]) {
  if (node.visible.length === 0) {
    return node.y + node.height / 2;
  }
  for (const columnName of columnNames) {
    const index = node.visible.findIndex(
      (column) => column.name === columnName,
    );
    if (index >= 0) {
      return (
        node.y +
        HEADER_HEIGHT +
        COLUMNS_PADDING +
        index * COLUMN_HEIGHT +
        COLUMN_HEIGHT / 2
      );
    }
  }
  return node.y + node.height / 2;
}

function clamp(value: number, min: number, max: number) {
  return Math.min(max, Math.max(min, value));
}

function roundedOrthogonalPath(points: Point[], radius = 10) {
  if (points.length === 0) return "";
  if (points.length === 1) {
    return `M ${points[0].x} ${points[0].y}`;
  }
  let path = `M ${points[0].x} ${points[0].y}`;
  for (let index = 1; index < points.length - 1; index += 1) {
    const previous = points[index - 1];
    const current = points[index];
    const next = points[index + 1];
    const inX = current.x - previous.x;
    const inY = current.y - previous.y;
    const outX = next.x - current.x;
    const outY = next.y - current.y;
    const inLength = Math.hypot(inX, inY);
    const outLength = Math.hypot(outX, outY);
    if (inLength < 0.5 || outLength < 0.5) {
      path += ` L ${current.x} ${current.y}`;
      continue;
    }
    const cornerRadius = Math.min(radius, inLength / 2, outLength / 2);
    const beforeX = current.x - (inX / inLength) * cornerRadius;
    const beforeY = current.y - (inY / inLength) * cornerRadius;
    const afterX = current.x + (outX / outLength) * cornerRadius;
    const afterY = current.y + (outY / outLength) * cornerRadius;
    path += ` L ${beforeX} ${beforeY} Q ${current.x} ${current.y} ${afterX} ${afterY}`;
  }
  const last = points[points.length - 1];
  path += ` L ${last.x} ${last.y}`;
  return path;
}

function edgeGeometry(
  source: LayoutNode,
  target: LayoutNode,
  sourceColumns: string[],
  targetColumns: string[],
) {
  const sourceY = columnAnchorY(source, sourceColumns);
  const targetY = columnAnchorY(target, targetColumns);
  let points: Point[];

  if (
    Math.abs(source.x - target.x) < 0.5 &&
    Math.abs(source.y - target.y) < 0.5
  ) {
    let startY = sourceY;
    let endY = targetY;
    if (Math.abs(startY - endY) < 1) {
      const centerY = source.y + source.height / 2;
      startY = centerY - 12;
      endY = centerY + 12;
    }
    const rightX = source.x + source.width;
    const loopX = rightX + SELF_LOOP_BULGE;
    points = [
      { x: rightX, y: startY },
      { x: loopX, y: startY },
      { x: loopX, y: endY },
      { x: rightX, y: endY },
    ];
  } else if (target.x >= source.x + source.width + 18) {
    const startX = source.x + source.width;
    const endX = target.x;
    const midX = startX + (endX - startX) / 2;
    points =
      Math.abs(sourceY - targetY) < 1
        ? [
            { x: startX, y: sourceY },
            { x: endX, y: targetY },
          ]
        : [
            { x: startX, y: sourceY },
            { x: midX, y: sourceY },
            { x: midX, y: targetY },
            { x: endX, y: targetY },
          ];
  } else if (target.x + target.width + 18 <= source.x) {
    const startX = source.x;
    const endX = target.x + target.width;
    const midX = (startX + endX) / 2;
    points =
      Math.abs(sourceY - targetY) < 1
        ? [
            { x: startX, y: sourceY },
            { x: endX, y: targetY },
          ]
        : [
            { x: startX, y: sourceY },
            { x: midX, y: sourceY },
            { x: midX, y: targetY },
            { x: endX, y: targetY },
          ];
  } else {
    const startX = source.x + source.width / 2;
    const endX = target.x + target.width / 2;
    if (target.y >= source.y + source.height / 2) {
      const startY = source.y + source.height;
      const endY = target.y;
      const midY = (startY + endY) / 2;
      points = [
        { x: startX, y: startY },
        { x: startX, y: midY },
        { x: endX, y: midY },
        { x: endX, y: endY },
      ];
    } else {
      const startY = source.y;
      const endY = target.y + target.height;
      const midY = (startY + endY) / 2;
      points = [
        { x: startX, y: startY },
        { x: startX, y: midY },
        { x: endX, y: midY },
        { x: endX, y: endY },
      ];
    }
  }

  let labelX = (points[0].x + points[points.length - 1].x) / 2;
  let labelY = (points[0].y + points[points.length - 1].y) / 2;
  if (points.length === 4) {
    const verticalMiddle =
      Math.abs(points[1].x - points[2].x) < 0.5 &&
      Math.abs(points[1].y - points[2].y) > 0.5;
    const horizontalMiddle =
      Math.abs(points[1].y - points[2].y) < 0.5 &&
      Math.abs(points[1].x - points[2].x) > 0.5;
    if (verticalMiddle) {
      labelX = points[1].x;
      labelY = (points[1].y + points[2].y) / 2;
    } else if (horizontalMiddle) {
      labelX = (points[1].x + points[2].x) / 2;
      labelY = points[1].y;
    }
  }

  return {
    path: roundedOrthogonalPath(points),
    labelX,
    labelY,
  };
}

const tableMap = computed(() => {
  const result = new Map<string, SQLCompletionTable>();
  for (const table of props.tables) {
    result.set(tableKey(table), table);
  }
  return result;
});

const selectedTableKey = computed(() => tableKey(props.info.table));

const selectedKeyColumns = computed(
  () =>
    new Set(
      props.info.keyColumns.map((column) => column.toLowerCase()),
    ),
);

const baseGraph = computed<{ nodes: BaseNode[]; edges: BaseEdge[] }>(() => {
  const references = new Map<
    string,
    { ref: TableRef; columns: string[] }
  >();
  const addReference = (table: TableRef, columns: string[]) => {
    const ref = normalizedRef(table);
    const key = tableKey(ref);
    const existing = references.get(key);
    if (existing) {
      for (const column of columns) {
        if (
          column &&
          column !== "—" &&
          !existing.columns.includes(column)
        ) {
          existing.columns.push(column);
        }
      }
      return key;
    }
    references.set(key, {
      ref,
      columns: columns.filter(
        (column) => Boolean(column) && column !== "—",
      ),
    });
    return key;
  };

  const rawEdges: BaseEdge[] = [];
  const nodeOrder = new Map<string, number>();

  props.info.relations.forEach((relation, index) => {
    const sourceColumns = isWorkflowView.value
      ? []
      : relation.sourceColumns;
    const targetColumns = isWorkflowView.value
      ? []
      : relation.targetColumns;
    const sourceKey = addReference(
      relation.source,
      sourceColumns,
    );
    const targetKey = addReference(
      relation.target,
      targetColumns,
    );
    if (!nodeOrder.has(sourceKey)) nodeOrder.set(sourceKey, nodeOrder.size);
    if (!nodeOrder.has(targetKey)) nodeOrder.set(targetKey, nodeOrder.size);
    const typeKey = relationTypeKey(relation.name);
    rawEdges.push({
      id: `edge-${index}-${sourceKey}-${targetKey}`,
      relation,
      sourceKey,
      targetKey,
      typeKey,
      colorKey: relationEdgeColorKey(typeKey, relation.target.name),
    });
  });

  const keys = Array.from(references.keys());
  if (keys.length === 0) {
    return { nodes: [], edges: [] };
  }

  const adjacency = new Map<string, string[]>();
  const indegree = new Map<string, number>();
  for (const key of keys) {
    adjacency.set(key, []);
    indegree.set(key, 0);
  }
  for (const edge of rawEdges) {
    if (edge.sourceKey === edge.targetKey) continue;
    adjacency.get(edge.sourceKey)?.push(edge.targetKey);
    indegree.set(
      edge.targetKey,
      (indegree.get(edge.targetKey) ?? 0) + 1,
    );
  }

  const ranks = new Map<string, number>();
  const queue = keys.filter((key) => (indegree.get(key) ?? 0) === 0);
  for (const key of queue) ranks.set(key, 0);
  while (queue.length > 0) {
    const current = queue.shift();
    if (!current) break;
    for (const next of adjacency.get(current) ?? []) {
      ranks.set(
        next,
        Math.max(ranks.get(next) ?? 0, (ranks.get(current) ?? 0) + 1),
      );
      const nextIndegree = (indegree.get(next) ?? 0) - 1;
      indegree.set(next, nextIndegree);
      if (nextIndegree === 0) queue.push(next);
    }
  }
  const maxResolvedRank = Math.max(0, ...ranks.values());
  for (const key of keys) {
    if (!ranks.has(key)) ranks.set(key, maxResolvedRank + 1);
  }

  const uniqueRanks = Array.from(new Set(ranks.values())).sort(
    (left, right) => left - right,
  );
  const compressedRanks = new Map(
    uniqueRanks.map((rank, index) => [rank, index]),
  );

  const nodes: BaseNode[] = keys.map((key) => {
    const reference = references.get(key);
    if (!reference) {
      throw new Error(`missing relation node ${key}`);
    }
    const foundTable = tableMap.value.get(key);
    const isSelected = key === selectedTableKey.value;
    const actualColumns: ColumnRef[] =
      isSelected && props.info.columns.length > 0
        ? props.info.columns
        : (foundTable?.columns ?? []);
    const actualColumnLookup = new Map(
      actualColumns.map((column) => [column.name.toLowerCase(), column]),
    );
    const referencedColumnLookup = new Set(
      reference.columns.map((column) => column.toLowerCase()),
    );
    const matchedRelevant: string[] = [];
    for (const columnName of reference.columns) {
      const actual = actualColumnLookup.get(columnName.toLowerCase());
      if (
        actual &&
        !matchedRelevant.some(
          (name) => name.toLowerCase() === actual.name.toLowerCase(),
        )
      ) {
        matchedRelevant.push(actual.name);
      }
    }

    let columns: ColumnView[];
    if (actualColumns.length > 0) {
      columns = actualColumns.map((column) => ({
        name: column.name,
        type: column.type,
        isKey: isSelected
          ? selectedKeyColumns.value.has(column.name.toLowerCase())
          : false,
        isRelevant: referencedColumnLookup.has(column.name.toLowerCase()),
      }));
    } else {
      columns = reference.columns.map((columnName) => ({
        name: columnName,
        type: "",
        isKey: false,
        isRelevant: true,
      }));
    }

    const rankValue = ranks.get(key) ?? 0;
    const rank = compressedRanks.get(rankValue) ?? 0;
    const external = !foundTable && actualColumns.length === 0;
    const tableType =
      foundTable?.type ||
      (/^view_/i.test(reference.ref.name)
        ? "VIEW"
        : reference.ref.type || (external ? "EXTERNAL" : "TABLE"));
    const groupLabel = groupLabelFor(
      reference.ref.name,
      tableType,
      external,
      rank,
    );

    return {
      key,
      table: foundTable
        ? normalizedRef(foundTable)
        : normalizedRef(reference.ref),
      label: reference.ref.name,
      external,
      tableType,
      groupKey: `${rank}::${groupLabel}`,
      groupLabel,
      rank,
      columns,
      relevantColumnNames: matchedRelevant,
    };
  });

  nodes.sort((left, right) => {
    if (left.rank !== right.rank) return left.rank - right.rank;
    const leftGroup = left.groupLabel.localeCompare(
      right.groupLabel,
      "zh-CN",
    );
    if (leftGroup !== 0) return leftGroup;
    return left.label.localeCompare(right.label, "zh-CN");
  });

  const edges: BaseEdge[] = rawEdges.map((edge) => ({
    ...edge,
  }));
  return { nodes, edges };
});

const columnLayouts = computed(() => {
  const result = new Map<string, ColumnLayout>();
  for (const node of baseGraph.value.nodes) {
    if (isWorkflowView.value) {
      result.set(node.key, {
        visible: [],
        hidden: 0,
        height: WORKFLOW_NODE_HEIGHT,
        hasFooter: false,
      });
      continue;
    }
    const allColumns = node.columns;
    if (allColumns.length === 0) {
      result.set(node.key, {
        visible: [],
        hidden: 0,
        height: nodeHeight(0, false),
        hasFooter: false,
      });
      continue;
    }
    const expanded =
      showAllFields.value ||
      node.key === selectedTableKey.value ||
      expandedNodeKeys.value.has(node.key);
    if (expanded) {
      const hasFooter =
        expandedNodeKeys.value.has(node.key) &&
        allColumns.length > COMPACT_COLUMNS;
      result.set(node.key, {
        visible: allColumns,
        hidden: 0,
        height: nodeHeight(allColumns.length, hasFooter),
        hasFooter,
      });
      continue;
    }

    const byName = new Map(allColumns.map((column) => [column.name, column]));
    const requested = [
      ...node.relevantColumnNames,
      ...allColumns.map((column) => column.name),
    ];
    const visible: ColumnView[] = [];
    const seen = new Set<string>();
    for (const name of requested) {
      const column = byName.get(name);
      if (!column || seen.has(column.name)) continue;
      seen.add(column.name);
      visible.push(column);
      if (visible.length >= COMPACT_COLUMNS) break;
    }
    const hidden = allColumns.length - visible.length;
    result.set(node.key, {
      visible,
      hidden,
      height: nodeHeight(visible.length, hidden > 0),
      hasFooter: hidden > 0,
    });
  }
  return result;
});

const layoutNodes = computed<LayoutNode[]>(() => {
  return baseGraph.value.nodes.map((node) => {
    const columns = columnLayouts.value.get(node.key) ?? {
      visible: [],
      hidden: 0,
      height: nodeHeight(0, false),
      hasFooter: false,
    };
    const position = nodePositions.value[node.key] ?? { x: 0, y: 0 };
    return {
      ...node,
      ...columns,
      x: position.x,
      y: position.y,
      width: NODE_WIDTH,
    };
  });
});

const nodeMap = computed(() => {
  const result = new Map<string, LayoutNode>();
  for (const node of layoutNodes.value) {
    result.set(node.key, node);
  }
  return result;
});

const groupBoxes = computed<GroupBox[]>(() => {
  if (!isWorkflowView.value) return [];
  const groups = new Map<
    string,
    { label: string; nodes: LayoutNode[] }
  >();
  for (const node of layoutNodes.value) {
    const group = groups.get(node.groupKey) ?? {
      label: node.groupLabel,
      nodes: [],
    };
    group.nodes.push(node);
    groups.set(node.groupKey, group);
  }
  return Array.from(groups.entries())
    .sort(([, left], [, right]) =>
      left.label.localeCompare(right.label, "zh-CN"),
    )
    .map(([key, group], index) => {
      const minX = Math.min(...group.nodes.map((node) => node.x));
      const minY = Math.min(...group.nodes.map((node) => node.y));
      const maxX = Math.max(
        ...group.nodes.map((node) => node.x + node.width),
      );
      const maxY = Math.max(
        ...group.nodes.map((node) => node.y + node.height),
      );
      return {
        key,
        label: group.label,
        accent: GROUP_ACCENTS[index % GROUP_ACCENTS.length],
        left: minX - 18,
        top: minY - GROUP_HEADER_SPACE,
        width: maxX - minX + 36,
        height: maxY - minY + GROUP_HEADER_SPACE + 22,
        nodeKeys: group.nodes.map((node) => node.key),
      };
    });
});

const matchedNodeKeys = computed(() => {
  const query = searchQuery.value.trim().toLowerCase();
  const result = new Set<string>();
  if (!query) return result;
  for (const node of layoutNodes.value) {
    if (node.label.toLowerCase().includes(query)) {
      result.add(node.key);
      continue;
    }
    if (
      !isWorkflowView.value &&
      node.columns.some((column) =>
        column.name.toLowerCase().includes(query),
      )
    ) {
      result.add(node.key);
    }
  }
  return result;
});

const focusKey = computed(
  () => hoveredNodeKey.value || focusedNodeKey.value,
);

const neighborKeys = computed(() => {
  const result = new Set<string>();
  const active = focusKey.value;
  if (!active) return result;
  result.add(active);
  for (const edge of baseGraph.value.edges) {
    if (edge.sourceKey === active) result.add(edge.targetKey);
    if (edge.targetKey === active) result.add(edge.sourceKey);
  }
  return result;
});

const highlightedEdgeEndpoints = computed(() => {
  const result = new Set<string>();
  if (!hoveredEdgeId.value) return result;
  const edge = baseGraph.value.edges.find(
    (candidate) => candidate.id === hoveredEdgeId.value,
  );
  if (!edge) return result;
  result.add(edge.sourceKey);
  result.add(edge.targetKey);
  return result;
});

const layoutEdges = computed<LayoutEdge[]>(() => {
  const searchActive = searchQuery.value.trim().length > 0;
  const searchMatches = matchedNodeKeys.value;
  const activeFocus = focusKey.value;
  const hoveredEdge = hoveredEdgeId.value;
  const neighbors = neighborKeys.value;
  const hoveredEndpoints = highlightedEdgeEndpoints.value;

  return baseGraph.value.edges.flatMap((edge) => {
    const source = nodeMap.value.get(edge.sourceKey);
    const target = nodeMap.value.get(edge.targetKey);
    if (!source || !target) return [];
    const geometry = edgeGeometry(
      source,
      target,
      edge.relation.sourceColumns,
      edge.relation.targetColumns,
    );
    const focusConnected =
      Boolean(activeFocus) &&
      (edge.sourceKey === activeFocus || edge.targetKey === activeFocus);
    const searchConnected =
      searchActive &&
      (searchMatches.has(edge.sourceKey) ||
        searchMatches.has(edge.targetKey));
    const hovered = hoveredEdge === edge.id;
    const highlighted =
      hovered ||
      focusConnected ||
      searchConnected ||
      hoveredEndpoints.has(edge.sourceKey) ||
      hoveredEndpoints.has(edge.targetKey);
    const dimmed =
      (Boolean(hoveredEdge) && !hovered) ||
      (Boolean(activeFocus) && !focusConnected && !hovered) ||
      (searchActive && !searchConnected && !hovered);
    return [
      {
        ...edge,
        source,
        target,
        path: geometry.path,
        labelX: geometry.labelX,
        labelY: geometry.labelY,
        highlighted,
        dimmed,
      },
    ];
  });
});

const legendItems = computed(() => {
  const present = new Set(
    layoutEdges.value.map((edge) => edge.typeKey),
  );
  return (Object.keys(EDGE_LEGEND_LABELS) as EdgeTypeKey[])
    .filter((key) => present.has(key))
    .map((key) => ({
      key,
      label: EDGE_LEGEND_LABELS[key],
    }));
});

const hasSelfRelation = computed(() =>
  baseGraph.value.edges.some(
    (edge) => edge.sourceKey === edge.targetKey,
  ),
);

const worldBounds = computed(() => {
  if (layoutNodes.value.length === 0) {
    return {
      minX: 0,
      minY: 0,
      maxX: 1,
      maxY: 1,
      width: 1,
      height: 1,
    };
  }
  let minX = Number.POSITIVE_INFINITY;
  let minY = Number.POSITIVE_INFINITY;
  let maxX = Number.NEGATIVE_INFINITY;
  let maxY = Number.NEGATIVE_INFINITY;
  const topInset = isWorkflowView.value ? GROUP_HEADER_SPACE : 0;
  for (const node of layoutNodes.value) {
    minX = Math.min(minX, node.x - 24);
    minY = Math.min(minY, node.y - topInset);
    maxX = Math.max(maxX, node.x + node.width + 24);
    maxY = Math.max(maxY, node.y + node.height + 24);
  }
  if (hasSelfRelation.value) {
    maxX += SELF_LOOP_LABEL_SPACE;
  }
  return {
    minX,
    minY,
    maxX,
    maxY,
    width: Math.max(1, maxX - minX),
    height: Math.max(1, maxY - minY),
  };
});

const worldCanvasSize = computed(() => ({
  width: Math.max(worldBounds.value.maxX + 480, 1600),
  height: Math.max(worldBounds.value.maxY + 420, 1100),
}));

const viewportWorldRect = computed(() => {
  const currentZoom = Math.max(zoom.value, 0.01);
  return {
    x: -panX.value / currentZoom,
    y: -panY.value / currentZoom,
    width: canvasSize.value.width / currentZoom,
    height: canvasSize.value.height / currentZoom,
  };
});

const worldTransform = computed(
  () =>
    `translate(${panX.value}px, ${panY.value}px) scale(${zoom.value})`,
);

const focusedNode = computed(() =>
  focusedNodeKey.value
    ? nodeMap.value.get(focusedNodeKey.value) ?? null
    : null,
);

const graphSignature = computed(() => {
  const relationSignature = props.info.relations
    .map(
      (relation) =>
        `${tableKey(relation.source)}>${tableKey(relation.target)}:${relation.name}`,
    )
    .join("|");
  return `${diagramMode.value}::${selectedTableKey.value}::${props.tables.length}::${relationSignature}`;
});

const diagramStorageKey = computed(() => {
  const table = props.info.table;
  const tableScope = [
    table.catalog,
    table.schema,
    table.name,
  ].join(".");
  return [
    "duckdb-report",
    "er-layout",
    "v1",
    props.scopeKey || "default",
    diagramMode.value,
    tableScope,
  ].join(":");
});

function isNodeFocused(node: LayoutNode) {
  return node.key === focusKey.value;
}

function isNodeDimmed(node: LayoutNode) {
  const searchActive = searchQuery.value.trim().length > 0;
  const searchMatches = matchedNodeKeys.value;
  if (hoveredEdgeId.value) {
    return !highlightedEdgeEndpoints.value.has(node.key);
  }
  if (focusKey.value) {
    return !neighborKeys.value.has(node.key);
  }
  if (searchActive) {
    return !searchMatches.has(node.key);
  }
  return false;
}

function isNodeHighlighted(node: LayoutNode) {
  if (focusKey.value && neighborKeys.value.has(node.key)) return true;
  if (hoveredEdgeId.value && highlightedEdgeEndpoints.value.has(node.key)) {
    return true;
  }
  if (
    searchQuery.value.trim().length > 0 &&
    matchedNodeKeys.value.has(node.key)
  ) {
    return true;
  }
  return false;
}

function toggleNodeExpansion(node: LayoutNode) {
  if (
    showAllFields.value ||
    node.key === selectedTableKey.value ||
    node.columns.length <= COMPACT_COLUMNS
  ) {
    return;
  }
  const next = new Set(expandedNodeKeys.value);
  if (next.has(node.key)) {
    next.delete(node.key);
  } else {
    next.add(node.key);
  }
  expandedNodeKeys.value = next;
}

function layoutNodeKeys() {
  return baseGraph.value.nodes.map((node) => node.key).sort();
}

function isValidStoredLayout(
  value: unknown,
): value is StoredLayoutSnapshot {
  if (!value || typeof value !== "object") return false;
  const candidate = value as Partial<StoredLayoutSnapshot>;
  if (
    candidate.version !== 1 ||
    candidate.signature !== graphSignature.value ||
    typeof candidate.zoom !== "number" ||
    !Number.isFinite(candidate.zoom) ||
    typeof candidate.panX !== "number" ||
    !Number.isFinite(candidate.panX) ||
    typeof candidate.panY !== "number" ||
    !Number.isFinite(candidate.panY) ||
    typeof candidate.showAllFields !== "boolean" ||
    !candidate.nodePositions ||
    !Array.isArray(candidate.expandedNodeKeys)
  ) {
    return false;
  }
  const expectedKeys = layoutNodeKeys();
  const positionKeys = Object.keys(candidate.nodePositions).sort();
  if (
    positionKeys.length !== expectedKeys.length ||
    positionKeys.some((key, index) => key !== expectedKeys[index])
  ) {
    return false;
  }
  return expectedKeys.every((key) => {
    const point = candidate.nodePositions?.[key];
    return (
      Boolean(point) &&
      Number.isFinite(point?.x) &&
      Number.isFinite(point?.y)
    );
  });
}

function readStoredLayout(): StoredLayoutSnapshot | null {
  try {
    const raw = window.localStorage.getItem(diagramStorageKey.value);
    if (!raw) return null;
    const parsed: unknown = JSON.parse(raw);
    return isValidStoredLayout(parsed) ? parsed : null;
  } catch {
    return null;
  }
}

function currentLayoutSnapshot(): StoredLayoutSnapshot {
  return {
    version: 1,
    signature: graphSignature.value,
    nodePositions: Object.fromEntries(
      Object.entries(nodePositions.value).map(([key, point]) => [
        key,
        { ...point },
      ]),
    ),
    zoom: zoom.value,
    panX: panX.value,
    panY: panY.value,
    showAllFields: showAllFields.value,
    expandedNodeKeys: Array.from(expandedNodeKeys.value),
  };
}

function applyStoredLayout(snapshot: StoredLayoutSnapshot) {
  showAllFields.value = snapshot.showAllFields;
  expandedNodeKeys.value = new Set(
    snapshot.expandedNodeKeys.filter((key) =>
      layoutNodeKeys().includes(key),
    ),
  );
  nodePositions.value = Object.fromEntries(
    Object.entries(snapshot.nodePositions).map(([key, point]) => [
      key,
      { ...point },
    ]),
  );
  zoom.value = clamp(snapshot.zoom, MIN_ZOOM, MAX_ZOOM);
  panX.value = snapshot.panX;
  panY.value = snapshot.panY;
  lastFittedSignature.value = graphSignature.value;
}

function stageLayout() {
  const snapshot = currentLayoutSnapshot();
  try {
    window.localStorage.setItem(
      diagramStorageKey.value,
      JSON.stringify(snapshot),
    );
    stagedLayout.value = snapshot;
    layoutNoteError.value = false;
    layoutNote.value = "布局已暂存";
  } catch {
    layoutNoteError.value = true;
    layoutNote.value = "暂存失败";
  }
}

function restoreStagedLayout() {
  const snapshot = stagedLayout.value ?? readStoredLayout();
  if (!snapshot) {
    layoutNoteError.value = true;
    layoutNote.value = "没有可恢复的暂存";
    return;
  }
  applyStoredLayout(snapshot);
  layoutNoteError.value = false;
  layoutNote.value = "已恢复暂存布局";
}

function arrangeGraph() {
  const byRank = new Map<number, BaseNode[]>();
  for (const node of baseGraph.value.nodes) {
    const nodes = byRank.get(node.rank) ?? [];
    nodes.push(node);
    byRank.set(node.rank, nodes);
  }
  const positions: Record<string, Point> = {};
  let columnX = CANVAS_PADDING_X;
  const columnGap = hasSelfRelation.value
    ? SELF_LOOP_COLUMN_GAP
    : COLUMN_GAP;
  const ranks = Array.from(byRank.keys()).sort(
    (left, right) => left - right,
  );
  for (const rank of ranks) {
    const nodes = byRank.get(rank) ?? [];
    if (!isWorkflowView.value) {
      const sortedNodes = [...nodes].sort((left, right) =>
        left.label.localeCompare(right.label, "zh-CN"),
      );
      let cursorY = CANVAS_PADDING_Y;
      for (const node of sortedNodes) {
        const columnLayout = columnLayouts.value.get(node.key);
        const height = columnLayout?.height ?? nodeHeight(0, false);
        positions[node.key] = { x: columnX, y: cursorY };
        cursorY += height + NODE_GAP;
      }
      columnX += NODE_WIDTH + columnGap;
      continue;
    }
    const groups = new Map<string, { label: string; nodes: BaseNode[] }>();
    for (const node of nodes) {
      const group = groups.get(node.groupKey) ?? {
        label: node.groupLabel,
        nodes: [],
      };
      group.nodes.push(node);
      groups.set(node.groupKey, group);
    }
    const sortedGroups = Array.from(groups.values()).sort((left, right) =>
      left.label.localeCompare(right.label, "zh-CN"),
    );
    let cursorY = CANVAS_PADDING_Y + GROUP_HEADER_SPACE;
    for (const group of sortedGroups) {
      const sortedNodes = [...group.nodes].sort((left, right) =>
        left.label.localeCompare(right.label, "zh-CN"),
      );
      for (const node of sortedNodes) {
        const columnLayout = columnLayouts.value.get(node.key);
        const height = columnLayout?.height ?? nodeHeight(0, false);
        positions[node.key] = { x: columnX, y: cursorY };
        cursorY += height + NODE_GAP;
      }
      cursorY += GROUP_GAP - NODE_GAP;
    }
    columnX += NODE_WIDTH + columnGap;
  }
  nodePositions.value = positions;
}

function fitDiagram() {
  if (canvasSize.value.width <= 0 || canvasSize.value.height <= 0) return;
  if (layoutNodes.value.length === 0) return;
  const bounds = worldBounds.value;
  const inset = 24;
  const usableWidth = Math.max(canvasSize.value.width - inset * 2, 1);
  const usableHeight = Math.max(canvasSize.value.height - inset * 2, 1);
  const nextZoom = clamp(
    Math.min(usableWidth / bounds.width, usableHeight / bounds.height),
    MIN_ZOOM,
    1.05,
  );
  zoom.value = nextZoom;
  panX.value =
    (canvasSize.value.width - bounds.width * nextZoom) / 2 -
    bounds.minX * nextZoom;
  panY.value =
    (canvasSize.value.height - bounds.height * nextZoom) / 2 -
    bounds.minY * nextZoom;
  lastFittedSignature.value = graphSignature.value;
}

function initialAnchorNode() {
  const selected = nodeMap.value.get(selectedTableKey.value);
  if (selected) return selected;
  let best = layoutNodes.value[0] ?? null;
  let bestDegree = -1;
  for (const node of layoutNodes.value) {
    const degree = baseGraph.value.edges.filter(
      (edge) => edge.sourceKey === node.key || edge.targetKey === node.key,
    ).length;
    if (degree > bestDegree) {
      best = node;
      bestDegree = degree;
    }
  }
  return best;
}

function initialDiagramView() {
  if (canvasSize.value.width <= 0 || canvasSize.value.height <= 0) return;
  if (layoutNodes.value.length === 0) return;
  const bounds = worldBounds.value;
  const inset = 24;
  const usableWidth = Math.max(canvasSize.value.width - inset * 2, 1);
  const usableHeight = Math.max(canvasSize.value.height - inset * 2, 1);
  const fitZoom = Math.min(
    usableWidth / bounds.width,
    usableHeight / bounds.height,
  );
  if (fitZoom >= 0.95) {
    fitDiagram();
    return;
  }
  const anchor = initialAnchorNode();
  if (!anchor) return;
  zoom.value = 0.95;
  panX.value =
    canvasSize.value.width / 2 - (anchor.x + anchor.width / 2) * zoom.value;
  panY.value =
    canvasSize.value.height / 2 -
    (anchor.y + Math.min(anchor.height, 260) / 2) * zoom.value;
  lastFittedSignature.value = graphSignature.value;
}

function ensureInitialFit() {
  if (
    canvasSize.value.width <= 0 ||
    canvasSize.value.height <= 0 ||
    layoutNodes.value.length === 0
  ) {
    return;
  }
  if (lastFittedSignature.value === graphSignature.value) return;
  initialDiagramView();
}

function zoomAt(nextZoom: number, clientX: number, clientY: number) {
  const canvas = canvasRef.value;
  if (!canvas) return;
  layoutNote.value = "";
  layoutNoteError.value = false;
  const rect = canvas.getBoundingClientRect();
  const screenX = clientX - rect.left;
  const screenY = clientY - rect.top;
  const worldX = (screenX - panX.value) / zoom.value;
  const worldY = (screenY - panY.value) / zoom.value;
  const clamped =
    Math.round(clamp(nextZoom, MIN_ZOOM, MAX_ZOOM) * 100) / 100;
  panX.value = screenX - worldX * clamped;
  panY.value = screenY - worldY * clamped;
  zoom.value = clamped;
}

function zoomBy(factor: number) {
  const canvas = canvasRef.value;
  if (!canvas) return;
  const rect = canvas.getBoundingClientRect();
  zoomAt(
    zoom.value * factor,
    rect.left + rect.width / 2,
    rect.top + rect.height / 2,
  );
}

function resetZoom() {
  const canvas = canvasRef.value;
  if (!canvas) return;
  const rect = canvas.getBoundingClientRect();
  zoomAt(1, rect.left + rect.width / 2, rect.top + rect.height / 2);
}

function centerOnNode(key: string, minZoom = 0.9) {
  const node = nodeMap.value.get(key);
  if (!node) return;
  const nextZoom = clamp(
    Math.max(zoom.value, minZoom),
    MIN_ZOOM,
    MAX_ZOOM,
  );
  zoom.value = nextZoom;
  panX.value =
    canvasSize.value.width / 2 - (node.x + node.width / 2) * nextZoom;
  panY.value =
    canvasSize.value.height / 2 -
    (node.y + node.height / 2) * nextZoom;
}

function focusNode(key: string) {
  focusedNodeKey.value = key;
}

function clearFocus() {
  focusedNodeKey.value = "";
  hoveredNodeKey.value = "";
}

function focusFirstMatch() {
  const firstKey = matchedNodeKeys.value.values().next().value;
  if (!firstKey) return;
  focusedNodeKey.value = firstKey;
  centerOnNode(firstKey);
}

function openNode(node: LayoutNode) {
  if (node.external) return;
  emit("select-table", node.table);
}

function expandAllFields() {
  showAllFields.value = !showAllFields.value;
  layoutNote.value = "";
  layoutNoteError.value = false;
}

function arrangeAndFit() {
  arrangeGraph();
  layoutNote.value = "";
  layoutNoteError.value = false;
  void nextTick(() => fitDiagram());
}

function onCanvasWheel(event: WheelEvent) {
  const factor = Math.exp(-event.deltaY * 0.0014);
  zoomAt(zoom.value * factor, event.clientX, event.clientY);
}

function onCanvasPointerDown(event: PointerEvent) {
  if (event.button !== 0) return;
  const target = event.target as HTMLElement | null;
  if (
    target?.closest(
      ".er-table-node, .er-toolbar, .er-minimap, .er-legend, .er-zoom-controls",
    )
  ) {
    return;
  }
  panDrag = {
    pointerId: event.pointerId,
    startX: event.clientX,
    startY: event.clientY,
    originX: panX.value,
    originY: panY.value,
    moved: false,
  };
  panning.value = true;
  (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
}

function onCanvasPointerMove(event: PointerEvent) {
  if (!panDrag || panDrag.pointerId !== event.pointerId) return;
  const deltaX = event.clientX - panDrag.startX;
  const deltaY = event.clientY - panDrag.startY;
  if (Math.abs(deltaX) + Math.abs(deltaY) > 3) {
    panDrag.moved = true;
    layoutNote.value = "";
    layoutNoteError.value = false;
  }
  panX.value = panDrag.originX + deltaX;
  panY.value = panDrag.originY + deltaY;
}

function onCanvasPointerUp(event: PointerEvent) {
  if (!panDrag || panDrag.pointerId !== event.pointerId) return;
  if (!panDrag.moved) {
    clearFocus();
  }
  panDrag = null;
  panning.value = false;
}

function startNodeDrag(event: PointerEvent, node: LayoutNode) {
  if (event.button !== 0) return;
  event.preventDefault();
  nodeDrag = {
    key: node.key,
    startX: event.clientX,
    startY: event.clientY,
    originX: node.x,
    originY: node.y,
    moved: false,
  };
  window.addEventListener("pointermove", onNodePointerMove);
  window.addEventListener("pointerup", onNodePointerUp, { once: true });
  window.addEventListener("pointercancel", onNodePointerUp, { once: true });
}

function onNodePointerMove(event: PointerEvent) {
  if (!nodeDrag) return;
  const deltaX = (event.clientX - nodeDrag.startX) / zoom.value;
  const deltaY = (event.clientY - nodeDrag.startY) / zoom.value;
  if (Math.abs(deltaX) + Math.abs(deltaY) > 3) {
    nodeDrag.moved = true;
    layoutNote.value = "";
    layoutNoteError.value = false;
  }
  nodePositions.value = {
    ...nodePositions.value,
    [nodeDrag.key]: {
      x: nodeDrag.originX + deltaX,
      y: nodeDrag.originY + deltaY,
    },
  };
}

function onNodePointerUp() {
  if (nodeDrag && !nodeDrag.moved) {
    focusedNodeKey.value = nodeDrag.key;
  }
  nodeDrag = null;
  window.removeEventListener("pointermove", onNodePointerMove);
  window.removeEventListener("pointerup", onNodePointerUp);
  window.removeEventListener("pointercancel", onNodePointerUp);
}

function stopNodeDrag() {
  if (nodeDrag) {
    nodeDrag = null;
    window.removeEventListener("pointermove", onNodePointerMove);
    window.removeEventListener("pointerup", onNodePointerUp);
    window.removeEventListener("pointercancel", onNodePointerUp);
  }
}

function startGroupDrag(event: PointerEvent, group: GroupBox) {
  if (event.button !== 0) return;
  event.preventDefault();
  const origins: Record<string, Point> = {};
  for (const key of group.nodeKeys) {
    const position = nodePositions.value[key];
    if (position) {
      origins[key] = { ...position };
    }
  }
  if (Object.keys(origins).length === 0) return;
  groupDrag = {
    groupKey: group.key,
    startX: event.clientX,
    startY: event.clientY,
    origins,
    moved: false,
  };
  draggingGroupKey.value = group.key;
  window.addEventListener("pointermove", onGroupPointerMove);
  window.addEventListener("pointerup", onGroupPointerUp, { once: true });
  window.addEventListener("pointercancel", onGroupPointerUp, { once: true });
}

function onGroupPointerMove(event: PointerEvent) {
  if (!groupDrag) return;
  const deltaX = (event.clientX - groupDrag.startX) / zoom.value;
  const deltaY = (event.clientY - groupDrag.startY) / zoom.value;
  if (Math.abs(deltaX) + Math.abs(deltaY) > 3) {
    groupDrag.moved = true;
    layoutNote.value = "";
    layoutNoteError.value = false;
  }
  const nextPositions = { ...nodePositions.value };
  for (const [key, origin] of Object.entries(groupDrag.origins)) {
    nextPositions[key] = {
      x: origin.x + deltaX,
      y: origin.y + deltaY,
    };
  }
  nodePositions.value = nextPositions;
}

function onGroupPointerUp() {
  groupDrag = null;
  draggingGroupKey.value = "";
  window.removeEventListener("pointermove", onGroupPointerMove);
  window.removeEventListener("pointerup", onGroupPointerUp);
  window.removeEventListener("pointercancel", onGroupPointerUp);
}

function stopGroupDrag() {
  if (groupDrag) {
    onGroupPointerUp();
  }
}

function minimapWorldPoint(event: PointerEvent): Point | null {
  const svg = minimapRef.value;
  if (!svg) return null;
  const matrix = svg.getScreenCTM();
  if (!matrix) return null;
  const point = svg.createSVGPoint();
  point.x = event.clientX;
  point.y = event.clientY;
  const transformed = point.matrixTransform(matrix.inverse());
  return { x: transformed.x, y: transformed.y };
}

function centerViewportAt(worldX: number, worldY: number) {
  panX.value = canvasSize.value.width / 2 - worldX * zoom.value;
  panY.value = canvasSize.value.height / 2 - worldY * zoom.value;
}

function onMinimapPointerDown(event: PointerEvent) {
  if (event.button !== 0) return;
  event.preventDefault();
  minimapDragPointerId = event.pointerId;
  minimapRef.value?.setPointerCapture(event.pointerId);
  const point = minimapWorldPoint(event);
  if (point) centerViewportAt(point.x, point.y);
}

function onMinimapPointerMove(event: PointerEvent) {
  if (minimapDragPointerId !== event.pointerId) return;
  const point = minimapWorldPoint(event);
  if (point) centerViewportAt(point.x, point.y);
}

function onMinimapPointerUp(event: PointerEvent) {
  if (minimapDragPointerId !== event.pointerId) return;
  minimapDragPointerId = null;
  minimapRef.value?.releasePointerCapture(event.pointerId);
}

function groupStyle(group: GroupBox) {
  return {
    "--group-accent": group.accent,
    left: `${group.left}px`,
    top: `${group.top}px`,
    width: `${group.width}px`,
    height: `${group.height}px`,
  };
}

function nodeStyle(node: LayoutNode) {
  return {
    left: `${node.x}px`,
    top: `${node.y}px`,
    width: `${node.width}px`,
    height: `${node.height}px`,
  };
}

let exportMeasureCanvas: HTMLCanvasElement | null = null;

function svgNumber(value: number) {
  return Number.isFinite(value)
    ? Number(value.toFixed(2)).toString()
    : "0";
}

function escapeXml(value: string) {
  const entities: Record<string, string> = {
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&apos;",
  };
  return value.replace(/[&<>"']/g, (character) => entities[character] ?? character);
}

function measureExportText(text: string, font: string) {
  if (!exportMeasureCanvas) {
    exportMeasureCanvas = document.createElement("canvas");
  }
  const context = exportMeasureCanvas.getContext("2d");
  if (!context) return text.length * 8;
  context.font = font;
  return context.measureText(text).width;
}

function truncateExportText(text: string, maxWidth: number, font: string) {
  if (!text || maxWidth <= 0) return "";
  if (measureExportText(text, font) <= maxWidth) return text;
  const ellipsis = "…";
  let low = 0;
  let high = text.length;
  while (low < high) {
    const middle = Math.ceil((low + high) / 2);
    const candidate = `${text.slice(0, middle)}${ellipsis}`;
    if (measureExportText(candidate, font) <= maxWidth) {
      low = middle;
    } else {
      high = middle - 1;
    }
  }
  return low > 0 ? `${text.slice(0, low)}${ellipsis}` : ellipsis;
}

function readExportPalette() {
  const shell = document.querySelector<HTMLElement>(".er-shell");
  const rootStyle = getComputedStyle(shell ?? document.documentElement);
  const monoElement = shell?.querySelector<HTMLElement>(
    ".er-column-row, .er-node-title strong, .er-edge-label, .er-group-label",
  );
  const read = (name: string, fallback: string) =>
    rootStyle.getPropertyValue(name).trim() || fallback;
  return {
    bg: read("--bg-deep", "#0e0f10"),
    panel: read("--panel", "#181a1c"),
    panel2: read("--panel-2", "#1e2022"),
    panel3: read("--panel-3", "#26292c"),
    border: read("--border", "rgba(255,255,255,0.08)"),
    borderStrong: read("--border-strong", "rgba(255,255,255,0.16)"),
    text: read("--text", "#ececec"),
    muted: read("--muted", "#a6abb2"),
    subtle: read("--subtle", "#989fa8"),
    blue: read("--blue", "#4daafc"),
    teal: read("--teal", "#2dd4a3"),
    orange: read("--orange", "#f09a47"),
    red: read("--red", "#f17878"),
    fkColors: [
      read("--er-fk-0", "#2563eb"),
      read("--er-fk-1", "#0f766e"),
      read("--er-fk-2", "#b45309"),
      read("--er-fk-3", "#7c3aed"),
      read("--er-fk-4", "#be123c"),
    ],
    mono:
      (monoElement ? getComputedStyle(monoElement).fontFamily : "") ||
      rootStyle.getPropertyValue("--mono").trim() ||
      '"SFMono-Regular", Menlo, Consolas, monospace',
    fontScale:
      Number.parseFloat(rootStyle.getPropertyValue("--ui-font-scale")) || 1,
  };
}

type ExportPalette = ReturnType<typeof readExportPalette>;

type ExportTextAlign = "start" | "middle" | "end";

type ExportTextCommand = {
  x: number;
  y: number;
  text: string;
  fill: string;
  fontSize: number;
  fontWeight: number;
  font: string;
  align: ExportTextAlign;
};

function edgeExportColor(colorKey: EdgeColorKey, palette: ExportPalette) {
  switch (colorKey) {
    case "load":
      return palette.blue;
    case "map":
    case "agg":
      return palette.teal;
    case "fill":
      return palette.orange;
    case "view":
      return palette.blue;
    case "fk-0":
      return palette.fkColors[0];
    case "fk-1":
      return palette.fkColors[1];
    case "fk-2":
      return palette.fkColors[2];
    case "fk-3":
      return palette.fkColors[3];
    case "fk-4":
      return palette.fkColors[4];
    default:
      return palette.muted;
  }
}

function columnExportColor(type: string, palette: ExportPalette) {
  switch (columnTypeGroup(type)) {
    case "number":
      return palette.blue;
    case "text":
      return palette.teal;
    case "date":
      return palette.orange;
    case "bool":
      return palette.red;
    default:
      return palette.subtle;
  }
}

type ExportLabelBox = {
  left: number;
  top: number;
  right: number;
  bottom: number;
};

function exportBoxesOverlap(
  left: ExportLabelBox,
  right: ExportLabelBox,
) {
  return (
    left.left < right.right &&
    left.right > right.left &&
    left.top < right.bottom &&
    left.bottom > right.top
  );
}

function placeExportEdgeLabels(edgeFont: string) {
  const edges = layoutEdges.value.map((edge) => ({ ...edge }));
  const placed: ExportLabelBox[] = [];
  const order = edges
    .map((_, index) => index)
    .sort((left, right) => {
      const a = edges[left];
      const b = edges[right];
      if (a.labelY !== b.labelY) return a.labelY - b.labelY;
      if (a.labelX !== b.labelX) return a.labelX - b.labelX;
      return a.relation.name.localeCompare(
        b.relation.name,
        "zh-CN",
      );
    });
  const offsets = [0, 22, -22, 44, -44, 66, -66, 88, -88];
  for (const index of order) {
    const edge = edges[index];
    const label = truncateExportText(
      relationDisplayLabel(edge.relation),
      210,
      edgeFont,
    );
    const labelWidth = measureExportText(label, edgeFont) + 14;
    const labelHeight = 18;
    const horizontalRoute =
      edge.target.x >= edge.source.x + edge.source.width + 18 ||
      edge.target.x + edge.target.width + 18 <= edge.source.x;
    const axisX = horizontalRoute ? 0 : 1;
    const axisY = horizontalRoute ? 1 : 0;
    const baseX = edge.labelX;
    const baseY = edge.labelY;
    let chosenX = baseX;
    let chosenY = baseY;
    for (const offset of offsets) {
      const candidateX = baseX + axisX * offset;
      const candidateY = baseY + axisY * offset;
      const box: ExportLabelBox = {
        left: candidateX - labelWidth / 2,
        right: candidateX + labelWidth / 2,
        top: candidateY - labelHeight / 2,
        bottom: candidateY + labelHeight / 2,
      };
      const collidesLabel = placed.some((previous) =>
        exportBoxesOverlap(box, previous),
      );
      const collidesNode = layoutNodes.value.some((node) =>
        exportBoxesOverlap(box, {
          left: node.x - 2,
          right: node.x + node.width + 2,
          top: node.y - 2,
          bottom: node.y + node.height + 2,
        }),
      );
      if (!collidesLabel && !collidesNode) {
        chosenX = candidateX;
        chosenY = candidateY;
        break;
      }
    }
    edge.labelX = chosenX;
    edge.labelY = chosenY;
    placed.push({
      left: chosenX - labelWidth / 2,
      right: chosenX + labelWidth / 2,
      top: chosenY - labelHeight / 2,
      bottom: chosenY + labelHeight / 2,
    });
  }
  return edges;
}

function diagramExportBounds(
  edges: LayoutEdge[],
  edgeFont: string,
) {
  if (layoutNodes.value.length === 0) {
    return { minX: 0, minY: 0, width: 800, height: 600 };
  }

  let minX = Number.POSITIVE_INFINITY;
  let minY = Number.POSITIVE_INFINITY;
  let maxX = Number.NEGATIVE_INFINITY;
  let maxY = Number.NEGATIVE_INFINITY;
  for (const node of layoutNodes.value) {
    minX = Math.min(minX, node.x);
    minY = Math.min(minY, node.y);
    maxX = Math.max(maxX, node.x + node.width);
    maxY = Math.max(maxY, node.y + node.height);
  }
  for (const group of groupBoxes.value) {
    minX = Math.min(minX, group.left);
    minY = Math.min(minY, group.top);
    maxX = Math.max(maxX, group.left + group.width);
    maxY = Math.max(maxY, group.top + group.height);
  }
  if (hasSelfRelation.value) {
    const maxNodeRight = Math.max(
      ...layoutNodes.value.map((node) => node.x + node.width),
    );
    maxX = Math.max(maxX, maxNodeRight + SELF_LOOP_LABEL_SPACE);
  }
  for (const edge of edges) {
    const label = truncateExportText(
      relationDisplayLabel(edge.relation),
      210,
      edgeFont,
    );
    const labelWidth = measureExportText(label, edgeFont) + 14;
    const labelHeight = 18;
    minX = Math.min(minX, edge.labelX - labelWidth / 2);
    maxX = Math.max(maxX, edge.labelX + labelWidth / 2);
    minY = Math.min(minY, edge.labelY - labelHeight / 2);
    maxY = Math.max(maxY, edge.labelY + labelHeight / 2);
  }

  const padding = 28;
  minX -= padding;
  minY -= padding;
  maxX += padding;
  maxY += padding;
  if (maxX - minX < 640) maxX = minX + 640;
  if (maxY - minY < 480) maxY = minY + 480;
  return {
    minX,
    minY,
    width: maxX - minX,
    height: maxY - minY,
  };
}

function buildERDiagramSvg(options: { omitText?: boolean } = {}) {
  const palette = readExportPalette();
  const mono = escapeXml(palette.mono);
  const scale = palette.fontScale;
  const columnFontSize = 12 * scale;
  const typeFontSize = 10.5 * scale;
  const headerFontSize = 12.5 * scale;
  const kindFontSize = 9 * scale;
  const groupFontSize = 10 * scale;
  const edgeLabelFontSize = 10 * scale;
  const glyphFontSize = 10 * scale;
  const columnFont = `500 ${columnFontSize}px ${palette.mono}`;
  const typeFont = `400 ${typeFontSize}px ${palette.mono}`;
  const headerFont = `600 ${headerFontSize}px ${palette.mono}`;
  const groupFont = `700 ${groupFontSize}px ${palette.mono}`;
  const edgeFont = `400 ${edgeLabelFontSize}px ${palette.mono}`;
  const kindFont = `700 ${kindFontSize}px ${palette.mono}`;
  const footerFont = `400 ${10 * scale}px ${palette.mono}`;
  const exportEdges = placeExportEdgeLabels(edgeFont);
  const bounds = diagramExportBounds(exportEdges, edgeFont);
  const width = Math.ceil(bounds.width);
  const height = Math.ceil(bounds.height);
  const parts: string[] = [];
  const includeText = !options.omitText;
  const textCommands: ExportTextCommand[] = [];
  const pushText = (command: ExportTextCommand) => {
    textCommands.push(command);
    if (!includeText) return;
    const anchor =
      command.align === "start"
        ? ""
        : ` text-anchor="${command.align}"`;
    const weight =
      command.fontWeight === 400
        ? ""
        : ` font-weight="${command.fontWeight}"`;
    parts.push(
      `<text x="${svgNumber(command.x)}" y="${svgNumber(command.y)}"${anchor} fill="${command.fill}" font-family="${mono}" font-size="${svgNumber(command.fontSize)}"${weight}>${escapeXml(command.text)}</text>`,
    );
  };

  parts.push(
    `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="${svgNumber(bounds.minX)} ${svgNumber(bounds.minY)} ${width} ${height}">`,
  );
  parts.push(
    `<title>${escapeXml(
      isWorkflowView.value
        ? "Data Workflow"
        : `${props.info.table.name} ER Diagram`,
    )}</title>`,
  );
  parts.push("<defs>");
  parts.push(
    `<pattern id="er-export-dots" width="22" height="22" patternUnits="userSpaceOnUse"><circle cx="1" cy="1" r="1" fill="${palette.borderStrong}" fill-opacity="0.42"/></pattern>`,
  );
  for (const key of Object.keys(EDGE_MARKER_COLORS) as EdgeColorKey[]) {
    const color = edgeExportColor(key, palette);
    parts.push(
      `<marker id="er-export-arrow-${key}" viewBox="0 0 12 12" markerWidth="8" markerHeight="8" refX="10.5" refY="6" orient="auto" markerUnits="userSpaceOnUse"><path d="M 1 1 L 11 6 L 1 11 Z" fill="${color}"/></marker>`,
    );
    parts.push(
      `<marker id="er-export-dot-${key}" viewBox="0 0 12 12" markerWidth="8" markerHeight="8" refX="6" refY="6" orient="auto" markerUnits="userSpaceOnUse"><circle cx="6" cy="6" r="2.8" fill="${color}"/></marker>`,
    );
    for (const marker of CARDINALITY_MARKER_PATHS) {
      parts.push(
        `<marker id="er-export-card-${marker.key}-${key}" viewBox="0 0 16 14" markerWidth="16" markerHeight="14" refX="15" refY="7" orient="auto-start-reverse" markerUnits="userSpaceOnUse"><path d="${marker.path}" fill="none" stroke="${color}" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></marker>`,
      );
    }
  }
  parts.push("</defs>");
  parts.push(
    `<rect x="${svgNumber(bounds.minX)}" y="${svgNumber(bounds.minY)}" width="${width}" height="${height}" fill="${palette.bg}"/>`,
  );
  parts.push(
    `<rect x="${svgNumber(bounds.minX)}" y="${svgNumber(bounds.minY)}" width="${width}" height="${height}" fill="url(#er-export-dots)"/>`,
  );

  const groupAccents = [
    palette.blue,
    palette.teal,
    palette.orange,
    palette.red,
  ];
  groupBoxes.value.forEach((group, index) => {
    const accent = groupAccents[index % groupAccents.length];
    parts.push(
      `<g id="er-export-group-${index}" data-label="${escapeXml(group.label)}">`,
    );
    parts.push(
      `<rect x="${svgNumber(group.left)}" y="${svgNumber(group.top)}" width="${svgNumber(group.width)}" height="${svgNumber(group.height)}" rx="16" fill="${accent}" fill-opacity="0.05" stroke="${accent}" stroke-opacity="0.52" stroke-width="1.2" stroke-dasharray="6 5"/>`,
    );
    const label = truncateExportText(
      group.label,
      Math.max(40, group.width - 54),
      groupFont,
    );
    const labelWidth = measureExportText(label, groupFont) + 22;
    const labelX = group.left + 14;
    const labelY = group.top + 10;
    parts.push(
      `<rect x="${svgNumber(labelX)}" y="${svgNumber(labelY)}" width="${svgNumber(labelWidth)}" height="20" rx="10" fill="${palette.panel}" stroke="${accent}" stroke-opacity="0.5" stroke-width="1"/>`,
    );
    pushText({
      x: labelX + 11,
      y: labelY + 10 + groupFontSize * 0.35,
      text: label,
      fill: accent,
      fontSize: groupFontSize,
      fontWeight: 700,
      font: groupFont,
      align: "start",
    });
    parts.push("</g>");
  });

  exportEdges.forEach((edge, index) => {
    const color = edgeExportColor(edge.colorKey, palette);
    const markerPair = cardinalityMarkerPair(edge.relation);
    const markerStart = markerPair
      ? `url(#er-export-card-${markerPair[0]}-${edge.colorKey})`
      : `url(#er-export-dot-${edge.colorKey})`;
    const markerEnd = markerPair
      ? `url(#er-export-card-${markerPair[1]}-${edge.colorKey})`
      : `url(#er-export-arrow-${edge.colorKey})`;
    const label = truncateExportText(
      relationDisplayLabel(edge.relation),
      210,
      edgeFont,
    );
    const labelWidth = measureExportText(label, edgeFont) + 14;
    const labelHeight = 18;
    parts.push(
      `<g id="er-export-edge-${index}" data-label="${escapeXml(edge.relation.name)}">`,
    );
    parts.push(
      `<path d="${edge.path}" fill="none" stroke="${color}" stroke-width="1.55" stroke-linecap="round" stroke-linejoin="round" marker-start="${markerStart}" marker-end="${markerEnd}"/>`,
    );
    parts.push(
      `<rect x="${svgNumber(edge.labelX - labelWidth / 2)}" y="${svgNumber(edge.labelY - labelHeight / 2)}" width="${svgNumber(labelWidth)}" height="${labelHeight}" rx="9" fill="${palette.panel}" fill-opacity="0.96" stroke="${color}" stroke-opacity="0.48"/>`,
    );
    pushText({
      x: edge.labelX,
      y: edge.labelY + edgeLabelFontSize * 0.35,
      text: label,
      fill: palette.text,
      fontSize: edgeLabelFontSize,
      fontWeight: 400,
      font: edgeFont,
      align: "middle",
    });
    parts.push("</g>");
  });

  layoutNodes.value.forEach((node, index) => {
    const selected = node.key === selectedTableKey.value;
    const border = selected ? palette.orange : palette.borderStrong;
    parts.push(
      `<clipPath id="er-export-node-clip-${index}"><rect x="${svgNumber(node.x)}" y="${svgNumber(node.y)}" width="${svgNumber(node.width)}" height="${svgNumber(node.height)}" rx="11"/></clipPath>`,
    );
    parts.push(
      `<g id="er-export-node-${index}" data-label="${escapeXml(node.label)}">`,
    );
    parts.push(
      `<rect x="${svgNumber(node.x)}" y="${svgNumber(node.y)}" width="${svgNumber(node.width)}" height="${svgNumber(node.height)}" rx="11" fill="${palette.panel}" stroke="${border}" stroke-width="${selected ? 2 : 1}"/>`,
    );
    parts.push(`<g clip-path="url(#er-export-node-clip-${index})">`);
    parts.push(
      `<rect x="${svgNumber(node.x)}" y="${svgNumber(node.y)}" width="${svgNumber(node.width)}" height="${HEADER_HEIGHT}" fill="${palette.panel3}" fill-opacity="0.62"/>`,
    );
    parts.push(
      `<line x1="${svgNumber(node.x)}" y1="${svgNumber(node.y + HEADER_HEIGHT)}" x2="${svgNumber(node.x + node.width)}" y2="${svgNumber(node.y + HEADER_HEIGHT)}" stroke="${palette.border}" stroke-width="1"/>`,
    );
    const kindLabel = nodeKindLabel(node.tableType, node.external);
    const kindText = truncateExportText(kindLabel, 86, kindFont);
    const kindWidth = measureExportText(kindText, kindFont) + 10;
    const chipX = node.x + 10;
    const chipY = node.y + (HEADER_HEIGHT - 16) / 2;
    const kindColor = /VIEW/i.test(kindLabel)
      ? palette.blue
      : node.external
        ? palette.teal
        : palette.subtle;
    parts.push(
      `<rect x="${svgNumber(chipX)}" y="${svgNumber(chipY)}" width="${svgNumber(kindWidth)}" height="16" rx="4" fill="${palette.panel}" stroke="${kindColor}" stroke-opacity="0.45" stroke-width="1"/>`,
    );
    pushText({
      x: chipX + 5,
      y: chipY + 8 + kindFontSize * 0.35,
      text: kindText,
      fill: kindColor,
      fontSize: kindFontSize,
      fontWeight: 700,
      font: kindFont,
      align: "start",
    });
    const nameX = chipX + kindWidth + 8;
    const nameText = truncateExportText(
      node.label,
      Math.max(30, node.width - (nameX - node.x) - 10),
      headerFont,
    );
    pushText({
      x: nameX,
      y: node.y + HEADER_HEIGHT / 2 + headerFontSize * 0.35,
      text: nameText,
      fill: palette.text,
      fontSize: headerFontSize,
      fontWeight: 600,
      font: headerFont,
      align: "start",
    });

    node.visible.forEach((column, columnIndex) => {
      const rowY =
        node.y + HEADER_HEIGHT + COLUMNS_PADDING + columnIndex * COLUMN_HEIGHT;
      const rowCenter = rowY + COLUMN_HEIGHT / 2;
      if (column.isKey) {
        parts.push(
          `<rect x="${svgNumber(node.x)}" y="${svgNumber(rowY)}" width="${svgNumber(node.width)}" height="${COLUMN_HEIGHT}" fill="${palette.orange}" fill-opacity="0.08"/>`,
        );
      } else if (column.isRelevant) {
        parts.push(
          `<rect x="${svgNumber(node.x)}" y="${svgNumber(rowY)}" width="${svgNumber(node.width)}" height="${COLUMN_HEIGHT}" fill="${palette.blue}" fill-opacity="0.09"/>`,
        );
      }
      if (column.isKey) {
        parts.push(
          `<circle cx="${svgNumber(node.x + 10)}" cy="${svgNumber(rowCenter)}" r="2.6" fill="none" stroke="${palette.orange}" stroke-width="1.4"/>`,
        );
        parts.push(
          `<path d="M ${svgNumber(node.x + 13)} ${svgNumber(rowCenter)} H ${svgNumber(node.x + 19)} M ${svgNumber(node.x + 17)} ${svgNumber(rowCenter)} v 2" fill="none" stroke="${palette.orange}" stroke-width="1.4" stroke-linecap="round"/>`,
        );
      } else {
        const glyph = column.type ? columnTypeGlyph(column.type) : "•";
        const glyphColor = column.type
          ? columnExportColor(column.type, palette)
          : palette.subtle;
        pushText({
          x: node.x + 10,
          y: rowCenter + glyphFontSize * 0.35,
          text: glyph,
          fill: glyphColor,
          fontSize: glyphFontSize,
          fontWeight: 700,
          font: kindFont,
          align: "start",
        });
      }
      const typeText = column.type
        ? truncateExportText(
            column.type,
            Math.max(30, node.width * 0.38),
            typeFont,
          )
        : "";
      const typeWidth = typeText
        ? measureExportText(typeText, typeFont)
        : 0;
      const columnName = truncateExportText(
        column.name,
        Math.max(
          30,
          node.width - 44 - (typeWidth > 0 ? typeWidth + 8 : 0),
        ),
        columnFont,
      );
      pushText({
        x: node.x + 26,
        y: rowCenter + columnFontSize * 0.35,
        text: columnName,
        fill: palette.text,
        fontSize: columnFontSize,
        fontWeight: 500,
        font: columnFont,
        align: "start",
      });
      if (typeText) {
        pushText({
          x: node.x + node.width - 10,
          y: rowCenter + typeFontSize * 0.35,
          text: typeText,
          fill: palette.subtle,
          fontSize: typeFontSize,
          fontWeight: 400,
          font: typeFont,
          align: "end",
        });
      }
    });

    if (node.hasFooter) {
      const footerY = node.y + node.height - FOOTER_HEIGHT;
      const footerText =
        node.hidden > 0
          ? `+${node.hidden} 个字段`
          : `共 ${node.columns.length} 个字段`;
      parts.push(
        `<line x1="${svgNumber(node.x)}" y1="${svgNumber(footerY)}" x2="${svgNumber(node.x + node.width)}" y2="${svgNumber(footerY)}" stroke="${palette.border}" stroke-width="1"/>`,
      );
      pushText({
        x: node.x + 10,
        y: footerY + FOOTER_HEIGHT / 2 + 10 * scale * 0.35,
        text: footerText,
        fill: palette.blue,
        fontSize: 10 * scale,
        fontWeight: 400,
        font: footerFont,
        align: "start",
      });
    }
    parts.push("</g>");
    parts.push("</g>");
  });
  parts.push("</svg>");
  return {
    svg: parts.join(""),
    width,
    height,
    bounds,
    textCommands,
  };
}

async function rasterizeSvgToPng(
  svg: string,
  width: number,
  height: number,
  bounds: { minX: number; minY: number },
  textCommands: ExportTextCommand[],
) {
  const maxDimension = 8192;
  const scale = Math.min(
    2,
    maxDimension / Math.max(width, 1),
    maxDimension / Math.max(height, 1),
  );
  const effectiveScale = Math.max(0.5, scale);
  const canvas = document.createElement("canvas");
  canvas.width = Math.ceil(width * effectiveScale);
  canvas.height = Math.ceil(height * effectiveScale);
  const context = canvas.getContext("2d");
  if (!context) {
    throw new Error("当前环境不支持 Canvas 图片导出");
  }
  const image = new Image();
  const source = `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`;
  await new Promise<void>((resolve, reject) => {
    image.onload = () => resolve();
    image.onerror = () => reject(new Error("ER 图渲染失败，无法生成 PNG"));
    image.src = source;
  });
  context.imageSmoothingEnabled = true;
  context.imageSmoothingQuality = "high";
  context.scale(effectiveScale, effectiveScale);
  context.drawImage(image, 0, 0, width, height);
  context.textBaseline = "alphabetic";
  for (const command of textCommands) {
    context.font = command.font;
    context.fillStyle = command.fill;
    context.textAlign =
      command.align === "middle" ? "center" : command.align;
    context.fillText(
      command.text,
      command.x - bounds.minX,
      command.y - bounds.minY,
    );
  }
  return await new Promise<Blob>((resolve, reject) => {
    canvas.toBlob((blob) => {
      if (blob) {
        resolve(blob);
      } else {
        reject(new Error("PNG 编码失败"));
      }
    }, "image/png");
  });
}

function bytesToBase64(bytes: Uint8Array) {
  let binary = "";
  const chunkSize = 0x8000;
  for (let index = 0; index < bytes.length; index += chunkSize) {
    binary += String.fromCharCode(
      ...bytes.subarray(index, index + chunkSize),
    );
  }
  return btoa(binary);
}

function exportFileStem() {
  if (isWorkflowView.value) return "er-diagram-workflow";
  const raw = (props.info.table.name || "er-diagram").trim();
  const safe =
    raw
      .replace(/[\\/:*?"<>|\r\n\t]+/g, "_")
      .replace(/^\.+/, "")
      .slice(0, 80) || "er-diagram";
  return `er-diagram-${safe}`;
}

async function saveERDiagramFile(
  filename: string,
  bytes: Uint8Array,
  mime: string,
) {
  let app: Backend | null = null;
  try {
    app = backend();
  } catch {
    app = null;
  }
  if (app && typeof app.SaveERDiagram === "function") {
    const path = await app.SaveERDiagram(
      filename,
      bytesToBase64(bytes),
    );
    if (path) {
      exportError.value = false;
      exportNote.value = `已导出：${path}`;
    }
    return;
  }
  const blob = new Blob([bytes], { type: mime });
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  document.body.appendChild(link);
  link.click();
  link.remove();
  URL.revokeObjectURL(url);
  exportError.value = false;
  exportNote.value = `已导出：${filename}`;
}

async function exportDiagram(format: "svg" | "png") {
  if (exportBusy.value || layoutNodes.value.length === 0) return;
  exportOpen.value = false;
  exportBusy.value = format;
  exportNote.value = "";
  exportError.value = false;
  try {
    const diagram = buildERDiagramSvg({
      omitText: format === "png",
    });
    let bytes: Uint8Array;
    let mime: string;
    if (format === "svg") {
      bytes = new TextEncoder().encode(diagram.svg);
      mime = "image/svg+xml;charset=utf-8";
    } else {
      const blob = await rasterizeSvgToPng(
        diagram.svg,
        diagram.width,
        diagram.height,
        diagram.bounds,
        diagram.textCommands,
      );
      bytes = new Uint8Array(await blob.arrayBuffer());
      mime = "image/png";
    }
    await saveERDiagramFile(
      `${exportFileStem()}.${format}`,
      bytes,
      mime,
    );
  } catch (error) {
    exportError.value = true;
    exportNote.value = errorMessage(error);
  } finally {
    exportBusy.value = "";
  }
}

function toggleExportMenu() {
  if (exportBusy.value) return;
  exportOpen.value = !exportOpen.value;
}

function closeExportMenu(event: PointerEvent) {
  if (
    event.target instanceof Element &&
    event.target.closest(".er-export-menu")
  ) {
    return;
  }
  exportOpen.value = false;
}

watch(
  [graphSignature, diagramStorageKey],
  async () => {
    focusedNodeKey.value = "";
    hoveredNodeKey.value = "";
    hoveredEdgeId.value = "";
    lastFittedSignature.value = "";
    layoutNote.value = "";
    layoutNoteError.value = false;

    const stored = readStoredLayout();
    stagedLayout.value = stored;

    await nextTick();

    if (stored) {
      applyStoredLayout(stored);
      layoutNote.value = "已恢复暂存布局";
      return;
    }

    expandedNodeKeys.value = new Set();
    arrangeGraph();
    await nextTick();
    ensureInitialFit();
  },
  { immediate: true },
);

watch(
  canvasSize,
  () => {
    ensureInitialFit();
  },
  { deep: true },
);

onMounted(() => {
  document.addEventListener("pointerdown", closeExportMenu);
  if (!canvasRef.value) return;
  resizeObserver = new ResizeObserver((entries) => {
    const entry = entries[0];
    if (!entry) return;
    canvasSize.value = {
      width: entry.contentRect.width,
      height: entry.contentRect.height,
    };
  });
  resizeObserver.observe(canvasRef.value);
});

onBeforeUnmount(() => {
  document.removeEventListener("pointerdown", closeExportMenu);
  resizeObserver?.disconnect();
  stopNodeDrag();
  stopGroupDrag();
});
</script>

<template>
  <section class="er-shell">
    <header class="er-head">
      <div>
        <span class="eyebrow">{{ diagramEyebrow }}</span>
        <h3>{{ diagramTitle }}</h3>
      </div>
      <div class="er-head-meta">
        <span>{{ layoutNodes.length }} 张表</span>
        <span>{{ layoutEdges.length }} 条关系</span>
      </div>
    </header>

    <div v-if="layoutNodes.length > 0" class="er-toolbar">
      <label class="search-field er-search">
        <AppIcon name="search" :size="13" />
        <input
          v-model="searchQuery"
          type="search"
          :placeholder="searchPlaceholder"
          :aria-label="searchPlaceholder"
          @keydown.enter.prevent="focusFirstMatch"
        />
        <button
          v-if="searchQuery"
          type="button"
          class="er-search-clear"
          aria-label="清空搜索"
          @click="searchQuery = ''"
        >
          ×
        </button>
      </label>
      <span v-if="searchQuery" class="er-search-count">
        {{ matchedNodeKeys.size }} 张匹配
      </span>
      <button
        v-if="focusedNode"
        type="button"
        class="er-focus-chip"
        title="清除聚焦"
        @click="clearFocus"
      >
        <span>聚焦 {{ focusedNode.label }}</span>
        <span aria-hidden="true">×</span>
      </button>

      <div class="er-toolbar-spacer"></div>

      <div class="er-toolbar-actions">
        <button
          v-if="!isWorkflowView"
          type="button"
          class="ghost-button small"
          :aria-pressed="showAllFields"
          @click="expandAllFields"
        >
          {{ showAllFields ? "精简字段" : "全部字段" }}
        </button>
        <button
          type="button"
          class="ghost-button small"
          @click="stageLayout"
        >
          <AppIcon name="save" :size="12" />
          暂存布局
        </button>
        <button
          type="button"
          class="ghost-button small"
          :disabled="!stagedLayout"
          @click="restoreStagedLayout"
        >
          恢复暂存
        </button>
        <button
          type="button"
          class="ghost-button small"
          @click="arrangeAndFit"
        >
          <AppIcon name="refresh" :size="12" />
          自动排布
        </button>
        <button
          type="button"
          class="ghost-button small"
          @click="fitDiagram"
        >
          适应画布
        </button>
        <div class="er-zoom-controls" aria-label="缩放控制">
          <button
            type="button"
            aria-label="缩小"
            @click="zoomBy(0.85)"
          >
            −
          </button>
          <button
            type="button"
            class="er-zoom-value"
            title="重置为 100%"
            @click="resetZoom"
          >
            {{ Math.round(zoom * 100) }}%
          </button>
          <button
            type="button"
            aria-label="放大"
            @click="zoomBy(1.18)"
          >
            +
          </button>
        </div>
        <span
          v-if="layoutNote"
          class="er-layout-note"
          :class="{ 'is-error': layoutNoteError }"
          aria-live="polite"
          :title="layoutNote"
        >
          {{ layoutNote }}
        </span>
        <span
          v-if="exportNote"
          class="er-export-note"
          :class="{ 'is-error': exportError }"
          :title="exportNote"
        >
          {{ exportNote }}
        </span>
        <div class="er-export-menu">
          <button
            type="button"
            class="ghost-button small"
            :disabled="exportBusy !== ''"
            :aria-expanded="exportOpen"
            aria-haspopup="menu"
            @click="toggleExportMenu"
          >
            <AppIcon name="download" :size="12" />
            {{
              exportBusy === "svg"
                ? "导出 SVG…"
                : exportBusy === "png"
                  ? "导出 PNG…"
                  : "导出"
            }}
          </button>
          <div
            v-if="exportOpen"
            class="er-export-popover"
            role="menu"
          >
            <div class="er-export-head">
              <strong>
                {{ isWorkflowView ? "导出整体流程" : "导出 ER 图" }}
              </strong>
              <span>{{ layoutNodes.length }} 张表</span>
            </div>
            <p class="er-export-hint">
              导出完整图谱，不受当前缩放和视口裁剪影响。
            </p>
            <button
              type="button"
              class="er-export-option"
              role="menuitem"
              :disabled="exportBusy !== ''"
              @click="exportDiagram('svg')"
            >
              <strong>SVG 矢量图</strong>
              <small>无限缩放，适合编辑、印刷和再加工</small>
            </button>
            <button
              type="button"
              class="er-export-option"
              role="menuitem"
              :disabled="exportBusy !== ''"
              @click="exportDiagram('png')"
            >
              <strong>PNG 高清图</strong>
              <small>2x 像素密度，适合汇报和分享</small>
            </button>
          </div>
        </div>
      </div>
    </div>

    <div v-if="layoutNodes.length === 0" class="er-empty">
      <AppIcon name="workflow" :size="32" />
      <strong>{{ emptyTitleText }}</strong>
      <p>{{ emptyDescriptionText }}</p>
    </div>

    <div
      v-else
      ref="canvasRef"
      class="er-canvas"
      :class="{ 'is-panning': panning }"
      aria-label="ER 关系图画布"
      @wheel.prevent="onCanvasWheel"
      @pointerdown="onCanvasPointerDown"
      @pointermove="onCanvasPointerMove"
      @pointerup="onCanvasPointerUp"
      @pointercancel="onCanvasPointerUp"
    >
      <div
        class="er-world"
        :style="{
          width: `${worldCanvasSize.width}px`,
          height: `${worldCanvasSize.height}px`,
          transform: worldTransform,
        }"
      >
        <div
          v-for="group in groupBoxes"
          :key="group.key"
          class="er-group-box"
          :class="{ 'is-dragging': draggingGroupKey === group.key }"
          :style="groupStyle(group)"
          :title="`${group.label}：拖动整层`"
          @pointerdown.stop="startGroupDrag($event, group)"
        >
          <span class="er-group-label">
            <span class="er-group-grip" aria-hidden="true">⋮⋮</span>
            {{ group.label }}
          </span>
        </div>

        <svg
          class="er-edge-layer"
          :viewBox="`0 0 ${worldCanvasSize.width} ${worldCanvasSize.height}`"
          preserveAspectRatio="none"
          aria-hidden="true"
        >
          <defs>
            <template
              v-for="(color, key) in EDGE_MARKER_COLORS"
              :key="key"
            >
              <marker
                :id="`er-arrow-${key}`"
                viewBox="0 0 12 12"
                markerWidth="8"
                markerHeight="8"
                refX="10.5"
                refY="6"
                orient="auto"
                markerUnits="userSpaceOnUse"
              >
                <path
                  d="M 1 1 L 11 6 L 1 11 Z"
                  :style="{ fill: color }"
                />
              </marker>
              <marker
                :id="`er-dot-${key}`"
                viewBox="0 0 12 12"
                markerWidth="8"
                markerHeight="8"
                refX="6"
                refY="6"
                orient="auto"
                markerUnits="userSpaceOnUse"
              >
                <circle cx="6" cy="6" r="2.8" :style="{ fill: color }" />
              </marker>
              <marker
                v-for="marker in CARDINALITY_MARKER_PATHS"
                :id="`er-card-${marker.key}-${key}`"
                :key="`${key}-${marker.key}`"
                viewBox="0 0 16 14"
                markerWidth="16"
                markerHeight="14"
                refX="15"
                refY="7"
                orient="auto-start-reverse"
                markerUnits="userSpaceOnUse"
              >
                <path
                  :d="marker.path"
                  fill="none"
                  :style="{ stroke: color }"
                  stroke-width="1.5"
                  stroke-linecap="round"
                  stroke-linejoin="round"
                />
              </marker>
            </template>
          </defs>
          <g
            v-for="(edge, edgeIndex) in layoutEdges"
            :key="edge.id"
            class="er-edge-group"
          >
            <path
              :d="edge.path"
              class="er-edge-path"
              :class="[
                `er-edge--${edge.colorKey}`,
                {
                  'is-highlighted': edge.highlighted,
                  'is-dimmed': edge.dimmed,
                },
              ]"
              :marker-start="edgeMarkerStart(edge)"
              :marker-end="edgeMarkerEnd(edge)"
            />
            <path
              :d="edge.path"
              class="er-edge-flow"
              :class="[
                `er-edge--${edge.colorKey}`,
                {
                  'is-highlighted': edge.highlighted,
                  'is-dimmed': edge.dimmed,
                },
              ]"
              :style="{ animationDelay: edgeFlowDelay(edgeIndex) }"
            />
            <path
              :d="edge.path"
              class="er-edge-hit"
              @mouseenter="hoveredEdgeId = edge.id"
              @mouseleave="hoveredEdgeId = ''"
            />
          </g>
        </svg>

        <div
          v-for="edge in layoutEdges"
          :key="`label-${edge.id}`"
          class="er-edge-label"
          :class="[
            `er-edge-label--${edge.colorKey}`,
            {
              'is-highlighted': edge.highlighted,
              'is-dimmed': edge.dimmed,
            },
          ]"
          :style="{
            left: `${edge.labelX}px`,
            top: `${edge.labelY}px`,
          }"
          :title="relationTitle(edge.relation)"
          @mouseenter="hoveredEdgeId = edge.id"
          @mouseleave="hoveredEdgeId = ''"
        >
          <span class="er-edge-name">{{ relationLabel(edge.relation) }}</span>
          <span
            v-if="relationCardinality(edge.relation)"
            class="er-edge-cardinality"
          >
            {{ relationCardinality(edge.relation) }}
          </span>
        </div>

        <article
          v-for="node in layoutNodes"
          :key="node.key"
          class="er-table-node"
          :class="{
            selected: node.key === selectedTableKey,
            focused: isNodeFocused(node),
            highlighted: isNodeHighlighted(node),
            dimmed: isNodeDimmed(node),
            external: node.external,
          }"
          :style="nodeStyle(node)"
          :aria-label="
            isWorkflowView
              ? node.label
              : `${node.label}，${node.columns.length} 个字段`
          "
          tabindex="0"
          :title="node.external ? node.label : '拖动移动 · 双击打开表'"
          @pointerdown="startNodeDrag($event, node)"
          @keydown.enter.prevent="focusNode(node.key)"
          @dblclick.stop="openNode(node)"
          @mouseenter="hoveredNodeKey = node.key"
          @mouseleave="hoveredNodeKey = ''"
        >
          <div class="er-node-head">
            <div class="er-node-title">
              <span
                class="er-node-kind"
                :class="nodeKindClass(node.tableType, node.external)"
              >
                {{ nodeKindLabel(node.tableType, node.external) }}
              </span>
              <strong>{{ node.label }}</strong>
            </div>
            <button
              v-if="!node.external"
              type="button"
              class="er-node-open"
              title="打开表"
              aria-label="打开表"
              @pointerdown.stop
              @click.stop="openNode(node)"
              @dblclick.stop
            >
              <AppIcon name="external" :size="12" />
            </button>
          </div>

          <template v-if="!isWorkflowView">
            <div v-if="node.visible.length > 0" class="er-node-columns">
              <div
                v-for="column in node.visible"
                :key="column.name"
                class="er-column-row"
                :class="{
                  'is-relevant': column.isRelevant,
                  'is-key': column.isKey,
                }"
                :title="`${column.name}${column.type ? ` · ${column.type}` : ''}`"
              >
                <span class="er-column-icon">
                  <svg
                    v-if="column.isKey"
                    class="er-key-icon"
                    viewBox="0 0 16 16"
                    aria-hidden="true"
                  >
                    <circle cx="5" cy="8" r="2.7" />
                    <path d="M7.7 8H14M11.8 8v2.2M13.8 8v1.4" />
                  </svg>
                  <span
                    v-else-if="column.type"
                    class="er-type-glyph"
                    :class="`type-${columnTypeGroup(column.type)}`"
                  >
                    {{ columnTypeGlyph(column.type) }}
                  </span>
                  <span v-else class="er-type-glyph type-other">•</span>
                </span>
                <span class="er-column-name">{{ column.name }}</span>
                <span v-if="column.type" class="er-column-type">
                  {{ column.type }}
                </span>
              </div>
            </div>
            <div v-else class="er-node-empty">无字段信息</div>
          </template>

          <button
            v-if="!isWorkflowView && (node.hasFooter || node.hidden > 0)"
            type="button"
            class="er-node-footer"
            @pointerdown.stop
            @click.stop="toggleNodeExpansion(node)"
            @dblclick.stop
          >
            <template v-if="node.hidden > 0">
              +{{ node.hidden }} 个字段
            </template>
            <template v-else>收起字段</template>
          </button>
        </article>
      </div>

      <div v-if="legendItems.length > 0" class="er-legend">
        <span
          v-for="item in legendItems"
          :key="item.key"
          class="er-legend-item"
        >
          <i :class="`er-legend-swatch er-edge--${item.key}`"></i>
          {{ item.label }}
        </span>
        <span class="er-legend-hint">
          {{ legendHint }}
        </span>
      </div>

      <div
        v-if="layoutNodes.length > 0"
        class="er-minimap"
        @pointerdown.stop
        @pointermove.stop
        @pointerup.stop
        @pointercancel.stop
      >
        <div class="er-minimap-head">
          <span>全图</span>
          <span>{{ Math.round(zoom * 100) }}%</span>
        </div>
        <svg
          ref="minimapRef"
          :viewBox="`${worldBounds.minX} ${worldBounds.minY} ${worldBounds.width} ${worldBounds.height}`"
          preserveAspectRatio="xMidYMid meet"
          @pointerdown="onMinimapPointerDown"
          @pointermove="onMinimapPointerMove"
          @pointerup="onMinimapPointerUp"
          @pointercancel="onMinimapPointerUp"
        >
          <rect
            v-for="node in layoutNodes"
            :key="node.key"
            :x="node.x"
            :y="node.y"
            :width="node.width"
            :height="node.height"
            rx="8"
            class="er-minimap-node"
            :class="{
              selected: node.key === selectedTableKey,
              focused: isNodeFocused(node),
            }"
          />
          <rect
            :x="viewportWorldRect.x"
            :y="viewportWorldRect.y"
            :width="viewportWorldRect.width"
            :height="viewportWorldRect.height"
            class="er-minimap-viewport"
          />
        </svg>
      </div>
    </div>
  </section>
</template>

<style scoped>
.er-shell {
  color-scheme: light;
  --bg: #f7f9fc;
  --bg-deep: #f7f9fc;
  --panel: #ffffff;
  --panel-2: #f5f8fd;
  --panel-3: #eaf2fd;
  --border: rgba(30, 64, 120, 0.12);
  --border-strong: rgba(30, 64, 120, 0.24);
  --text: #1e293b;
  --muted: #556173;
  --subtle: #748095;
  --orange: #b45309;
  --orange-soft: rgba(180, 83, 9, 0.1);
  --on-orange: #ffffff;
  --teal: #0f766e;
  --teal-soft: rgba(15, 118, 110, 0.1);
  --blue: #2563eb;
  --blue-soft: rgba(37, 99, 235, 0.1);
  --red: #b91c1c;
  --red-soft: rgba(185, 28, 28, 0.08);
  --shadow: 0 8px 24px rgba(38, 62, 100, 0.08);
  --shadow-card:
    0 1px 2px rgba(38, 62, 100, 0.04),
    0 10px 26px rgba(38, 62, 100, 0.07);
  --er-canvas: #f8fafd;
  --er-grid: rgba(37, 99, 235, 0.09);
  --er-fk-0: #2563eb;
  --er-fk-1: #0f766e;
  --er-fk-2: #b45309;
  --er-fk-3: #7c3aed;
  --er-fk-4: #be123c;
  min-height: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  color: var(--text);
  background: var(--bg-deep);
}

.er-head {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 14px;
  padding: 14px 16px 10px;
  border-bottom: 1px solid var(--border);
  background: var(--panel);
}

.er-head h3 {
  margin: 2px 0 0;
  font-size: calc(13px * var(--ui-font-scale));
}

.er-head-meta {
  display: flex;
  align-items: center;
  gap: 7px;
  color: var(--subtle);
  font: calc(11.5px * var(--ui-font-scale)) var(--mono);
  white-space: nowrap;
}

.er-head-meta span {
  padding: 3px 8px;
  border: 1px solid var(--border);
  border-radius: 999px;
  background: var(--panel-2);
}

.er-toolbar {
  position: relative;
  z-index: 10;
  display: flex;
  align-items: center;
  gap: 9px;
  flex-wrap: wrap;
  padding: 8px 16px;
  border-bottom: 1px solid var(--border);
  background: color-mix(in srgb, var(--panel-2) 82%, var(--panel));
}

.er-search {
  width: min(250px, 34vw);
}

.er-search-clear {
  width: 18px;
  height: 18px;
  padding: 0;
  border: 0;
  border-radius: 50%;
  color: var(--subtle);
  background: transparent;
  cursor: pointer;
}

.er-search-clear:hover {
  color: var(--text);
  background: var(--panel-3);
}

.er-search-count {
  color: var(--subtle);
  font-size: calc(10.5px * var(--ui-font-scale));
}

.er-focus-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 26px;
  padding: 0 9px;
  border: 1px solid color-mix(in srgb, var(--blue) 38%, var(--border));
  border-radius: 999px;
  color: var(--blue);
  background: var(--blue-soft);
  font-size: calc(10.5px * var(--ui-font-scale));
  cursor: pointer;
}

.er-toolbar-spacer {
  flex: 1;
}

.er-toolbar-actions {
  min-width: 0;
  max-width: 100%;
  flex-wrap: wrap;
  justify-content: flex-end;
}

.er-toolbar-actions,
.er-zoom-controls {
  display: flex;
  align-items: center;
  gap: 6px;
}

.er-zoom-controls {
  overflow: hidden;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--panel);
}

.er-zoom-controls button {
  height: 26px;
  min-width: 27px;
  padding: 0 7px;
  border: 0;
  color: var(--muted);
  background: transparent;
  font: calc(11.5px * var(--ui-font-scale)) var(--mono);
  cursor: pointer;
}

.er-zoom-controls button:hover {
  color: var(--text);
  background: var(--panel-3);
}

.er-zoom-controls .er-zoom-value {
  min-width: 46px;
  border-right: 1px solid var(--border);
  border-left: 1px solid var(--border);
  color: var(--text);
}

.er-export-note {
  max-width: 190px;
  overflow: hidden;
  color: var(--teal);
  font-size: calc(10.5px * var(--ui-font-scale));
  text-overflow: ellipsis;
  white-space: nowrap;
}

.er-layout-note {
  max-width: 150px;
  overflow: hidden;
  color: var(--blue);
  font-size: calc(10.5px * var(--ui-font-scale));
  text-overflow: ellipsis;
  white-space: nowrap;
}

.er-layout-note.is-error {
  color: var(--red);
}

.er-export-note.is-error {
  color: var(--red);
}

.er-export-menu {
  position: relative;
}

.er-export-popover {
  position: absolute;
  top: calc(100% + 7px);
  right: 0;
  z-index: 40;
  width: 250px;
  padding: 10px;
  border: 1px solid var(--border-strong);
  border-radius: 10px;
  background: var(--panel);
  box-shadow: var(--shadow);
}

.er-export-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 4px;
}

.er-export-head strong {
  color: var(--text);
  font-size: calc(11px * var(--ui-font-scale));
}

.er-export-head span {
  color: var(--subtle);
  font: calc(9.5px * var(--ui-font-scale)) var(--mono);
}

.er-export-hint {
  margin: 0 0 8px;
  color: var(--subtle);
  font-size: calc(10px * var(--ui-font-scale));
  line-height: 1.5;
}

.er-export-option {
  width: 100%;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
  padding: 8px 9px;
  border: 1px solid var(--border);
  border-radius: 8px;
  color: var(--text);
  background: var(--panel-2);
  text-align: left;
  cursor: pointer;
}

.er-export-option + .er-export-option {
  margin-top: 6px;
}

.er-export-option:hover:not(:disabled) {
  border-color: color-mix(in srgb, var(--blue) 42%, var(--border));
  background: var(--blue-soft);
}

.er-export-option:disabled {
  opacity: 0.5;
  cursor: default;
}

.er-export-option strong {
  font-size: calc(11px * var(--ui-font-scale));
}

.er-export-option small {
  color: var(--subtle);
  font-size: calc(9.5px * var(--ui-font-scale));
}

.er-empty {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 7px;
  min-height: 280px;
  padding: 24px;
  color: var(--subtle);
  text-align: center;
}

.er-empty strong {
  color: var(--text);
  font-size: calc(13px * var(--ui-font-scale));
}

.er-empty p {
  max-width: 430px;
  margin: 0;
  font-size: calc(11.5px * var(--ui-font-scale));
}

.er-canvas {
  position: relative;
  min-height: 0;
  flex: 1;
  overflow: hidden;
  cursor: grab;
  touch-action: none;
  background-color: var(--er-canvas);
  background-image: radial-gradient(
    circle,
    var(--er-grid) 1px,
    transparent 1.2px
  );
  background-size: 24px 24px;
}

.er-canvas.is-panning {
  cursor: grabbing;
}

.er-world {
  position: absolute;
  top: 0;
  left: 0;
  transform-origin: 0 0;
}

.er-group-box {
  position: absolute;
  z-index: 0;
  border: 1px dashed color-mix(in srgb, var(--group-accent) 42%, var(--border));
  border-radius: 16px;
  background: color-mix(in srgb, var(--group-accent) 5%, transparent);
  cursor: grab;
  touch-action: none;
  transition:
    border-color 0.15s ease,
    background 0.15s ease,
    box-shadow 0.15s ease;
}

.er-group-box:hover {
  border-color: color-mix(in srgb, var(--group-accent) 62%, var(--border));
  background: color-mix(in srgb, var(--group-accent) 8%, transparent);
}

.er-group-box.is-dragging {
  z-index: 1;
  cursor: grabbing;
  border-color: color-mix(in srgb, var(--group-accent) 78%, var(--border));
  background: color-mix(in srgb, var(--group-accent) 10%, transparent);
  box-shadow: 0 0 0 2px color-mix(in srgb, var(--group-accent) 14%, transparent);
}

.er-group-label {
  position: absolute;
  top: 11px;
  left: 14px;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 9px;
  border: 1px solid color-mix(in srgb, var(--group-accent) 42%, var(--border));
  border-radius: 999px;
  color: color-mix(in srgb, var(--group-accent) 76%, var(--text));
  background: var(--panel);
  font: calc(10px * var(--ui-font-scale)) var(--mono);
  font-weight: 700;
  letter-spacing: 0.08em;
  text-transform: uppercase;
  user-select: none;
  cursor: inherit;
}

.er-group-grip {
  color: color-mix(in srgb, var(--group-accent) 60%, var(--subtle));
  font-size: 10px;
  letter-spacing: -0.14em;
  opacity: 0.75;
}

.er-edge-layer {
  position: absolute;
  inset: 0;
  z-index: 1;
  width: 100%;
  height: 100%;
  overflow: visible;
  pointer-events: none;
}

.er-edge-path {
  fill: none;
  stroke-width: 1.55;
  stroke-opacity: 0.72;
  stroke-linecap: round;
  stroke-linejoin: round;
  transition:
    opacity 0.15s ease,
    stroke-width 0.15s ease,
    stroke-opacity 0.15s ease;
}

.er-edge-path.is-highlighted {
  stroke-width: 2.5;
  stroke-opacity: 1;
}

.er-edge-path.is-dimmed {
  opacity: 0.16;
}

.er-edge-flow {
  fill: none;
  stroke-width: 2;
  stroke-linecap: round;
  stroke-linejoin: round;
  stroke-dasharray: 3 14;
  stroke-dashoffset: 0;
  opacity: 0.88;
  pointer-events: none;
  animation: er-data-flow 1.25s linear infinite;
}

.er-edge-flow.is-highlighted {
  stroke-width: 2.8;
  opacity: 1;
  animation-duration: 0.7s;
}

.er-edge-flow.is-dimmed {
  opacity: 0;
  animation-play-state: paused;
}

.er-edge-hit {
  fill: none;
  stroke: transparent;
  stroke-width: 14;
  pointer-events: stroke;
  cursor: pointer;
}

.er-edge--load {
  stroke: var(--blue);
}

.er-edge--map {
  stroke: var(--teal);
}

.er-edge--agg {
  stroke: color-mix(in srgb, var(--teal) 72%, var(--blue));
}

.er-edge--fill {
  stroke: var(--orange);
}

.er-edge--view {
  stroke: color-mix(in srgb, var(--blue) 55%, var(--orange));
}

.er-edge--fk {
  stroke: var(--muted);
}

.er-edge--fk-0 {
  stroke: var(--er-fk-0);
}

.er-edge--fk-1 {
  stroke: var(--er-fk-1);
}

.er-edge--fk-2 {
  stroke: var(--er-fk-2);
}

.er-edge--fk-3 {
  stroke: var(--er-fk-3);
}

.er-edge--fk-4 {
  stroke: var(--er-fk-4);
}

@keyframes er-data-flow {
  to {
    stroke-dashoffset: -18;
  }
}

@media (prefers-reduced-motion: reduce) {
  .er-edge-path,
  .er-edge-flow,
  .er-edge-label {
    transition: none;
  }

  .er-edge-flow {
    animation: none;
    stroke-dasharray: 3 16;
    opacity: 0.56;
  }

  .er-edge-flow.is-dimmed {
    opacity: 0;
  }
}

.er-edge-label {
  position: absolute;
  z-index: 1;
  max-width: 190px;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 7px;
  overflow: hidden;
  border: 1px solid var(--border);
  border-radius: 999px;
  color: var(--muted);
  background: color-mix(in srgb, var(--panel) 94%, transparent);
  box-shadow: 0 1px 4px rgba(0, 0, 0, 0.15);
  font: calc(10px * var(--ui-font-scale)) var(--mono);
  text-overflow: ellipsis;
  white-space: nowrap;
  transform: translate(-50%, -50%);
  transition:
    opacity 0.15s ease,
    border-color 0.15s ease,
    color 0.15s ease;
  cursor: pointer;
}

.er-edge-name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.er-edge-cardinality {
  flex: 0 0 auto;
  padding: 1px 4px;
  border-radius: 999px;
  color: var(--text);
  background: var(--panel-3);
  font-size: calc(9px * var(--ui-font-scale));
  font-weight: 700;
  letter-spacing: 0.02em;
}

.er-edge-label.is-highlighted {
  border-color: color-mix(in srgb, var(--blue) 48%, var(--border));
  color: var(--text);
  background: var(--panel);
  z-index: 2;
}

.er-edge-label.is-dimmed {
  opacity: 0.25;
}

.er-edge-label--load {
  border-color: color-mix(in srgb, var(--blue) 32%, var(--border));
}

.er-edge-label--map {
  border-color: color-mix(in srgb, var(--teal) 32%, var(--border));
}

.er-edge-label--agg {
  border-color: color-mix(in srgb, var(--teal) 28%, var(--blue) 22%, var(--border));
}

.er-edge-label--fill {
  border-color: color-mix(in srgb, var(--orange) 38%, var(--border));
}

.er-edge-label--view {
  border-color: color-mix(in srgb, var(--blue) 28%, var(--orange) 22%, var(--border));
}

.er-edge-label--fk-0 {
  border-color: color-mix(in srgb, var(--er-fk-0) 46%, var(--border));
}

.er-edge-label--fk-1 {
  border-color: color-mix(in srgb, var(--er-fk-1) 46%, var(--border));
}

.er-edge-label--fk-2 {
  border-color: color-mix(in srgb, var(--er-fk-2) 46%, var(--border));
}

.er-edge-label--fk-3 {
  border-color: color-mix(in srgb, var(--er-fk-3) 46%, var(--border));
}

.er-edge-label--fk-4 {
  border-color: color-mix(in srgb, var(--er-fk-4) 46%, var(--border));
}

.er-table-node {
  position: absolute;
  z-index: 2;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border: 1px solid var(--border-strong);
  border-radius: 11px;
  background: var(--panel);
  box-shadow: var(--shadow-card);
  cursor: grab;
  user-select: none;
  touch-action: none;
  transition:
    opacity 0.15s ease,
    border-color 0.15s ease,
    box-shadow 0.15s ease,
    transform 0.15s ease;
}

.er-table-node:hover,
.er-table-node.focused {
  border-color: color-mix(in srgb, var(--blue) 55%, var(--border));
  box-shadow:
    0 0 0 2px color-mix(in srgb, var(--blue) 18%, transparent),
    var(--shadow);
}

.er-table-node.selected {
  border-color: color-mix(in srgb, var(--orange) 68%, var(--border));
  box-shadow:
    0 0 0 2px var(--orange-soft),
    var(--shadow);
}

.er-table-node.highlighted:not(.focused) {
  border-color: color-mix(in srgb, var(--blue) 42%, var(--border));
}

.er-table-node.dimmed {
  opacity: 0.24;
}

.er-table-node.external {
  border-style: dashed;
}

.er-node-head {
  height: 46px;
  flex: 0 0 46px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 0 10px;
  border-bottom: 1px solid var(--border);
  background:
    linear-gradient(
      180deg,
      color-mix(in srgb, var(--blue) 8%, var(--panel)),
      color-mix(in srgb, var(--blue) 3%, var(--panel))
    );
}

.er-node-title {
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 7px;
}

.er-node-title strong {
  min-width: 0;
  overflow: hidden;
  color: var(--text);
  font: 600 calc(12.5px * var(--ui-font-scale)) var(--mono);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.er-node-kind {
  flex: 0 0 auto;
  padding: 2px 5px;
  border: 1px solid var(--border);
  border-radius: 4px;
  color: var(--subtle);
  background: var(--panel);
  font: calc(9px * var(--ui-font-scale)) var(--mono);
  font-weight: 700;
  letter-spacing: 0.05em;
  text-transform: uppercase;
}

.er-node-kind.kind-view {
  border-color: color-mix(in srgb, var(--blue) 35%, var(--border));
  color: var(--blue);
  background: var(--blue-soft);
}

.er-node-kind.kind-external {
  border-color: color-mix(in srgb, var(--teal) 35%, var(--border));
  color: var(--teal);
  background: var(--teal-soft);
}

.er-node-open {
  width: 24px;
  height: 24px;
  flex: 0 0 auto;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 0;
  border: 1px solid transparent;
  border-radius: 6px;
  color: var(--subtle);
  background: transparent;
  cursor: pointer;
  opacity: 0;
  transition:
    opacity 0.14s ease,
    color 0.14s ease,
    background 0.14s ease;
}

.er-table-node:hover .er-node-open,
.er-table-node:focus-within .er-node-open {
  opacity: 1;
}

.er-node-open:hover {
  border-color: var(--border);
  color: var(--blue);
  background: var(--panel);
}

.er-node-columns {
  flex: 1;
  min-height: 0;
  padding: 5px 0;
  overflow: hidden;
}

.er-column-row {
  height: 28px;
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 0 10px;
  color: var(--text);
  font: calc(12px * var(--ui-font-scale)) var(--mono);
}

.er-column-row.is-relevant {
  color: var(--text);
  background: color-mix(in srgb, var(--blue) 9%, transparent);
  box-shadow: inset 2px 0 0 color-mix(in srgb, var(--blue) 55%, transparent);
}

.er-column-row.is-key {
  color: var(--text);
  background: color-mix(in srgb, var(--orange) 8%, transparent);
  box-shadow: inset 2px 0 0 color-mix(in srgb, var(--orange) 68%, transparent);
}

.er-column-icon {
  width: 13px;
  flex: 0 0 13px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--subtle);
}

.er-key-icon {
  width: 12px;
  height: 12px;
  fill: none;
  stroke: var(--orange);
  stroke-width: 1.4;
  stroke-linecap: round;
  stroke-linejoin: round;
}

.er-type-glyph {
  font: calc(10px * var(--ui-font-scale)) var(--mono);
  font-weight: 700;
}

.er-type-glyph.type-number {
  color: var(--blue);
}

.er-type-glyph.type-text {
  color: var(--teal);
}

.er-type-glyph.type-date {
  color: var(--orange);
}

.er-type-glyph.type-bool {
  color: var(--red);
}

.er-type-glyph.type-other {
  color: var(--subtle);
}

.er-column-name {
  min-width: 0;
  flex: 1;
  overflow: hidden;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.er-column-type {
  max-width: 42%;
  flex: 0 1 auto;
  overflow: hidden;
  color: var(--subtle);
  font-size: calc(10.5px * var(--ui-font-scale));
  text-overflow: ellipsis;
  white-space: nowrap;
}

.er-node-empty {
  height: 30px;
  display: flex;
  align-items: center;
  padding: 0 10px;
  color: var(--subtle);
  font-size: calc(11px * var(--ui-font-scale));
}

.er-node-footer {
  height: 28px;
  flex: 0 0 28px;
  padding: 0 10px;
  border: 0;
  border-top: 1px solid var(--border);
  color: var(--blue);
  background: color-mix(in srgb, var(--blue) 5%, var(--panel));
  font: calc(10px * var(--ui-font-scale)) var(--mono);
  text-align: left;
  cursor: pointer;
}

.er-node-footer:hover {
  background: var(--blue-soft);
}

.er-legend {
  position: absolute;
  left: 16px;
  bottom: 16px;
  z-index: 5;
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  max-width: min(720px, calc(100% - 240px));
  padding: 7px 10px;
  border: 1px solid var(--border);
  border-radius: 10px;
  color: var(--subtle);
  background: color-mix(in srgb, var(--panel) 90%, transparent);
  box-shadow: var(--shadow-card);
  backdrop-filter: blur(12px);
  font-size: calc(10.5px * var(--ui-font-scale));
  pointer-events: none;
}

.er-legend-item {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  white-space: nowrap;
}

.er-legend-swatch {
  width: 13px;
  height: 2px;
  display: inline-block;
  border-radius: 2px;
  background: currentColor;
}

.er-legend-swatch.er-edge--load {
  background: var(--blue);
}

.er-legend-swatch.er-edge--map {
  background: var(--teal);
}

.er-legend-swatch.er-edge--agg {
  background: color-mix(in srgb, var(--teal) 72%, var(--blue));
}

.er-legend-swatch.er-edge--fill {
  background: var(--orange);
}

.er-legend-swatch.er-edge--view {
  background: color-mix(in srgb, var(--blue) 55%, var(--orange));
}

.er-legend-swatch.er-edge--fk {
  background: linear-gradient(
    90deg,
    var(--er-fk-0),
    var(--er-fk-1),
    var(--er-fk-2),
    var(--er-fk-3),
    var(--er-fk-4)
  );
}

.er-legend-hint {
  padding-left: 6px;
  border-left: 1px solid var(--border);
  color: var(--subtle);
  opacity: 0.8;
}

.er-minimap {
  position: absolute;
  right: 16px;
  bottom: 16px;
  z-index: 6;
  width: 190px;
  padding: 8px;
  border: 1px solid var(--border);
  border-radius: 11px;
  background: color-mix(in srgb, var(--panel) 92%, transparent);
  box-shadow: var(--shadow);
  backdrop-filter: blur(12px);
  user-select: none;
}

.er-minimap-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 6px;
  color: var(--subtle);
  font: calc(9.5px * var(--ui-font-scale)) var(--mono);
  letter-spacing: 0.06em;
  text-transform: uppercase;
}

.er-minimap svg {
  width: 100%;
  height: 112px;
  display: block;
  border: 1px solid var(--border);
  border-radius: 7px;
  background: var(--panel-2);
  cursor: crosshair;
  touch-action: none;
}

.er-minimap-node {
  fill: color-mix(in srgb, var(--muted) 48%, transparent);
  stroke: color-mix(in srgb, var(--muted) 32%, transparent);
  stroke-width: 1;
  vector-effect: non-scaling-stroke;
}

.er-minimap-node.selected {
  fill: color-mix(in srgb, var(--orange) 72%, transparent);
  stroke: var(--orange);
}

.er-minimap-node.focused {
  fill: color-mix(in srgb, var(--blue) 68%, transparent);
  stroke: var(--blue);
}

.er-minimap-viewport {
  fill: color-mix(in srgb, var(--blue) 12%, transparent);
  stroke: var(--blue);
  stroke-width: 1.2;
  vector-effect: non-scaling-stroke;
}

@media (max-width: 900px) {
  .er-search {
    width: 100%;
  }

  .er-toolbar-spacer {
    display: none;
  }

  .er-legend {
    display: none;
  }

  .er-minimap {
    width: 150px;
  }
}
</style>
