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

const regionDetailSQL = `SELECT region, sum(revenue) AS revenue
FROM sales.main.orders
WHERE region = $region
GROUP BY 1;`;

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
      sql: regionDetailSQL,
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
    build: "a1b2c3d-dirty",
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
  desiredRunning: true,
  keepAwake: true,
  sleepPrevented: true,
  powerError: "",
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
  currentCatalog: "workspace",
  datasets: [
    {
      catalog: "workspace",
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
      catalog: "workspace",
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

export async function installBackendFixture(
  page: Page,
  options: {
    erDiagram?: boolean;
    erDiagramManifest?: boolean;
    physicalFKs?: boolean;
    selfRelation?: boolean;
    shareLink?: boolean;
  } = {},
): Promise<void> {
  await page.addInitScript(
    ({
      bootstrap,
      sql,
      regionDetailSQL,
      report,
      queryResult,
      tableResult,
      tableInfo,
      shareState,
      shareSource,
      tables,
      erDiagram,
      erDiagramManifest,
      physicalFKs,
      selfRelation,
      shareLink,
    }) => {
      if (!localStorage.getItem("duckdb-report-theme")) {
        localStorage.setItem("duckdb-report-theme", "dark");
      }

      const defaultColumns = [
        { name: "id", type: "BIGINT", nullable: false, defaultValue: "" },
        { name: "revenue", type: "DECIMAL(18,2)", nullable: true, defaultValue: "" },
        { name: "order_date", type: "DATE", nullable: false, defaultValue: "" },
      ];
      const erColumns: Record<string, typeof defaultColumns> = {
        customers: [
          { name: "id", type: "BIGINT", nullable: false, defaultValue: "" },
          { name: "name", type: "VARCHAR", nullable: false, defaultValue: "" },
          { name: "region", type: "VARCHAR", nullable: true, defaultValue: "" },
          { name: "created_at", type: "DATE", nullable: false, defaultValue: "" },
        ],
        products: [
          { name: "id", type: "BIGINT", nullable: false, defaultValue: "" },
          { name: "sku", type: "VARCHAR", nullable: false, defaultValue: "" },
          { name: "name", type: "VARCHAR", nullable: false, defaultValue: "" },
          { name: "category", type: "VARCHAR", nullable: true, defaultValue: "" },
          { name: "price", type: "DECIMAL(18,2)", nullable: true, defaultValue: "" },
        ],
        orders: [
          { name: "id", type: "BIGINT", nullable: false, defaultValue: "" },
          { name: "customer_id", type: "BIGINT", nullable: false, defaultValue: "" },
          { name: "product_id", type: "BIGINT", nullable: false, defaultValue: "" },
          { name: "revenue", type: "DECIMAL(18,2)", nullable: true, defaultValue: "" },
          { name: "order_date", type: "DATE", nullable: false, defaultValue: "" },
        ],
        monthly_sales: [
          { name: "month", type: "DATE", nullable: false, defaultValue: "" },
          { name: "region", type: "VARCHAR", nullable: true, defaultValue: "" },
          { name: "revenue", type: "DECIMAL(18,2)", nullable: true, defaultValue: "" },
          { name: "order_count", type: "BIGINT", nullable: false, defaultValue: "" },
        ],
        订单明细: [
          { name: "id", type: "BIGINT", nullable: false, defaultValue: "" },
          { name: "order_id", type: "BIGINT", nullable: false, defaultValue: "" },
          { name: "product_id", type: "BIGINT", nullable: false, defaultValue: "" },
          { name: "quantity", type: "INTEGER", nullable: false, defaultValue: "" },
          { name: "unit_price", type: "DECIMAL(18,2)", nullable: true, defaultValue: "" },
        ],
      };
      const resolvedSourceTables = erDiagram
        ? [
            ...tables,
            {
              catalog: "sales",
              schema: "main",
              name: "订单明细",
              type: "BASE TABLE",
            },
          ]
        : tables;
      const resolvedTablesBase = resolvedSourceTables.map((table) => ({
        ...table,
        columns: erDiagram
          ? (erColumns[table.name] ?? defaultColumns)
          : defaultColumns,
      }));
      const resolvedTables = selfRelation
        ? [
            ...resolvedTablesBase.filter(
              (table) => table.name === "customers",
            ),
            ...resolvedTablesBase.filter(
              (table) => table.name !== "customers",
            ),
          ]
        : resolvedTablesBase;
      const customers = resolvedTables.find((table) => table.name === "customers");
      const products = resolvedTables.find((table) => table.name === "products");
      const orders = resolvedTables.find((table) => table.name === "orders");
      const monthlySales = resolvedTables.find(
        (table) => table.name === "monthly_sales",
      );
      const orderDetails = resolvedTables.find(
        (table) => table.name === "订单明细",
      );
      const fieldRelations =
        erDiagram &&
        physicalFKs &&
        customers &&
        products &&
        orders &&
        orderDetails
          ? [
              {
                name: "orders_customer_id_fkey",
                label: "customer_id",
                cardinality: "N:1",
                direction: "outgoing",
                source: orders,
                sourceColumns: ["customer_id"],
                target: customers,
                targetColumns: ["id"],
              },
              {
                name: "orders_product_id_fkey",
                label: "product_id",
                cardinality: "N:1",
                direction: "outgoing",
                source: orders,
                sourceColumns: ["product_id"],
                target: products,
                targetColumns: ["id"],
              },
              {
                name: "order_details_order_id_fkey",
                label: "order_id",
                cardinality: "N:1",
                direction: "outgoing",
                source: orderDetails,
                sourceColumns: ["order_id"],
                target: orders,
                targetColumns: ["id"],
              },
              {
                name: "order_details_product_id_fkey",
                label: "product_id",
                cardinality: "N:1",
                direction: "outgoing",
                source: orderDetails,
                sourceColumns: ["product_id"],
                target: products,
                targetColumns: ["id"],
              },
            ]
          : [];
      const diagramRelations = [
        {
          name: "客户关系 · 外键",
          label: "customer_id",
          cardinality: "N:1",
          direction: "incoming",
          source: customers,
          sourceColumns: ["id"],
          target: orders,
          targetColumns: ["customer_id"],
        },
        {
          name: "商品映射 · 映射",
          label: "product_id",
          cardinality: "N:1",
          direction: "incoming",
          source: products,
          sourceColumns: ["id"],
          target: orders,
          targetColumns: ["product_id"],
        },
        {
          name: "订单明细 · 外键",
          label: "order_id",
          cardinality: "N:1",
          direction: "incoming",
          source: orderDetails,
          sourceColumns: ["order_id"],
          target: orders,
          targetColumns: ["id"],
        },
        {
          name: "月度汇总 · 视图",
          label: "revenue + order_date",
          cardinality: "N:1",
          direction: "outgoing",
          source: orders,
          sourceColumns: ["revenue", "order_date"],
          target: monthlySales,
          targetColumns: ["month", "revenue"],
        },
      ];
      if (selfRelation && customers) {
        const selfRelationValue = {
          name: "客户推荐 · 自关联",
          label: "referred_by_id",
          cardinality: "N:0..1",
          direction: "outgoing",
          source: customers,
          sourceColumns: ["id"],
          target: customers,
          targetColumns: ["id"],
        };
        fieldRelations.push(selfRelationValue);
        diagramRelations.push(selfRelationValue);
      }
      const workflowRelations =
        erDiagram && customers && orderDetails
          ? [
              ...diagramRelations.map((relation) => ({
                ...relation,
                label: relation.name.replace(
                  / · (外键|映射|视图)$/,
                  "",
                ),
                sourceColumns: [],
                targetColumns: [],
              })),
              {
                name: "批次清洗 · 加载",
                label: "清洗批次",
                cardinality: "",
                direction: "outgoing",
                source: customers,
                sourceColumns: [],
                target: orderDetails,
                targetColumns: [],
              },
            ]
          : [];
      const selectedDiagramTable =
        selfRelation && customers ? customers : orders;
      const selectedDiagramColumns =
        selfRelation && customers
          ? erColumns.customers
          : erColumns.orders;
      const diagramTableInfo =
        erDiagram &&
        selectedDiagramTable &&
        selectedDiagramColumns &&
        customers &&
        products &&
        orders &&
        monthlySales &&
        orderDetails
          ? {
              ...tableInfo,
              table: selectedDiagramTable,
              columns: selectedDiagramColumns,
              relations: fieldRelations.filter(
                (relation) =>
                  relation.source?.name === selectedDiagramTable.name ||
                  relation.target?.name === selectedDiagramTable.name,
              ),
            }
          : tableInfo;
      const fieldTableInfos = new Map<string, typeof diagramTableInfo>();
      if (erDiagram) {
        for (const table of resolvedTables) {
          fieldTableInfos.set(table.name, {
            ...diagramTableInfo,
            table,
            columns: table.columns ?? [],
            relations: fieldRelations.filter(
              (relation) =>
                relation.source?.name === table.name ||
                relation.target?.name === table.name,
            ),
          });
        }
      }

      const recipientLink = {
        shareId: "share-demo",
        recipientId: "recipient-demo",
        name: "张经理",
        url: "http://192.168.1.24:8787/s/share-demo#t=demo-token",
        expiresAt: "",
        allowedCidrs: [],
      };
      const resolvedShareState = shareLink
        ? {
            ...shareState,
            shares: [
              {
                id: "share-demo",
                name: "年度经营分享",
                runId: "run-20261217",
                reportFile: "runs/run-20261217/report.html",
                reportRenderedAt: "2026-12-17T09:20:00Z",
                disabled: false,
                passwordProtected: false,
                datasets: [],
                queries: [],
                recipients: [
                  {
                    id: "recipient-demo",
                    name: "张经理",
                    createdAt: "2026-12-17T09:30:00Z",
                    expiresAt: "",
                    revokedAt: "",
                    allowedCidrs: [],
                    status: "active",
                    recoverable: true,
                  },
                ],
                createdAt: "2026-12-17T09:25:00Z",
                updatedAt: "2026-12-17T09:30:00Z",
                dataUpdatedAt: "2026-12-17T09:20:00Z",
              },
            ],
          }
        : shareState;

      const implementations: Record<string, (...args: unknown[]) => unknown> = {
        Bootstrap: () => bootstrap,
        LoadSQLCompletions: () => ({
          tables: resolvedTables,
          functions: [
            { name: "sum", kind: "aggregate", signature: "sum(x)", description: "求和" },
            { name: "date_trunc", kind: "scalar", signature: "date_trunc(part, date)", description: "截断日期" },
          ],
          keywords: ["SELECT", "FROM", "WHERE", "GROUP BY", "ORDER BY"],
        }),
        SQLParserCompletions: () => [],
        ListSQLCompletionFiles: () => [],
        ReadText: (path: unknown) => {
          const filePath = String(path);
          return {
            path,
            content: filePath.endsWith(".qmd")
              ? report
              : filePath.endsWith("region_detail.sql")
                ? regionDetailSQL
                : sql,
          };
        },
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
        LoadTableEditorInfo: (table: unknown) => {
          const name = (table as { name?: string } | undefined)?.name;
          return (name && fieldTableInfos.get(name)) || diagramTableInfo;
        },
        ExportQueryCSV: () => "exports/sales.csv",
        ExportQueryParquet: () => "exports/sales.parquet",
        LoadERDiagramInfo: () => ({
          available: Boolean(erDiagram && erDiagramManifest),
          table: {
            catalog: "sales",
            schema: "main",
            name: "ER_DIAGRAM",
            type: "BASE TABLE",
          },
          relations:
            erDiagram && erDiagramManifest ? workflowRelations : [],
        }),
        SaveERDiagram: (filename: unknown, content: unknown) => {
          (
            window as Window & {
              __lastERDiagramExport?: {
                filename: string;
                content: string;
              };
            }
          ).__lastERDiagramExport = {
            filename: String(filename),
            content: String(content),
          };
          return `exports/${String(filename)}`;
        },
        SaveShareQRCode: (filename: unknown, content: unknown) => {
          (
            window as Window & {
              __lastShareQRCodeExport?: {
                filename: string;
                content: string;
              };
            }
          ).__lastShareQRCodeExport = {
            filename: String(filename),
            content: String(content),
          };
          return `exports/${String(filename)}`;
        },
        GetShareState: () => resolvedShareState,
        SetShareKeepAwake: (enabled: unknown) => {
          resolvedShareState.keepAwake = Boolean(enabled);
          resolvedShareState.sleepPrevented =
            resolvedShareState.running && resolvedShareState.keepAwake;
          return resolvedShareState;
        },
        GetShareRecipientLink: () => recipientLink,
        InspectShareSource: () => shareSource,
        InspectWorkspaceShareSource: () => shareSource,
        LoadDistinctColumnValues: (column: unknown) => {
          const value = String(column);
          if (value.endsWith(".region")) return ["华东", "华南", "华北"];
          if (value.endsWith(".status")) return ["paid", "pending"];
          return [];
        },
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
      regionDetailSQL,
      report,
      queryResult,
      tableResult,
      tableInfo,
      shareState,
      shareSource,
      tables,
      erDiagram: Boolean(options.erDiagram),
      erDiagramManifest: Boolean(
        options.erDiagramManifest ?? options.erDiagram,
      ),
      physicalFKs: Boolean(options.physicalFKs ?? options.erDiagram),
      selfRelation: Boolean(options.selfRelation),
      shareLink: Boolean(options.shareLink),
    },
  );
}

export async function openApp(
  page: Page,
  options: {
    theme?: "dark" | "light" | "abyss" | "paper";
    erDiagram?: boolean;
    erDiagramManifest?: boolean;
    physicalFKs?: boolean;
    selfRelation?: boolean;
    shareLink?: boolean;
  } = {},
): Promise<void> {
  await installBackendFixture(page, {
    erDiagram: options.erDiagram,
    erDiagramManifest: options.erDiagramManifest,
    physicalFKs: options.physicalFKs,
    selfRelation: options.selfRelation,
    shareLink: options.shareLink,
  });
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
