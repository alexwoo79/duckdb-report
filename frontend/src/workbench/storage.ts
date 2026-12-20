export const sidebarWidthStorageKey = "duckdb-report-sidebar-width";
export const treeExpansionStorageKey = "duckdb-report-database-tree-expansion";

export function loadSidebarWidth(): number {
  const value = Number(localStorage.getItem(sidebarWidthStorageKey));
  return Number.isFinite(value) && value >= 240 ? value : 264;
}

export function loadTreeExpansion(): Record<string, boolean> {
  try {
    const value = JSON.parse(localStorage.getItem(treeExpansionStorageKey) ?? "{}");
    if (!value || typeof value !== "object" || Array.isArray(value)) return {};
    return value as Record<string, boolean>;
  } catch {
    return {};
  }
}
