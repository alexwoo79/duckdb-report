import type { EdgeColorKey } from "./model";
import { columnTypeGroup } from "./geometry";

let exportMeasureCanvas: HTMLCanvasElement | null = null;

export function svgNumber(value: number) {
  return Number.isFinite(value)
    ? Number(value.toFixed(2)).toString()
    : "0";
}

export function escapeXml(value: string) {
  const entities: Record<string, string> = {
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&apos;",
  };
  return value.replace(/[&<>"']/g, (character) => entities[character] ?? character);
}

export function measureExportText(text: string, font: string) {
  if (!exportMeasureCanvas) {
    exportMeasureCanvas = document.createElement("canvas");
  }
  const context = exportMeasureCanvas.getContext("2d");
  if (!context) return text.length * 8;
  context.font = font;
  return context.measureText(text).width;
}

export function truncateExportText(text: string, maxWidth: number, font: string) {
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

export function readExportPalette() {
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

export type ExportPalette = ReturnType<typeof readExportPalette>;

export type ExportTextAlign = "start" | "middle" | "end";

export type ExportTextCommand = {
  x: number;
  y: number;
  text: string;
  fill: string;
  fontSize: number;
  fontWeight: number;
  font: string;
  align: ExportTextAlign;
};

export function edgeExportColor(colorKey: EdgeColorKey, palette: ExportPalette) {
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

export function columnExportColor(type: string, palette: ExportPalette) {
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

export type ExportLabelBox = {
  left: number;
  top: number;
  right: number;
  bottom: number;
};

export function exportBoxesOverlap(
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
