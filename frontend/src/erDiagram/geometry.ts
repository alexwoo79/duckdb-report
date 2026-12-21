import type { TableRef, TableRelation } from "../types";
import {
  COLUMN_HEIGHT,
  COLUMNS_PADDING,
  EMPTY_NODE_HEIGHT,
  FOOTER_HEIGHT,
  FOREIGN_KEY_COLOR_KEYS,
  HEADER_HEIGHT,
  SELF_LOOP_BULGE,
  SELF_LOOP_LABEL_SPACE,
  type CardinalityMarkerKey,
  type EdgeBendControl,
  type EdgeColorKey,
  type EdgeTypeKey,
  type EdgeRouteOverride,
  type ForeignKeyColorKey,
  type LayoutEdge,
  type LayoutNode,
  type Point,
} from "./model";

export function tableKey(
  table: Pick<TableRef, "catalog" | "schema" | "name">,
) {
  return `${table.catalog}\u0000${table.schema}\u0000${table.name}`;
}

export function normalizedRef(table: TableRef): TableRef {
  return {
    catalog: table.catalog ?? "",
    schema: table.schema ?? "",
    name: table.name,
    type: table.type ?? "",
  };
}

export function containsEnglishToken(name: string, tokens: string[]) {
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

export function relationTypeKey(name: string): EdgeTypeKey {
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

export function foreignKeyColorKey(targetName: string): ForeignKeyColorKey {
  let hash = 0;
  for (const character of targetName.trim().toLowerCase()) {
    hash =
      (Math.imul(hash, 33) + (character.codePointAt(0) ?? 0)) >>>
      0;
  }
  return FOREIGN_KEY_COLOR_KEYS[hash % FOREIGN_KEY_COLOR_KEYS.length];
}

export function relationEdgeColorKey(
  typeKey: EdgeTypeKey,
  targetName: string,
): EdgeColorKey {
  return typeKey === "fk"
    ? foreignKeyColorKey(targetName)
    : typeKey;
}

export function relationLabel(relation: TableRelation) {
  return relation.label?.trim() || relation.name.trim() || "关系";
}

export function relationCardinality(relation: TableRelation) {
  return relation.cardinality?.trim() ?? "";
}

export function cardinalityMarkerKind(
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

export function cardinalityMarkerPair(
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

export function edgeMarkerStart(edge: LayoutEdge) {
  const pair = cardinalityMarkerPair(edge.relation);
  return pair
    ? `url(#er-card-${pair[0]}-${edge.colorKey})`
    : `url(#er-dot-${edge.colorKey})`;
}

export function edgeMarkerEnd(edge: LayoutEdge) {
  const pair = cardinalityMarkerPair(edge.relation);
  return pair
    ? `url(#er-card-${pair[1]}-${edge.colorKey})`
    : `url(#er-arrow-${edge.colorKey})`;
}

export function relationDisplayLabel(relation: TableRelation) {
  const cardinality = relationCardinality(relation);
  return cardinality
    ? `${relationLabel(relation)} · ${cardinality}`
    : relationLabel(relation);
}

export function relationTitle(relation: TableRelation) {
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

export function edgeFlowDelay(index: number) {
  return `-${((index % 7) * 0.17).toFixed(2)}s`;
}

export function columnTypeGroup(type: string) {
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

export function columnTypeGlyph(type: string) {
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

export function groupLabelFor(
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

export function nodeKindLabel(tableType: string, external: boolean) {
  if (external) return "SOURCE";
  if (/VIEW/i.test(tableType)) return "VIEW";
  if (/TABLE/i.test(tableType)) return "TABLE";
  return tableType || "TABLE";
}

export function nodeKindClass(tableType: string, external: boolean) {
  if (external) return "kind-external";
  if (/VIEW/i.test(tableType)) return "kind-view";
  return "kind-table";
}

export function nodeHeight(
  columnCount: number,
  hasFooter: boolean,
  headerHeight = HEADER_HEIGHT,
) {
  if (columnCount === 0) {
    return headerHeight + EMPTY_NODE_HEIGHT;
  }
  return (
    headerHeight +
    COLUMNS_PADDING * 2 +
    columnCount * COLUMN_HEIGHT +
    (hasFooter ? FOOTER_HEIGHT : 0)
  );
}

export function columnAnchorY(
  node: LayoutNode,
  columnNames: string[],
  headerHeight = HEADER_HEIGHT,
) {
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
        headerHeight +
        COLUMNS_PADDING +
        index * COLUMN_HEIGHT +
        COLUMN_HEIGHT / 2
      );
    }
  }
  return node.y + node.height / 2;
}

export function clamp(value: number, min: number, max: number) {
  return Math.min(max, Math.max(min, value));
}

export function roundedOrthogonalPath(points: Point[], radius = 10) {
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

export function edgeGeometry(
  source: LayoutNode,
  target: LayoutNode,
  sourceColumns: string[],
  targetColumns: string[],
  route?: EdgeRouteOverride,
  headerHeight = HEADER_HEIGHT,
) {
  const sourceY = columnAnchorY(source, sourceColumns, headerHeight);
  const targetY = columnAnchorY(target, targetColumns, headerHeight);
  let points: Point[];
  let bend: EdgeBendControl | null = null;

  const resolveChannel = (
    axis: "x" | "y",
    defaultChannel: number,
    rawMin: number,
    rawMax: number,
  ): { channel: number; control: EdgeBendControl } => {
    const min = rawMin <= rawMax ? rawMin : defaultChannel;
    const max = rawMin <= rawMax ? rawMax : defaultChannel;
    return {
      channel:
        route === undefined
          ? defaultChannel
          : clamp(route.channel, min, max),
      control: {
        axis,
        channel: defaultChannel,
        defaultChannel,
        min,
        max,
      },
    };
  };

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
    const resolved = resolveChannel(
      "x",
      rightX + SELF_LOOP_BULGE,
      rightX + 24,
      rightX + SELF_LOOP_LABEL_SPACE,
    );
    const loopX = resolved.channel;
    bend = { ...resolved.control, channel: loopX };
    points = [
      { x: rightX, y: startY },
      { x: loopX, y: startY },
      { x: loopX, y: endY },
      { x: rightX, y: endY },
    ];
  } else if (target.x >= source.x + source.width + 18) {
    const startX = source.x + source.width;
    const endX = target.x;
    if (Math.abs(sourceY - targetY) < 1) {
      points = [
        { x: startX, y: sourceY },
        { x: endX, y: targetY },
      ];
    } else {
      const resolved = resolveChannel(
        "x",
        startX + (endX - startX) / 2,
        startX + 20,
        endX - 20,
      );
      const channelX = resolved.channel;
      bend = { ...resolved.control, channel: channelX };
      points = [
        { x: startX, y: sourceY },
        { x: channelX, y: sourceY },
        { x: channelX, y: targetY },
        { x: endX, y: targetY },
      ];
    }
  } else if (target.x + target.width + 18 <= source.x) {
    const startX = source.x;
    const endX = target.x + target.width;
    if (Math.abs(sourceY - targetY) < 1) {
      points = [
        { x: startX, y: sourceY },
        { x: endX, y: targetY },
      ];
    } else {
      const resolved = resolveChannel(
        "x",
        (startX + endX) / 2,
        endX + 20,
        startX - 20,
      );
      const channelX = resolved.channel;
      bend = { ...resolved.control, channel: channelX };
      points = [
        { x: startX, y: sourceY },
        { x: channelX, y: sourceY },
        { x: channelX, y: targetY },
        { x: endX, y: targetY },
      ];
    }
  } else {
    const startX = source.x + source.width / 2;
    const endX = target.x + target.width / 2;
    if (target.y >= source.y + source.height / 2) {
      const startY = source.y + source.height;
      const endY = target.y;
      const resolved = resolveChannel(
        "y",
        (startY + endY) / 2,
        startY + 20,
        endY - 20,
      );
      const channelY = resolved.channel;
      bend = { ...resolved.control, channel: channelY };
      points = [
        { x: startX, y: startY },
        { x: startX, y: channelY },
        { x: endX, y: channelY },
        { x: endX, y: endY },
      ];
    } else {
      const startY = source.y;
      const endY = target.y + target.height;
      const resolved = resolveChannel(
        "y",
        (startY + endY) / 2,
        endY + 20,
        startY - 20,
      );
      const channelY = resolved.channel;
      bend = { ...resolved.control, channel: channelY };
      points = [
        { x: startX, y: startY },
        { x: startX, y: channelY },
        { x: endX, y: channelY },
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
    points,
    path: roundedOrthogonalPath(points),
    labelX,
    labelY,
    bend,
    routeOverridden: bend !== null && route !== undefined,
  };
}
