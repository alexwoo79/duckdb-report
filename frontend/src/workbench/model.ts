import type {
  DatabaseRef,
  PresetType,
  TableRef,
  ViewName,
} from "../types";

export interface LogEntry {
  time: string;
  level: "info" | "success" | "error";
  text: string;
}

export interface StepState {
  status: "idle" | "running" | "success" | "error";
  message: string;
  duration: number;
}

export const themeOptions = [
  { id: "dark", label: "石墨", description: "低干扰，适合长时间分析" },
  { id: "light", label: "明亮", description: "清晰通透，适合展示" },
  { id: "abyss", label: "深海", description: "冷调深蓝，适合夜间分析" },
  { id: "paper", label: "暖纸", description: "柔和暖色，适合文档阅读" },
] as const;

export type ThemeName = (typeof themeOptions)[number]["id"];

export const presetTypeOptions: Array<{ value: PresetType; label: string }> = [
  { value: "datasource", label: "数据源" },
  { value: "sqlset", label: "SQL 参数集" },
  { value: "report", label: "报告模板" },
  { value: "output", label: "输出配置" },
];

export const uiFontSizeOptions = [
  { value: 11, label: "小" },
  { value: 13, label: "标准" },
  { value: 15, label: "大" },
  { value: 17, label: "特大" },
];

export interface AssetSchemaNode {
  name: string;
  tables: TableRef[];
}

export interface AssetDatabaseNode {
  database: DatabaseRef;
  schemas: AssetSchemaNode[];
  tableCount: number;
}

export const analysisFlowSteps: Array<{
  number: string;
  view: ViewName;
  title: string;
  description: string;
}> = [
  {
    number: "01",
    view: "data",
    title: "导入与检查数据",
    description: "导入 CSV / Excel 或连接数据库，在表编辑器中检查字段、结构与数据。",
  },
  {
    number: "02",
    view: "sql",
    title: "SQL 分析",
    description: "运行只读查询并沉淀结果表，逐步核查数据口径与质量问题。",
  },
  {
    number: "03",
    view: "report",
    title: "生成报告",
    description: "在 QMD 中编排分析内容，渲染可复用的 HTML 或 PDF 报告。",
  },
  {
    number: "04",
    view: "query",
    title: "参数化查询",
    description: "保存只读 SELECT / WITH 页面，按参数重复执行下钻查询。",
  },
  {
    number: "05",
    view: "share",
    title: "局域网分享",
    description: "发布报告、数据表和参数化查询，管理接收人与访问链接。",
  },
];

export const newQMDContent = `---
title: "{{title}}"
subtitle: "Quarto 分析报告"
date: today
lang: zh-CN
format:
  html:
    toc: true
    embed-resources: true
execute:
  echo: false
  warning: false
  message: false
---

## 分析说明

在新的 QMD 文件中编写报告内容。
`;
