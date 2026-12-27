export interface FilterColumn {
  name: string;
  type: string;
}

export interface FilterRow {
  key: number;
  column: string;
  operator: string;
  value: string;
}

export const filterOperators = [
  { value: "contains", label: "包含" },
  { value: "eq", label: "等于" },
  { value: "neq", label: "不等于" },
  { value: "gt", label: "大于" },
  { value: "gte", label: "大于等于" },
  { value: "lt", label: "小于" },
  { value: "lte", label: "小于等于" },
  { value: "is_null", label: "为空" },
  { value: "not_null", label: "非空" },
] as const;

export function isNumericColumn(type: string): boolean {
  return /(?:INT|DECIMAL|NUMERIC|REAL|FLOAT|DOUBLE|HUGEINT)/i.test(type);
}

export function defaultFilterOperator(type: string): string {
  return isNumericColumn(type) ? "eq" : "contains";
}

export function filterValueRequired(operator: string): boolean {
  return operator !== "is_null" && operator !== "not_null";
}

export function isCompleteFilter(filter: FilterRow): boolean {
  return Boolean(
    filter.column &&
      (!filterValueRequired(filter.operator) || filter.value.trim() !== ""),
  );
}

export function normalizeFilters(filters: FilterRow[]): FilterRow[] {
  return filters
    .filter(isCompleteFilter)
    .map((filter) => ({
      key: filter.key,
      column: filter.column,
      operator: filter.operator,
      value: filter.value.trim(),
    }));
}
