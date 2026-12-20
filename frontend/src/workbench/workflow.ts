import type { Preset, PresetType, WorkflowStep } from "../types";

export function clone<T>(value: T): T {
  // Workflow models are plain JSON data; JSON cloning also unwraps Vue proxies.
  return JSON.parse(JSON.stringify(value)) as T;
}

export function presetIcon(type: PresetType): string {
  if (type === "datasource") return "database";
  if (type === "sqlset") return "terminal";
  if (type === "report") return "report";
  return "file";
}

export function presetTypeLabel(type: PresetType): string {
  return {
    datasource: "数据源",
    sqlset: "SQL",
    report: "报告",
    output: "输出",
  }[type];
}

export function stepKindForPreset(preset: Preset): WorkflowStep["kind"] {
  if (preset.type === "datasource") return "import";
  if (preset.type === "report") return "render";
  if (preset.type === "output") return "export";
  return "sql";
}

export function defaultPreset(type: PresetType): Preset {
  const params: Record<PresetType, Record<string, string>> = {
    datasource: { kind: "csv", path: "", table: "" },
    sqlset: { mode: "file", file: "", inline_sql: "", query_file: "", limit: "500" },
    report: { template: "", format: "html", query: "" },
    output: {
      filename: "report-package",
      directory: "exports",
      include_report: "true",
      include_database: "true",
      include_source: "true",
    },
  };
  return {
    id: `${type}-${Date.now().toString(36)}`,
    type,
    name: "新 Preset",
    description: "",
    params: clone(params[type]),
  };
}
