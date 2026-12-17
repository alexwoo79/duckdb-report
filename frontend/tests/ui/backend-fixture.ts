import type { Page } from "@playwright/test";

const sqlFiles = [
  { name: "03_pivot.sql", path: "sql/03_pivot.sql" },
  { name: "01_join.sql", path: "sql/01_join.sql" },
  { name: "02_summary.sql", path: "sql/02_summary.sql" },
];

const templates = [
  { name: "monthly_sales.qmd", path: "reports/monthly_sales.qmd" },
  { name: "monthly_sales_python.qmd", path: "reports/monthly_sales_python.qmd" },
];

const tables = [
  { catalog: "sales", schema: "main", name: "orders", type: "BASE TABLE" },
  { catalog: "sales", schema: "main", name: "customers", type: "BASE TABLE" },
  { catalog: "sales", schema: "main", name: "products", type: "BASE TABLE" },
  { catalog: "sales", schema: "main", name: "monthly_sales", type: "VIEW" },
];

const sql = `-- 每月销售概览：按地区汇总订单金额与订单量
SELECT
  region AS 地区,
  date_trunc('month', order_date) AS 月份,
  count(*) AS 订单数,
  round(sum(revenue), 2) AS 销售额
FROM sales.main.orders
WHERE order_date >= DATE '2026-01-01'
GROUP BY 1, 2
ORDER BY 月份 DESC, 销售额 DESC;`;

const report = `---
title: "月度销售分析"
subtitle: "经营数据周报"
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

## 核心发现

华东与华南地区保持稳健增长，高客单价产品贡献了主要增量。

## 销售趋势

\`\`\`{sql}
--| echo: false
SELECT month, revenue FROM sales.main.monthly_sales ORDER BY month;
\`\`\`
`;

const bootstrap = {
  workspace: "/Users/alex/Analytics/月度销售分析",
  database: "/Users/alex/Analytics/月度销售分析/workspace.duckdb",
  workflow: null,
  sqlFiles,
  templates,
  workflows: [{ name: "monthly_sales.json", path: "workflows/monthly_sales.json" }],
  databases: [
    {
      name: "sales",
      path: "/Users/alex/Analytics/月度销售分析/sales.duckdb",
      type: "duckdb",
      readOnly: false,
      isCurrent: true,
    },
  ],
  tables,
  sources: [
    { kind: "csv", path: "data/orders.csv", table: "orders" },
    { kind: "csv", path: "data/customers.csv", table: "customers" },
  ],
  runs: [
    {
      id: "run-20261217",
      name: "2026 年 12 月销售报告",
      htmlPath: "runs/run-20261217/report.html",
      pdfPath: "runs/run-20261217/report.pdf",
      modifiedAt: 1792195200,
    },
    {
      id: "run-20261117",
      name: "2026 年 11 月销售报告",
      htmlPath: "runs/run-20261117/report.html",
      pdfPath: "",
      modifiedAt: 1790035200,
    },
  ],
  queryPages: [
    {
      id: "region-detail",
      name: "地区销售明细",
      description: "按地区和时间范围查看订单表现。",
      sqlFile: "sql/region_detail.sql",
      sql: "SELECT region, sum(revenue) AS revenue FROM orders WHERE region = {{ region }} GROUP BY 1",
      parameters: [
        {
          key: "region",
          label: "地区",
          type: "select",
          required: true,
          defaultValue: "华东",
          placeholder: "请选择地区",
          options: ["华东", "华南", "华北"],
        },
      ],
      maxRows: 200,
      createdAt: "2026-11-28T09:00:00Z",
      updatedAt: "2026-12-16T09:00:00Z",
    },
  ],
  environment: {
    duckdbVersion: "v1.4.3",
    quartoPath: "/usr/local/bin/quarto",
    quartoVersion: "1.7.31",
    rPath: "/usr/local/bin/R",
    rVersion: "4.5.1",
    pythonPath: "/usr/local/bin/python3",
    pythonVersion: "3.12.8",
    jupyterAvailable: true,
    pdfAvailable: true,
  },
  settings: {
    displayName: "DuckDB Report",
    version: "3.0.0",
    workspace: "/Users/alex/Analytics/月度销售分析",
    currentWorkspace: "/Users/alex/Analytics/月度销售分析",
    defaultWorkspace: "/Users/alex/Analytics",
    settingsPath: "/Users/alex/.config/duckdb-report/settings.json",
    workspaceOverride: false,
    uiFontSize: 13,
  },
};

