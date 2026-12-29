export type SummaryDisplayUnitId = "raw" | "wan" | "yi";

export interface SummaryDisplayUnitOption {
  id: SummaryDisplayUnitId;
  label: string;
  divisor: number;
  totalLabel: string;
}

export interface ShareDisplayHighlightSettings {
  negative: boolean;
  percentageAbove100: boolean;
}

export interface ShareDisplaySettings {
  summaryUnit: SummaryDisplayUnitId;
  highlight: ShareDisplayHighlightSettings;
  exportSummaryRow: boolean;
}

export const SUMMARY_DISPLAY_UNITS: readonly SummaryDisplayUnitOption[] = [
  { id: "raw", label: "原值", divisor: 1, totalLabel: "合计" },
  { id: "wan", label: "万", divisor: 10_000, totalLabel: "合计（万）" },
  {
    id: "yi",
    label: "亿",
    divisor: 100_000_000,
    totalLabel: "合计（亿）",
  },
];

export const DEFAULT_SHARE_DISPLAY_SETTINGS: Readonly<ShareDisplaySettings> = {
  summaryUnit: "raw",
  highlight: {
    negative: true,
    percentageAbove100: true,
  },
  exportSummaryRow: false,
};

const RATE_COLUMN_PATTERN = /(?:率|比例|占比|百分比|rate|ratio|percent)/i;
const rawNumberFormatter = new Intl.NumberFormat("zh-CN", {
  minimumFractionDigits: 0,
  maximumFractionDigits: 2,
});
const scaledNumberFormatter = new Intl.NumberFormat("zh-CN", {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
});

export type CellHighlightKind = "negative" | "percentageAbove100";

export function createShareDisplaySettings(): ShareDisplaySettings {
  return {
    summaryUnit: DEFAULT_SHARE_DISPLAY_SETTINGS.summaryUnit,
    highlight: {
      ...DEFAULT_SHARE_DISPLAY_SETTINGS.highlight,
    },
    exportSummaryRow: DEFAULT_SHARE_DISPLAY_SETTINGS.exportSummaryRow,
  };
}

export function summaryDisplayUnit(
  unitId: SummaryDisplayUnitId,
): SummaryDisplayUnitOption {
  return (
    SUMMARY_DISPLAY_UNITS.find((option) => option.id === unitId) ??
    SUMMARY_DISPLAY_UNITS[0]
  );
}

export function formatSummaryValue(
  value: unknown,
  unitId: SummaryDisplayUnitId,
): string {
  if (value === null || value === undefined || value === "") return "—";
  const numericValue = typeof value === "number" ? value : Number(value);
  if (!Number.isFinite(numericValue)) return String(value);
  const unit = summaryDisplayUnit(unitId);
  if (unit.divisor === 1) return rawNumberFormatter.format(numericValue);
  return scaledNumberFormatter.format(numericValue / unit.divisor);
}

export function numericCellValue(value: unknown): number | null {
  if (typeof value === "number") {
    return Number.isFinite(value) ? value : null;
  }
  if (typeof value !== "string") return null;
  const normalized = value.replace(/,/g, "").replace(/%/g, "").trim();
  if (!normalized) return null;
  const numericValue = Number(normalized);
  return Number.isFinite(numericValue) ? numericValue : null;
}

export function detectCellHighlight(
  columnName: string,
  value: unknown,
): CellHighlightKind | null {
  const numericValue = numericCellValue(value);
  if (numericValue === null) return null;
  if (RATE_COLUMN_PATTERN.test(columnName) && numericValue > 100) {
    return "percentageAbove100";
  }
  if (numericValue < 0) return "negative";
  return null;
}

export function isCellHighlightEnabled(
  settings: ShareDisplaySettings,
  kind: CellHighlightKind | null,
): boolean {
  if (!kind) return false;
  return settings.highlight[kind];
}

export interface PrintableSummaryCell {
  label: string;
  kind: string;
  value: string;
}

export function printableSummaryRow(
  cells: readonly PrintableSummaryCell[],
): string[] {
  const hasAggregate = cells.some(
    (cell) =>
      Boolean(cell.value) &&
      cell.value !== "—" &&
      (cell.kind.startsWith("合计") || cell.kind === "均值"),
  );
  return cells.map((cell, index) => {
    const label =
      hasAggregate && index === 0 && cell.label.startsWith("汇总")
        ? "汇总"
        : cell.label;
    return [label, [cell.kind, cell.value].filter(Boolean).join(" ")]
      .filter(Boolean)
      .join(" · ");
  });
}

export function customDisplaySettingCount(
  settings: ShareDisplaySettings,
): number {
  let count = 0;
  if (settings.summaryUnit !== DEFAULT_SHARE_DISPLAY_SETTINGS.summaryUnit) {
    count += 1;
  }
  if (
    settings.exportSummaryRow !==
    DEFAULT_SHARE_DISPLAY_SETTINGS.exportSummaryRow
  ) {
    count += 1;
  }
  for (const key of Object.keys(
    DEFAULT_SHARE_DISPLAY_SETTINGS.highlight,
  ) as Array<keyof ShareDisplayHighlightSettings>) {
    if (
      settings.highlight[key] !==
      DEFAULT_SHARE_DISPLAY_SETTINGS.highlight[key]
    ) {
      count += 1;
    }
  }
  return count;
}
