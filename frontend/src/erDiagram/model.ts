import type { TableRef, TableRelation } from "../types";

export type Point = { x: number; y: number };
export type EdgeRouteOverride = {
  /**
   * 人工调整后的主折线位置：
   * - 横向路由/自环：中央竖直段的 x 坐标；
   * - 纵向路由：中央水平段的 y 坐标。
   */
  channel: number;
};
export type StoredLayoutSnapshot = {
  version: 1;
  signature: string;
  nodePositions: Record<string, Point>;
  edgeRoutes?: Record<string, EdgeRouteOverride>;
  zoom: number;
  panX: number;
  panY: number;
  showAllFields: boolean;
  expandedNodeKeys: string[];
};
export type DiagramMode = "fields" | "workflow";
export type EdgeTypeKey = "load" | "map" | "agg" | "fill" | "view" | "fk";
export type ForeignKeyColorKey = "fk-0" | "fk-1" | "fk-2" | "fk-3" | "fk-4";
export type EdgeColorKey = EdgeTypeKey | ForeignKeyColorKey;
export type CardinalityMarkerKey =
  | "many"
  | "one"
  | "zero-one"
  | "zero-many"
  | "one-many";

export type ColumnView = {
  name: string;
  type: string;
  isKey: boolean;
  isRelevant: boolean;
};

export type BaseNode = {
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

export type ColumnLayout = {
  visible: ColumnView[];
  hidden: number;
  height: number;
  hasFooter: boolean;
};

export type LayoutNode = BaseNode &
  ColumnLayout & {
    x: number;
    y: number;
    width: number;
  };

export type BaseEdge = {
  id: string;
  relation: TableRelation;
  sourceKey: string;
  targetKey: string;
  typeKey: EdgeTypeKey;
  colorKey: EdgeColorKey;
};

export type EdgeBendControl = {
  axis: "x" | "y";
  channel: number;
  defaultChannel: number;
  min: number;
  max: number;
};

export type LayoutEdge = BaseEdge & {
  source: LayoutNode;
  target: LayoutNode;
  points: Point[];
  path: string;
  labelX: number;
  labelY: number;
  bend: EdgeBendControl | null;
  routeOverridden: boolean;
  highlighted: boolean;
  dimmed: boolean;
};

export type GroupBox = {
  key: string;
  label: string;
  accent: string;
  left: number;
  top: number;
  width: number;
  height: number;
  nodeKeys: string[];
};

export const NODE_WIDTH = 284;
export const HEADER_HEIGHT = 46;
export const FIELD_HEADER_HEIGHT = 36;
export const COLUMNS_PADDING = 5;
export const COLUMN_HEIGHT = 28;
export const FOOTER_HEIGHT = 28;
export const EMPTY_NODE_HEIGHT = 30;
export const WORKFLOW_NODE_HEIGHT = HEADER_HEIGHT;
export const COMPACT_COLUMNS = 8;
export const COLUMN_GAP = 92;
export const SELF_LOOP_COLUMN_GAP = 210;
export const SELF_LOOP_BULGE = 44;
export const SELF_LOOP_LABEL_SPACE = 170;
export const NODE_GAP = 26;
// 同层多个分组垂直排列时，需同时容纳下一组的标题区（42px）
// 和上一组的底部留白（22px），否则相邻分层框会重叠。
export const GROUP_GAP = 84;
export const CANVAS_PADDING_X = 52;
export const CANVAS_PADDING_Y = 62;
export const GROUP_HEADER_SPACE = 42;
export const MIN_ZOOM = 0.28;
export const MAX_ZOOM = 2.2;

export const GROUP_ACCENTS = [
  "var(--blue)",
  "var(--teal)",
  "var(--orange)",
  "var(--er-fk-3)",
  "color-mix(in srgb, var(--blue) 58%, var(--teal))",
  "var(--red)",
  "color-mix(in srgb, var(--teal) 58%, var(--orange))",
];

export const FOREIGN_KEY_COLOR_KEYS: ForeignKeyColorKey[] = [
  "fk-0",
  "fk-1",
  "fk-2",
  "fk-3",
  "fk-4",
];

export const EDGE_MARKER_COLORS: Record<EdgeColorKey, string> = {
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

export const EDGE_LEGEND_LABELS: Record<EdgeTypeKey, string> = {
  load: "加载 / 抽取",
  map: "映射 / 连接",
  agg: "汇总 / 聚合",
  fill: "回填 / 写入",
  view: "过滤 / 视图",
  fk: "外键 / 关联",
};

export const CARDINALITY_MARKER_PATHS: Array<{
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