const queryResult = {
  columns: ["地区", "月份", "订单数", "销售额"],
  rows: [
    ["华东", "2026-12-01", 1842, 1284506.25],
    ["华南", "2026-12-01", 1438, 986320.8],
    ["华北", "2026-12-01", 1216, 742815.4],
    ["华东", "2026-11-01", 1731, 1198842.1],
    ["华南", "2026-11-01", 1366, 912775.6],
    ["华北", "2026-11-01", 1152, 698204.3],
  ],
  rowCount: 6,
  truncated: false,
  elapsedMs: 24.8,
  executedSql: sql,
  rowsAffected: 0,
};

const tableResult = {
  columns: ["id", "customer_id", "revenue", "order_date"],
  rows: [
    [10482, 2381, 1680.5, "2026-12-16"],
    [10481, 1706, 980.0, "2026-12-16"],
    [10480, 1954, 2460.8, "2026-12-15"],
    [10479, 2818, 628.4, "2026-12-15"],
    [10478, 1442, 1150.0, "2026-12-15"],
    [10477, 2633, 3299.0, "2026-12-14"],
    [10476, 1908, 748.2, "2026-12-14"],
    [10475, 2241, 1320.6, "2026-12-14"],
  ],
  rowCount: 8,
  truncated: false,
  elapsedMs: 12.4,
  executedSql: 'SELECT * FROM "sales"."main"."orders" LIMIT 200;',
  rowsAffected: 0,
};

const tableInfo = {
  table: tables[0],
  columns: [
    { name: "id", type: "BIGINT", nullable: false, defaultValue: "" },
    { name: "customer_id", type: "BIGINT", nullable: false, defaultValue: "" },
    { name: "revenue", type: "DECIMAL(18,2)", nullable: true, defaultValue: "" },
    { name: "order_date", type: "DATE", nullable: false, defaultValue: "" },
  ],
  keys: [{ name: "orders_pk", type: "PRIMARY KEY", columns: ["id"] }],
  keyColumns: ["id"],
  keyType: "PRIMARY KEY",
  writable: true,
  estimatedRows: 18420,
  columnCount: 4,
  indexCount: 1,
  comment: "订单主表",
  sql: 'CREATE TABLE "sales"."main"."orders" ("id" BIGINT, "customer_id" BIGINT, "revenue" DECIMAL(18,2), "order_date" DATE)',
  relations: [],
};

const shareState = {
  running: true,
  bindIp: "0.0.0.0",
  port: 8787,
  baseUrl: "http://192.168.1.24:8787",
  interfaceAddress: "192.168.1.24",
  startedAt: "2026-12-17T08:30:00Z",
  lastError: "",
  queryTimeoutSecs: 30,
  interfaces: [
    {
      name: "en0",
      address: "192.168.1.24",
      label: "Wi-Fi",
    },
  ],
  shares: [],
};

const shareSource = {
  runId: "run-20261217",
  reportFile: "runs/run-20261217/report.html",
  reportRenderedAt: "2026-12-17T09:20:00Z",
  dataSnapshotAt: "2026-12-17T09:20:00Z",
  datasets: [
    {
      schema: "main",
      name: "customers",
      type: "BASE TABLE",
      columns: [
        { name: "id", type: "BIGINT", nullable: false },
        { name: "name", type: "VARCHAR", nullable: true },
        { name: "region", type: "VARCHAR", nullable: true },
      ],
    },
    {
      schema: "main",
      name: "orders",
      type: "BASE TABLE",
      columns: [
        { name: "id", type: "BIGINT", nullable: false },
        { name: "customer_id", type: "BIGINT", nullable: false },
        { name: "revenue", type: "DECIMAL(18,2)", nullable: true },
        { name: "order_date", type: "DATE", nullable: false },
      ],
    },
  ],
};

export async function installBackendFixture(page: Page): Promise<void> {
  await page.addInitScript(
    ({
      bootstrap,
      sql,
      report,
      queryResult,
      tableResult,
      tableInfo,
      shareState,
      shareSource,
      tables,
    }) => {
      if (!localStorage.getItem("duckdb-report-theme")) {
        localStorage.setItem("duckdb-report-theme", "dark");
      }

      const implementations: Record<string, (...args: unknown[]) => unknown> = {
        Bootstrap: () => bootstrap,
        LoadSQLCompletions: () => ({
          tables: tables.map((table) => ({
            ...table,
            columns: [
              { name: "id", type: "BIGINT", nullable: false, defaultValue: "" },
              { name: "revenue", type: "DECIMAL(18,2)", nullable: true, defaultValue: "" },
              { name: "order_date", type: "DATE", nullable: false, defaultValue: "" },
            ],
          })),
          functions: [
            { name: "sum", kind: "aggregate", signature: "sum(x)", description: "求和" },
            { name: "date_trunc", kind: "scalar", signature: "date_trunc(part, date)", description: "截断日期" },
          ],
          keywords: ["SELECT", "FROM", "WHERE", "GROUP BY", "ORDER BY"],
        }),
        SQLParserCompletions: () => [],
        ListSQLCompletionFiles: () => [],
        ReadText: (path: unknown) => ({
          path,
          content: String(path).endsWith(".qmd") ? report : sql,
        }),
        SaveText: (path: unknown, content: unknown) => ({ path, content }),
        SaveSQLAs: (_content: unknown) => ({
          path: "sql/untitled.sql",
          content: sql,
        }),
        SaveQMDAs: (_content: unknown) => ({
          path: "reports/untitled.qmd",
          content: report,
        }),
        SaveWorkflow: () => undefined,
        CheckForUpdates: () => ({
          currentVersion: "3.0.0",
          latestVersion: "3.0.0",
          available: false,
          releaseName: "",
          releaseUrl: "",
          publishedAt: "",
          releaseNotes: "",
          assetName: "",
          assetSize: 0,
        }),
        ListRuns: () => bootstrap.runs,
        LoadDataCatalog: () => ({
          databases: bootstrap.databases,
          tables: bootstrap.tables,
          sources: bootstrap.sources,
        }),
        RunSQL: (query: unknown) =>
          String(query).includes("SELECT *") ? tableResult : queryResult,
        RunSQLWithParams: () => queryResult,
        LoadTableEditorInfo: () => tableInfo,
        ExportQueryCSV: () => "exports/sales.csv",
        ExportQueryParquet: () => "exports/sales.parquet",
        GetShareState: () => shareState,
        InspectShareSource: () => shareSource,
        InspectWorkspaceShareSource: () => shareSource,
        SaveQueryPage: (page: unknown) => page,
        DeleteQueryPage: () => undefined,
        ListSheets: () => [],
      };

      const app = new Proxy(implementations, {
        get(target, property) {
          if (typeof property !== "string") return undefined;
          return target[property] ?? (async () => null);
        },
      });

      Object.defineProperty(window, "go", {
        configurable: true,
        value: { main: { App: app } },
      });
      Object.defineProperty(window, "runtime", {
        configurable: true,
        value: {
          EventsOn: () => () => undefined,
          EventsOnMultiple: () => () => undefined,
          EventsOff: () => undefined,
          EventsEmit: () => undefined,
        },
      });
    },
    {
      bootstrap,
      sql,
      report,
      queryResult,
      tableResult,
      tableInfo,
      shareState,
      shareSource,
      tables,
    },
  );
}

export async function openApp(
  page: Page,
  options: { theme?: "dark" | "light" | "abyss" | "paper" } = {},
): Promise<void> {
  await installBackendFixture(page);
  await page.route("**/preview/**", async (route) => {
    await route.fulfill({
      status: 200,
      contentType: "text/html; charset=utf-8",
      body: `<!doctype html>
        <html lang="zh-CN">
          <head><meta charset="utf-8"><title>报告预览</title></head>
          <body style="margin:0;padding:40px;font:15px/1.7 system-ui;color:#1f2937;background:#fff">
            <h1 style="margin:0 0 8px;font-size:28px">月度销售分析</h1>
            <p style="margin:0;color:#64748b">2026 年 12 月 · 经营数据周报</p>
            <h2 style="margin:32px 0 8px;font-size:20px">核心发现</h2>
            <p>华东与华南地区保持稳健增长，高客单价产品贡献了主要增量。</p>
          </body>
        </html>`,
    });
  });
  await page.goto("/");
  await page.locator(".app-body").waitFor();
  await page.locator(".loading-screen").waitFor({ state: "detached" });
  const targetTheme = options.theme ?? "dark";
  const themeOrder = ["dark", "light", "abyss", "paper"] as const;
  for (let attempt = 0; attempt < themeOrder.length; attempt += 1) {
    const currentTheme = await page.locator("html").getAttribute("data-theme");
    if (currentTheme === targetTheme) break;
    await page.getByRole("button", { name: "切换主题" }).click();
  }
  await page.locator("html").waitFor();
  if (
    (await page.locator("html").getAttribute("data-theme")) !== targetTheme
  ) {
    throw new Error(`Unable to switch UI fixture to the ${targetTheme} theme`);
  }
}
