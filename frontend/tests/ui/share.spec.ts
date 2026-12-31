import { expect, test, type Page } from "@playwright/test";
import { resolve } from "node:path";

test.use({
  viewport: { width: 393, height: 852 },
  hasTouch: true,
  isMobile: true,
});

async function installShareMock(page: Page): Promise<void> {
  await page.route("**/s/mobile-export", async (route) => {
    await route.fulfill({
      path: resolve(process.cwd(), "share.html"),
      contentType: "text/html; charset=utf-8",
    });
  });
  await page.route(
    "**/api/v1/shares/mobile-export/session",
    async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: "{}",
      });
    },
  );
  await page.route(
    "**/api/v1/shares/mobile-export/meta",
    async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          name: "数据分享",
          reportFile: "",
          dataUpdatedAt: "",
          datasets: [],
          queries: [
            {
              id: "contracts",
              name: "合同分类查询",
              description: "",
              maxRows: 100,
              parameters: [
                {
                  key: "leader_name",
                  label: "分管领导",
                  type: "select",
                  required: true,
                  defaultValue: "于劲",
                  placeholder: "",
                  options: ["于劲"],
                },
                {
                  key: "business_type",
                  label: "业务类型",
                  type: "select",
                  required: true,
                  defaultValue: "研究业务",
                  placeholder: "",
                  options: ["研究业务"],
                },
                {
                  key: "contract_status",
                  label: "合同状态",
                  type: "select",
                  required: false,
                  defaultValue: "",
                  placeholder: "",
                  options: ["正常推进"],
                },
                {
                  key: "settlement_category",
                  label: "结算状态",
                  type: "select",
                  required: false,
                  defaultValue: "",
                  placeholder: "",
                  options: ["未结算"],
                },
              ],
            },
          ],
        }),
      });
    },
  );
  await page.route(
    "**/api/v1/shares/mobile-export/queries/contracts/run",
    async (route) => {
      const columns = [
        "合同编号",
        "业务类型",
        "项目名称",
        "签订日期",
        "合同金额",
        "合同状态",
      ];
      const rows = Array.from({ length: 12 }, (_, index) => [
        `CRCCRE-JT-JTZB-G-2023-${String(index + 1).padStart(4, "0")}`,
        "研究业务",
        "重点城市更新项目",
        "2023-09-07",
        123456.78,
        "正常推进",
      ]);
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          queryId: "contracts",
          resultId: "qrs_mobile_contracts",
          columns,
          columnMetadata: [
            { name: "合同编号", type: "VARCHAR", nullable: false },
            { name: "业务类型", type: "VARCHAR", nullable: true },
            { name: "项目名称", type: "VARCHAR", nullable: true },
            { name: "签订日期", type: "DATE", nullable: true },
            { name: "合同金额", type: "DECIMAL(18,2)", nullable: true },
            { name: "合同状态", type: "VARCHAR", nullable: true },
          ],
          rows,
          summary: [],
          total: 12,
          page: 1,
          pageSize: 50,
          rowCount: 12,
          truncated: false,
          elapsedMs: 2,
          parameters: [
            "leader_name",
            "business_type",
            "contract_status",
            "settlement_category",
          ],
        }),
      });
    },
  );
  await page.route(
    "**/api/v1/shares/mobile-export/query-results/qrs_mobile_contracts/query",
    async (route) => {
      const payload = route.request().postDataJSON() as {
        page?: number;
        pageSize?: number;
      };
      const columns = [
        { name: "合同编号", type: "VARCHAR", nullable: false },
        { name: "业务类型", type: "VARCHAR", nullable: true },
        { name: "项目名称", type: "VARCHAR", nullable: true },
        { name: "签订日期", type: "DATE", nullable: true },
        { name: "合同金额", type: "DECIMAL(18,2)", nullable: true },
        { name: "合同状态", type: "VARCHAR", nullable: true },
      ];
      const pageSize = payload.pageSize ?? 50;
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          datasetId: "result",
          columns,
          rows: Array.from({ length: 12 }, (_, index) => [
            `CRCCRE-JT-JTZB-G-2023-${String(index + 1).padStart(4, "0")}`,
            "研究业务",
            "重点城市更新项目",
            "2023-09-07",
            123456.78,
            "正常推进",
          ]).slice(0, pageSize),
          summary: [],
          total: 12,
          page: payload.page ?? 1,
          pageSize,
          elapsedMs: 1,
        }),
      });
    },
  );
  await page.route(
    "**/api/v1/shares/mobile-export/query-results/qrs_mobile_contracts/export",
    async (route) => {
      const payload = route.request().postDataJSON() as {
        paperSize?: string;
        orientation?: string;
      };
      if (payload.paperSize !== "A3" || payload.orientation !== "portrait") {
        throw new Error(
          `unexpected PDF layout: ${payload.paperSize ?? ""} ${payload.orientation ?? ""}`,
        );
      }
      await new Promise((resolveDelay) => setTimeout(resolveDelay, 500));
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          url: "/api/v1/shares/mobile-export/exports/test-ticket",
          filename: "合同分类查询.pdf",
        }),
      });
    },
  );
  await page.route(
    "**/api/v1/shares/mobile-export/exports/test-ticket",
    async (route) => {
      await route.fulfill({
        status: 200,
        headers: {
          "Content-Type": "application/pdf",
          "Content-Disposition": 'attachment; filename="contract-query.pdf"',
        },
        body: "%PDF-1.4\n",
      });
    },
  );
}

async function installDisplaySettingsShareMock(page: Page): Promise<void> {
  const columns = [
    { name: "项目", type: "VARCHAR", nullable: false },
    { name: "金额", type: "DECIMAL(18,2)", nullable: true },
    { name: "完成率", type: "DOUBLE", nullable: true },
  ];
  const rows = [
    ["超限项目", 123456789, 120.5],
    ["负数项目", -50000, 80],
  ];
  const summary = [
    {
      column: "项目",
      count: 2,
      numericCount: 0,
      sum: null,
      avg: null,
      min: null,
      max: null,
    },
    {
      column: "金额",
      count: 2,
      numericCount: 2,
      sum: 123406789,
      avg: 61703394.5,
      min: -50000,
      max: 123456789,
    },
    {
      column: "完成率",
      count: 2,
      numericCount: 2,
      sum: 200.5,
      avg: 100.25,
      min: 80,
      max: 120.5,
    },
  ];

  await page.route("**/s/display-settings-share", async (route) => {
    await route.fulfill({
      path: resolve(process.cwd(), "share.html"),
      contentType: "text/html; charset=utf-8",
    });
  });
  await page.route(
    "**/api/v1/shares/display-settings-share/session",
    async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: "{}",
      });
    },
  );
  await page.route(
    "**/api/v1/shares/display-settings-share/meta",
    async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          name: "显示设置测试",
          reportFile: "",
          dataUpdatedAt: "",
          datasets: [
            {
              id: "metrics",
              label: "指标表",
              columns,
            },
          ],
          queries: [
            {
              id: "metrics-query",
              name: "指标查询",
              description: "",
              maxRows: 100,
              parameters: [],
            },
          ],
        }),
      });
    },
  );
  await page.route(
    "**/api/v1/shares/display-settings-share/datasets/metrics/query",
    async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          datasetId: "metrics",
          columns,
          rows,
          summary,
          total: rows.length,
          page: 1,
          pageSize: 50,
          elapsedMs: 1,
        }),
      });
    },
  );
  await page.route(
    "**/api/v1/shares/display-settings-share/queries/metrics-query/run",
    async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          queryId: "metrics-query",
          resultId: "qrs_display_settings",
          columns: columns.map((column) => column.name),
          columnMetadata: columns,
          rows,
          summary,
          total: rows.length,
          page: 1,
          pageSize: 50,
          rowCount: rows.length,
          truncated: false,
          elapsedMs: 1,
          parameters: [],
        }),
      });
    },
  );
}

async function installTabStateShareMock(page: Page): Promise<void> {
  const metricColumns = [
    { name: "项目", type: "VARCHAR", nullable: false },
    { name: "金额", type: "DECIMAL(18,2)", nullable: true },
    { name: "完成率", type: "DOUBLE", nullable: true },
  ];
  const metricRows = [
    ["超限项目", 123456789, 120.5],
    ["负数项目", -50000, 80],
  ];
  const metricSummary = [
    {
      column: "项目",
      count: 2,
      numericCount: 0,
      sum: null,
      avg: null,
      min: null,
      max: null,
    },
    {
      column: "金额",
      count: 2,
      numericCount: 2,
      sum: 123406789,
      avg: 61703394.5,
      min: -50000,
      max: 123456789,
    },
    {
      column: "完成率",
      count: 2,
      numericCount: 2,
      sum: 200.5,
      avg: 100.25,
      min: 80,
      max: 120.5,
    },
  ];
  const orderColumns = [
    { name: "订单号", type: "VARCHAR", nullable: false },
    { name: "地区", type: "VARCHAR", nullable: true },
    { name: "订单金额", type: "DECIMAL(18,2)", nullable: true },
  ];
  const orderRows = [
    ["ORD-001", "华东", 125000],
    ["ORD-002", "华南", -5000],
  ];
  const orderSummary = [
    {
      column: "订单号",
      count: 2,
      numericCount: 0,
      sum: null,
      avg: null,
      min: null,
      max: null,
    },
    {
      column: "地区",
      count: 2,
      numericCount: 0,
      sum: null,
      avg: null,
      min: null,
      max: null,
    },
    {
      column: "订单金额",
      count: 2,
      numericCount: 2,
      sum: 120000,
      avg: 60000,
      min: -5000,
      max: 125000,
    },
  ];

  await page.route("**/s/tab-state-share", async (route) => {
    await route.fulfill({
      path: resolve(process.cwd(), "share.html"),
      contentType: "text/html; charset=utf-8",
    });
  });
  await page.route(
    "**/api/v1/shares/tab-state-share/session",
    async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: "{}",
      });
    },
  );
  await page.route(
    "**/api/v1/shares/tab-state-share/meta",
    async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          name: "Tab 暂存测试",
          reportFile: "",
          dataUpdatedAt: "2026-12-31T00:00:00Z",
          datasets: [
            { id: "metrics", label: "指标表", columns: metricColumns },
            { id: "orders", label: "订单表", columns: orderColumns },
          ],
          queries: [
            {
              id: "query-a",
              name: "指标查询",
              description: "",
              maxRows: 100,
              parameters: [],
            },
            {
              id: "query-b",
              name: "订单查询",
              description: "",
              maxRows: 100,
              parameters: [],
            },
          ],
        }),
      });
    },
  );
  for (const dataset of [
    {
      id: "metrics",
      columns: metricColumns,
      rows: metricRows,
      summary: metricSummary,
    },
    {
      id: "orders",
      columns: orderColumns,
      rows: orderRows,
      summary: orderSummary,
    },
  ]) {
    await page.route(
      `**/api/v1/shares/tab-state-share/datasets/${dataset.id}/query`,
      async (route) => {
        const payload = route.request().postDataJSON() as {
          page?: number;
          pageSize?: number;
        };
        await route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            datasetId: dataset.id,
            columns: dataset.columns,
            rows: dataset.rows,
            summary: dataset.summary,
            total: dataset.rows.length,
            page: payload.page ?? 1,
            pageSize: payload.pageSize ?? 50,
            elapsedMs: 1,
          }),
        });
      },
    );
  }
  for (const query of [
    {
      id: "query-a",
      resultId: "qrs_query_a",
      columns: metricColumns,
      rows: metricRows,
      summary: metricSummary,
    },
    {
      id: "query-b",
      resultId: "qrs_query_b",
      columns: orderColumns,
      rows: orderRows,
      summary: orderSummary,
    },
  ]) {
    await page.route(
      `**/api/v1/shares/tab-state-share/queries/${query.id}/run`,
      async (route) => {
        await route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            queryId: query.id,
            resultId: query.resultId,
            columns: query.columns.map((column) => column.name),
            columnMetadata: query.columns,
            rows: query.rows,
            summary: query.summary,
            total: query.rows.length,
            page: 1,
            pageSize: 50,
            rowCount: query.rows.length,
            truncated: false,
            elapsedMs: 1,
            parameters: [],
          }),
        });
      },
    );
    await page.route(
      `**/api/v1/shares/tab-state-share/query-results/${query.resultId}/query`,
      async (route) => {
        const payload = route.request().postDataJSON() as {
          page?: number;
          pageSize?: number;
        };
        await route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            datasetId: "result",
            columns: query.columns,
            rows: query.rows,
            summary: query.summary,
            total: query.rows.length,
            page: payload.page ?? 1,
            pageSize: payload.pageSize ?? 50,
            elapsedMs: 1,
          }),
        });
      },
    );
  }
}

test("share display settings control summary units and cell colors", async ({
  page,
}) => {
  await installDisplaySettingsShareMock(page);
  await page.goto(
    "http://127.0.0.1:4173/s/display-settings-share#dataset=metrics",
  );
  const table = page.locator(".table-frame table");
  await expect(table).toBeVisible();

  const highCell = table
    .locator("tbody tr")
    .filter({ hasText: "超限项目" })
    .locator("td")
    .nth(2);
  const negativeCell = table
    .locator("tbody tr")
    .filter({ hasText: "负数项目" })
    .locator("td")
    .nth(1);
  await expect(highCell).toHaveClass(/warning-high/);
  await expect(negativeCell).toHaveClass(/warning-negative/);

  const settingsButton = page
    .locator(".query-bar .filter-toggle")
    .filter({ hasText: "设置" });
  await settingsButton.click();
  const settings = page.locator(".display-settings-popover");
  await expect(settings).toBeVisible();
  await expect(
    page.getByRole("button", { name: "合计按万", exact: true }),
  ).toHaveCount(0);
  const settingsBounds = await settings.boundingBox();
  expect(settingsBounds?.x ?? -1).toBeGreaterThanOrEqual(0);
  expect(
    (settingsBounds?.x ?? 0) + (settingsBounds?.width ?? 9999),
  ).toBeLessThanOrEqual(393);
  expect(settingsBounds?.y ?? -1).toBeGreaterThanOrEqual(0);
  expect(
    (settingsBounds?.y ?? 0) + (settingsBounds?.height ?? 9999),
  ).toBeLessThanOrEqual(852);
  await expect(
    settings.getByRole("radio", { name: "原值", exact: true }),
  ).toHaveAttribute("aria-checked", "true");
  await expect(
    settings.getByRole("switch", { name: "负数颜色显示" }),
  ).toHaveAttribute("aria-checked", "true");
  await expect(
    settings.getByRole("switch", { name: "百分比超过 100% 颜色显示" }),
  ).toHaveAttribute("aria-checked", "true");
  await expect(
    settings.getByRole("switch", { name: "导出汇总行数据" }),
  ).toHaveAttribute("aria-checked", "false");

  await settings
    .getByRole("radio", { name: "亿", exact: true })
    .click();
  const amountSummary = table
    .locator("tfoot tr.summary-row td")
    .nth(1);
  await expect(amountSummary).toContainText("合计（亿）");
  await expect(amountSummary).toContainText("1.23");
  await expect(
    table.locator("tfoot tr.summary-row td").nth(2),
  ).toContainText("均值");
  await expect(
    table.locator("tfoot tr.summary-row td").nth(2),
  ).toContainText("100.25");

  await settings
    .getByRole("switch", { name: "负数颜色显示" })
    .click();
  await expect(negativeCell).not.toHaveClass(/warning-negative/);
  await expect(highCell).toHaveClass(/warning-high/);

  await settings
    .getByRole("switch", { name: "百分比超过 100% 颜色显示" })
    .click();
  await expect(highCell).not.toHaveClass(/warning-high/);
  await expect(settingsButton).toContainText("3");

  await settings.getByRole("button", { name: "恢复默认" }).click();
  await expect(amountSummary).toContainText("合计");
  await expect(amountSummary).toContainText("123,406,789");
  await expect(negativeCell).toHaveClass(/warning-negative/);
  await expect(highCell).toHaveClass(/warning-high/);
  await expect(
    settings.getByRole("radio", { name: "原值", exact: true }),
  ).toHaveAttribute("aria-checked", "true");
});

test("share settings include the summary row in Excel and quick print", async ({
  page,
}) => {
  await page.addInitScript(() => {
    window.print = () => undefined;
  });
  await installDisplaySettingsShareMock(page);

  const exportPayloads: Array<{
    includeSummary?: boolean;
    summaryUnit?: string;
  }> = [];
  await page.route(
    "**/api/v1/shares/display-settings-share/datasets/metrics/export",
    async (route) => {
      exportPayloads.push(
        route.request().postDataJSON() as {
          includeSummary?: boolean;
          summaryUnit?: string;
        },
      );
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          url: "/api/v1/shares/display-settings-share/exports/summary-ticket",
          filename: "指标表.xlsx",
        }),
      });
    },
  );
  await page.route(
    "**/api/v1/shares/display-settings-share/exports/summary-ticket",
    async (route) => {
      await route.fulfill({
        status: 200,
        headers: {
          "Content-Type":
            "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
          "Content-Disposition": 'attachment; filename="metrics.xlsx"',
        },
        body: "PK",
      });
    },
  );

  await page.goto(
    "http://127.0.0.1:4173/s/display-settings-share#dataset=metrics",
  );
  await expect(page.locator(".table-frame table")).toBeVisible();

  const exportButton = page
    .locator(".query-bar .toolbar-menu")
    .filter({ hasText: /^导出$/ })
    .locator(".filter-toggle");
  const settingsButton = page
    .locator(".query-bar .filter-toggle")
    .filter({ hasText: "设置" });

  const firstDownload = page.waitForEvent("download");
  await exportButton.click();
  await page
    .locator(".export-popover")
    .getByRole("button", { name: /Excel \.xlsx/ })
    .click();
  await firstDownload;
  expect(exportPayloads.at(-1)?.includeSummary).toBe(false);

  await settingsButton.click();
  const settings = page.locator(".display-settings-popover");
  const summarySwitch = settings.getByRole("switch", {
    name: "导出汇总行数据",
  });
  await summarySwitch.click();
  await expect(summarySwitch).toHaveAttribute("aria-checked", "true");
  await settings.getByRole("radio", { name: "亿", exact: true }).click();
  await expect(settingsButton).toContainText("2");

  const secondDownload = page.waitForEvent("download");
  await exportButton.click();
  await page
    .locator(".export-popover")
    .getByRole("button", { name: /Excel \.xlsx/ })
    .click();
  await secondDownload;
  expect(exportPayloads.at(-1)?.includeSummary).toBe(true);
  expect(exportPayloads.at(-1)?.summaryUnit).toBe("yi");

  await exportButton.click();
  await page
    .locator(".export-popover")
    .getByRole("button", { name: /快速打印/ })
    .click();
  const printSummary = page.locator(
    ".share-print-table tbody.share-print-summary",
  );
  await expect(printSummary).toHaveCount(1);
  await expect(printSummary).toContainText("汇总 · 非空 2");
  const printAmountSummary = printSummary.locator("td").nth(1);
  await expect(printAmountSummary).toHaveText("合计（亿） 1.23");
  await expect(printAmountSummary).not.toContainText("非空");
  const printRateSummary = printSummary.locator("td").nth(2);
  await expect(printRateSummary).toHaveText("均值 100.25");
  await expect(printRateSummary).not.toContainText("非空");

  await settingsButton.click();
  await page
    .locator(".display-settings-popover")
    .getByRole("switch", { name: "导出汇总行数据" })
    .click();
  await exportButton.click();
  await page
    .locator(".export-popover")
    .getByRole("button", { name: /快速打印/ })
    .click();
  await expect(printSummary).toHaveCount(0);
});

test("parameter query result table reuses display settings", async ({
  page,
}) => {
  await page.addInitScript(() => {
    window.print = () => undefined;
  });
  await installDisplaySettingsShareMock(page);
  await page.goto(
    "http://127.0.0.1:4173/s/display-settings-share#query=metrics-query",
  );
  await page.getByRole("button", { name: "执行查询" }).click();
  const shell = page.locator(".shared-query-table-shell");
  await expect(shell).toBeVisible();

  await shell
    .locator(".query-bar .filter-toggle")
    .filter({ hasText: "设置" })
    .click();
  const settings = shell.locator(".display-settings-popover");
  await settings.getByRole("radio", { name: "万", exact: true }).click();
  const amountSummary = shell
    .locator("tfoot tr.summary-row td")
    .nth(1);
  await expect(amountSummary).toContainText("合计（万）");
  await expect(amountSummary).toContainText("12,340.68");

  const negativeCell = shell
    .locator("tbody tr")
    .filter({ hasText: "负数项目" })
    .locator("td")
    .nth(1);
  await expect(negativeCell).toHaveClass(/warning-negative/);
  await settings
    .getByRole("switch", { name: "负数颜色显示" })
    .click();
  await expect(negativeCell).not.toHaveClass(/warning-negative/);

  const summarySwitch = settings.getByRole("switch", {
    name: "导出汇总行数据",
  });
  await expect(summarySwitch).toHaveAttribute("aria-checked", "false");
  await summarySwitch.click();
  await expect(summarySwitch).toHaveAttribute("aria-checked", "true");

  const exportButton = shell
    .locator(".toolbar-menu")
    .last()
    .locator(".filter-toggle");
  await exportButton.click();
  await shell
    .locator(".export-popover")
    .getByRole("button", { name: /快速打印/ })
    .click();
  const printSummary = page.locator(
    ".share-print-table tbody.share-print-summary",
  );
  await expect(printSummary).toContainText("汇总 · 非空 2");
  const printAmountSummary = printSummary.locator("td").nth(1);
  await expect(printAmountSummary).toHaveText("合计（万） 12,340.68");
  await expect(printAmountSummary).not.toContainText("非空");
  await expect(printSummary.locator("td").nth(2)).toHaveText("均值 100.25");
});

test("share table column menu supports invert and clear all", async ({
  page,
}) => {
  await installDisplaySettingsShareMock(page);
  await page.goto(
    "http://127.0.0.1:4173/s/display-settings-share#dataset=metrics",
  );
  const table = page.locator(".table-frame table");
  await expect(table).toBeVisible();

  const columnButton = page
    .locator(".query-bar .filter-toggle")
    .filter({ hasText: "选择列" });
  await columnButton.click();
  const popover = page.locator(".column-popover");
  await expect(popover).toBeVisible();
  const checkboxes = popover.getByRole("checkbox");
  await expect(checkboxes).toHaveCount(3);
  for (const checkbox of await checkboxes.all()) {
    await expect(checkbox).toBeChecked();
  }

  await popover.getByRole("button", { name: "反选", exact: true }).click();
  for (const checkbox of await checkboxes.all()) {
    await expect(checkbox).not.toBeChecked();
  }
  await expect(
    table.getByText("请先在“选择列”中勾选要显示的列"),
  ).toBeVisible();

  await popover.getByRole("button", { name: "反选", exact: true }).click();
  for (const checkbox of await checkboxes.all()) {
    await expect(checkbox).toBeChecked();
  }
  await expect(table.locator("thead th")).toHaveCount(3);

  await popover
    .getByRole("button", { name: "取消全选", exact: true })
    .click();
  for (const checkbox of await checkboxes.all()) {
    await expect(checkbox).not.toBeChecked();
  }
  await expect(
    table.getByText("请先在“选择列”中勾选要显示的列"),
  ).toBeVisible();

  await popover
    .getByRole("button", { name: "显示全部列", exact: true })
    .click();
  await expect(table.locator("thead th")).toHaveCount(3);
});

test("dataset tab switches preserve column, freeze and display selections", async ({
  page,
}) => {
  await installTabStateShareMock(page);
  await page.goto(
    "http://127.0.0.1:4173/s/tab-state-share#dataset=metrics",
  );
  const stage = page.locator(".data-stage");
  const table = stage.locator(".table-frame table");
  await expect(table).toBeVisible();
  await expect(table.locator("thead th")).toHaveCount(3);

  const columnsButton = stage
    .locator(".query-bar .filter-toggle")
    .filter({ hasText: "选择列" });
  await columnsButton.click();
  await stage
    .locator(".column-popover label")
    .filter({ hasText: "完成率" })
    .locator("input")
    .uncheck();
  await columnsButton.click();

  const freezeButton = stage
    .locator(".query-bar .filter-toggle")
    .filter({ hasText: "冻结列" });
  await freezeButton.click();
  await stage
    .locator(".freeze-popover .freeze-option")
    .filter({ hasText: "项目" })
    .click();
  await freezeButton.click();

  const settingsButton = stage
    .locator(".query-bar .filter-toggle")
    .filter({ hasText: "设置" });
  await settingsButton.click();
  const settings = stage.locator(".display-settings-popover");
  await settings.getByRole("radio", { name: "亿", exact: true }).click();
  await settings
    .getByRole("switch", { name: "负数颜色显示" })
    .click();
  await settingsButton.click();

  const searchInput = stage.locator(".search-box input");
  const searchRequest = page.waitForRequest(
    (request) =>
      request.method() === "POST" &&
      request.url().endsWith("/datasets/metrics/query") &&
      (request.postDataJSON() as { search?: string }).search === "超限",
  );
  await searchInput.fill("超限");
  await searchRequest;

  await expect(table.locator("thead th")).toHaveCount(2);
  await expect(freezeButton).toContainText("1");
  await expect(settingsButton).toContainText("2");

  await page
    .locator(".share-nav")
    .getByRole("button", { name: "订单表", exact: true })
    .click();
  await expect(stage.locator(".table-frame table")).toContainText("ORD-001");
  await expect(
    stage.locator(".table-frame table thead th"),
  ).toHaveCount(3);
  await expect(
    stage
      .locator(".query-bar .filter-toggle")
      .filter({ hasText: "冻结列" }),
  ).not.toContainText(/\d/);
  await expect(stage.locator(".search-box input")).toHaveValue("");

  await page
    .locator(".share-nav")
    .getByRole("button", { name: "指标表", exact: true })
    .click();
  await expect(stage.locator(".table-frame table")).toContainText("超限项目");
  await expect(
    stage.locator(".table-frame table thead th"),
  ).toHaveCount(2);
  await expect(
    stage
      .locator(".query-bar .filter-toggle")
      .filter({ hasText: "冻结列" }),
  ).toContainText("1");
  await expect(
    stage.locator(".query-bar .filter-toggle").filter({ hasText: "设置" }),
  ).toContainText("2");
  await expect(stage.locator(".search-box input")).toHaveValue("超限");
  await expect(stage.locator(".table-frame table tfoot")).toContainText(
    "合计（亿）",
  );
});

test("query tab switches preserve table selections and results", async ({
  page,
}) => {
  await installTabStateShareMock(page);
  await page.goto("http://127.0.0.1:4173/s/tab-state-share#query=query-a");
  const panelA = page.locator(".shared-query-panel:visible");
  await expect(panelA).toContainText("指标查询");
  await panelA.getByRole("button", { name: "执行查询" }).click();
  const shellA = panelA.locator(".shared-query-table-shell");
  await expect(shellA).toBeVisible();
  await expect(shellA.locator("table thead th")).toHaveCount(3);

  const columnsButton = shellA
    .locator(".query-bar .filter-toggle")
    .filter({ hasText: "选择列" });
  await columnsButton.click();
  await shellA
    .locator(".column-popover label")
    .filter({ hasText: "完成率" })
    .locator("input")
    .uncheck();
  await columnsButton.click();

  const freezeButton = shellA
    .locator(".query-bar .filter-toggle")
    .filter({ hasText: "冻结列" });
  await freezeButton.click();
  await shellA
    .locator(".freeze-popover .freeze-option")
    .filter({ hasText: "项目" })
    .click();
  await freezeButton.click();

  const settingsButton = shellA
    .locator(".query-bar .filter-toggle")
    .filter({ hasText: "设置" });
  await settingsButton.click();
  const settings = shellA.locator(".display-settings-popover");
  await settings.getByRole("radio", { name: "亿", exact: true }).click();
  await settings
    .getByRole("switch", { name: "负数颜色显示" })
    .click();
  await settingsButton.click();

  const searchRequest = page.waitForRequest(
    (request) =>
      request.method() === "POST" &&
      request.url().endsWith("/query-results/qrs_query_a/query") &&
      (request.postDataJSON() as { search?: string }).search === "超限",
  );
  await shellA.locator(".search-box input").fill("超限");
  await searchRequest;

  await expect(shellA.locator("table thead th")).toHaveCount(2);
  await expect(freezeButton).toContainText("1");
  await expect(settingsButton).toContainText("2");

  await page
    .locator(".share-nav")
    .getByRole("button", { name: "订单查询", exact: true })
    .click();
  const panelB = page.locator(".shared-query-panel:visible");
  await expect(panelB).toContainText("订单查询");
  await panelB.getByRole("button", { name: "执行查询" }).click();
  const shellB = panelB.locator(".shared-query-table-shell");
  await expect(shellB).toBeVisible();
  await expect(shellB.locator("table thead th")).toHaveCount(3);
  await expect(
    shellB
      .locator(".query-bar .filter-toggle")
      .filter({ hasText: "冻结列" }),
  ).not.toContainText(/\d/);
  await expect(shellB.locator(".search-box input")).toHaveValue("");

  await page
    .locator(".share-nav")
    .getByRole("button", { name: "指标查询", exact: true })
    .click();
  const returnedA = page.locator(".shared-query-panel:visible");
  const returnedShell = returnedA.locator(".shared-query-table-shell");
  await expect(returnedShell).toBeVisible();
  await expect(returnedShell.locator("table thead th")).toHaveCount(2);
  await expect(
    returnedShell
      .locator(".query-bar .filter-toggle")
      .filter({ hasText: "冻结列" }),
  ).toContainText("1");
  await expect(
    returnedShell
      .locator(".query-bar .filter-toggle")
      .filter({ hasText: "设置" }),
  ).toContainText("2");
  await expect(returnedShell.locator(".search-box input")).toHaveValue("超限");
  await expect(returnedShell.locator("table tfoot")).toContainText("合计（亿）");
});

test("parameter query column menu supports clear all and invert", async ({
  page,
}) => {
  await installDisplaySettingsShareMock(page);
  await page.goto(
    "http://127.0.0.1:4173/s/display-settings-share#query=metrics-query",
  );
  await page.getByRole("button", { name: "执行查询" }).click();
  const shell = page.locator(".shared-query-table-shell");
  await expect(shell).toBeVisible();

  await shell
    .locator(".query-bar .filter-toggle")
    .filter({ hasText: "选择列" })
    .click();
  const popover = shell.locator(".column-popover");
  await popover
    .getByRole("button", { name: "取消全选", exact: true })
    .click();
  const checkboxes = popover.getByRole("checkbox");
  await expect(checkboxes).toHaveCount(3);
  for (const checkbox of await checkboxes.all()) {
    await expect(checkbox).not.toBeChecked();
  }
  await expect(
    shell.getByText("请先在“选择列”中勾选要显示的列"),
  ).toBeVisible();

  await popover.getByRole("button", { name: "反选", exact: true }).click();
  for (const checkbox of await checkboxes.all()) {
    await expect(checkbox).toBeChecked();
  }
  await expect(shell.locator("thead th")).toHaveCount(3);
});

test("mobile parameter share export menu keeps layout aligned", async ({
  page,
}) => {
  await installShareMock(page);
  await page.goto("http://127.0.0.1:4173/s/mobile-export#query=contracts");
  await page.getByRole("button", { name: "执行查询" }).click();
  await expect(page.locator(".shared-query-table-shell")).toBeVisible();

  const before = await page.evaluate(() => ({
    innerWidth: window.innerWidth,
    scrollWidth: document.documentElement.scrollWidth,
    panelHeight: document
      .querySelector(".shared-query-panel")
      ?.getBoundingClientRect().height,
    tableHeight: document
      .querySelector(".shared-query-table-shell .table-frame")
      ?.getBoundingClientRect().height,
    visualScale: window.visualViewport?.scale,
    visualHeight: window.visualViewport?.height,
  }));
  const exportButton = page
    .locator(".shared-query-table-shell .toolbar-menu")
    .last()
    .locator(".filter-toggle");
  await exportButton.tap();
  const popover = page.locator(".shared-query-table-shell .export-popover");
  await expect(popover).toBeVisible();

  const after = await page.evaluate(() => {
    const popoverRect = document
      .querySelector(".shared-query-table-shell .export-popover")
      ?.getBoundingClientRect();
    const popoverElement = document.querySelector(
      ".shared-query-table-shell .export-popover",
    );
    return {
      innerWidth: window.innerWidth,
      scrollWidth: document.documentElement.scrollWidth,
      panelHeight: document
        .querySelector(".shared-query-panel")
        ?.getBoundingClientRect().height,
      tableHeight: document
        .querySelector(".shared-query-table-shell .table-frame")
        ?.getBoundingClientRect().height,
      popoverLeft: popoverRect?.left,
      popoverRight: popoverRect?.right,
      popoverBottom: popoverRect?.bottom,
      popoverPosition: popoverElement
        ? getComputedStyle(popoverElement).position
        : "",
      visualScale: window.visualViewport?.scale,
      visualHeight: window.visualViewport?.height,
    };
  });
  expect(after.innerWidth).toBe(before.innerWidth);
  expect(after.scrollWidth).toBeLessThanOrEqual(after.innerWidth);
  expect(after.panelHeight).toBeCloseTo(before.panelHeight ?? 0, 1);
  expect(after.tableHeight).toBeCloseTo(before.tableHeight ?? 0, 1);
  expect(after.popoverLeft ?? -1).toBeGreaterThanOrEqual(0);
  expect(after.popoverRight ?? after.innerWidth + 1).toBeLessThanOrEqual(
    after.innerWidth,
  );
  expect(after.popoverBottom ?? 853).toBeLessThanOrEqual(852);
  expect(after.popoverPosition).toBe("fixed");
  expect(after.visualScale).toBe(before.visualScale ?? 1);
  expect(after.visualHeight).toBeCloseTo(before.visualHeight ?? 852, 1);

  await popover.getByRole("button", { name: "A3", exact: true }).tap();
  await popover.getByRole("button", { name: "纵向", exact: true }).tap();
  const downloadPromise = page.waitForEvent("download");
  await popover.getByRole("button", { name: /PDF/ }).tap();
  await expect(exportButton).toContainText("生成 PDF…");
  const whileExporting = await page.evaluate(() => ({
    innerWidth: window.innerWidth,
    scrollWidth: document.documentElement.scrollWidth,
    tableHeight: document
      .querySelector(".shared-query-table-shell .table-frame")
      ?.getBoundingClientRect().height,
    visualScale: window.visualViewport?.scale,
    visualHeight: window.visualViewport?.height,
  }));
  expect(whileExporting.scrollWidth).toBeLessThanOrEqual(
    whileExporting.innerWidth,
  );
  expect(whileExporting.tableHeight).toBeCloseTo(
    before.tableHeight ?? 0,
    1,
  );
  expect(whileExporting.visualScale).toBe(before.visualScale ?? 1);
  expect(whileExporting.visualHeight).toBeCloseTo(
    before.visualHeight ?? 852,
    1,
  );
  const download = await downloadPromise;
  expect(download.suggestedFilename()).toBe("合同分类查询.pdf");

  const pageSize = page.locator(".query-bar .page-size-control select");
  await pageSize.selectOption("200");
  const afterPageSize = await page.evaluate(() => ({
    innerWidth: window.innerWidth,
    scrollWidth: document.documentElement.scrollWidth,
    tableHeight: document
      .querySelector(".shared-query-table-shell .table-frame")
      ?.getBoundingClientRect().height,
    visualScale: window.visualViewport?.scale,
    visualHeight: window.visualViewport?.height,
  }));
  expect(afterPageSize.scrollWidth).toBeLessThanOrEqual(
    afterPageSize.innerWidth,
  );
  expect(afterPageSize.tableHeight).toBeCloseTo(
    before.tableHeight ?? 0,
    1,
  );
  expect(afterPageSize.visualScale).toBe(before.visualScale ?? 1);
  expect(afterPageSize.visualHeight).toBeCloseTo(
    before.visualHeight ?? 852,
    1,
  );

  await page.evaluate(() => {
    window.print = () => {
      (window as Window & { __sharePrinted?: boolean }).__sharePrinted = true;
    };
  });
  await exportButton.tap();
  await page
    .locator(".shared-query-table-shell .export-popover")
    .getByRole("button", { name: "快速打印" })
    .tap();
  const printState = await page.evaluate(() => ({
    called: (window as Window & { __sharePrinted?: boolean }).__sharePrinted,
    rule: document.getElementById("share-print-page-rule")?.textContent ?? "",
  }));
  expect(printState.called).toBe(true);
  expect(printState.rule).toContain("size: A3 portrait");
});

test("column header filter sends the condition to the server query", async ({
  page,
}) => {
  await installShareMock(page);
  const filterRequests: Array<{
    page?: number;
    filters?: Array<{
      column: string;
      operator: string;
      value: string;
      connector?: string;
    }>;
  }> = [];
  page.on("request", (request) => {
    if (
      request.method() === "POST" &&
      request.url().endsWith(
        "/query-results/qrs_mobile_contracts/query",
      )
    ) {
      filterRequests.push(request.postDataJSON());
    }
  });
  await page.goto(
    "http://127.0.0.1:4173/s/mobile-export#query=contracts",
  );
  await page.getByRole("button", { name: "执行查询" }).click();
  await expect(page.locator(".shared-query-table-shell")).toBeVisible();

  await page
    .getByRole("button", { name: "筛选列「合同状态」" })
    .click();
  const popover = page.locator(".column-filter-popover");
  await expect(popover).toBeVisible();
  await expect(popover).toContainText("筛选 · 合同状态");
  const compactMetrics = await popover.evaluate((element) => {
    const title = element.querySelector(".column-filter-head strong");
    const input = element.querySelector(".column-filter-row input");
    const header = element.querySelector(".column-filter-head");
    return {
      titleFont: title ? getComputedStyle(title).fontSize : "",
      inputFont: input ? getComputedStyle(input).fontSize : "",
      headerHeight: header?.getBoundingClientRect().height,
    };
  });
  expect(compactMetrics.titleFont).toBe("12px");
  expect(compactMetrics.inputFont).toBe("11px");
  expect(compactMetrics.headerHeight ?? 999).toBeLessThanOrEqual(36);
  const bounds = await popover.boundingBox();
  expect(bounds?.x ?? -1).toBeGreaterThanOrEqual(0);
  expect(
    (bounds?.x ?? 0) + (bounds?.width ?? 9999),
  ).toBeLessThanOrEqual(393);

  await popover.getByLabel("筛选方式").selectOption("not_contains");
  await popover.getByPlaceholder("输入筛选值").fill("正常推进");
  await popover.getByRole("button", { name: /添加条件/ }).click();
  const secondRow = popover.locator(".column-filter-row").nth(1);
  await secondRow
    .getByLabel("与上一条件的关系")
    .selectOption("or");
  await secondRow.getByPlaceholder("输入筛选值").fill("已回款");
  await popover.getByRole("button", { name: "确定" }).click();
  await expect.poll(() => filterRequests.length).toBeGreaterThanOrEqual(1);
  expect(filterRequests.at(-1)?.filters).toEqual([
    {
      column: "合同状态",
      operator: "not_contains",
      value: "正常推进",
      connector: "and",
    },
    {
      column: "合同状态",
      operator: "contains",
      value: "已回款",
      connector: "or",
    },
  ]);
  await expect(
    page.locator(".column-filter-trigger.active"),
  ).toContainText("2");
});

test("mobile share without a report does not probe or download one", async ({
  page,
}) => {
  const reportRequests: string[] = [];
  const downloads: string[] = [];
  page.on("request", (request) => {
    if (new URL(request.url()).pathname.endsWith("/report/")) {
      reportRequests.push(request.url());
    }
  });
  page.on("download", (download) => {
    downloads.push(download.suggestedFilename());
  });

  await installShareMock(page);
  await page.goto(
    "http://127.0.0.1:4173/s/mobile-export#query=contracts",
  );
  await expect(
    page.getByRole("button", { name: "执行查询" }),
  ).toBeVisible();
  await page.waitForTimeout(200);

  expect(reportRequests).toEqual([]);
  expect(downloads).toEqual([]);
});

test("shared page explains a host interruption and reconnects automatically", async ({
  page,
}) => {
  let hostOnline = false;
  await page.route("**/s/reconnect-demo", async (route) => {
    await route.fulfill({
      path: resolve(process.cwd(), "share.html"),
      contentType: "text/html; charset=utf-8",
    });
  });
  await page.route("**/api/v1/shares/reconnect-demo/meta", async (route) => {
    if (!hostOnline) {
      await route.abort("connectionrefused");
      return;
    }
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        name: "休眠恢复测试",
        reportFile: "",
        dataUpdatedAt: "",
        datasets: [],
        queries: [],
      }),
    });
  });

  await page.goto("http://127.0.0.1:4173/s/reconnect-demo");
  await expect(page.locator(".share-connection-banner")).toContainText(
    "分享连接暂时中断",
  );
  await expect(page.locator(".share-connection-banner")).toContainText(
    "每 5 秒自动重试",
  );

  hostOnline = true;
  await expect(page.locator(".share-connection-banner")).toHaveCount(0, {
    timeout: 8_000,
  });
  await expect(
    page.getByRole("heading", { name: "休眠恢复测试" }),
  ).toBeVisible();
});

test.describe("desktop parameter share toolbar", () => {
  test.use({
    viewport: { width: 1440, height: 900 },
    hasTouch: false,
    isMobile: false,
  });

  test("mouse clicks do not collapse the table or toolbar", async ({ page }) => {
    await installShareMock(page);
    await page.goto("http://127.0.0.1:4173/s/mobile-export#query=contracts");
    await page.getByRole("button", { name: "执行查询" }).click();
    await expect(page.locator(".shared-query-table-shell")).toBeVisible();

    const dragState = await page.evaluate(() =>
      [
        ".share-shell",
        ".shared-query-table-shell .query-bar",
        ".shared-query-table-shell .toolbar-menu:last-of-type > .filter-toggle",
        ".query-bar .page-size-control select",
      ].map((selector) => {
        const element = document.querySelector(selector);
        return element
          ? getComputedStyle(element).getPropertyValue("--wails-draggable").trim()
          : "";
      }),
    );
    expect(dragState).toEqual(["no-drag", "no-drag", "no-drag", "no-drag"]);

    const before = await page.evaluate(() => ({
      innerWidth: window.innerWidth,
      scrollWidth: document.documentElement.scrollWidth,
      panelHeight: document
        .querySelector(".shared-query-panel")
        ?.getBoundingClientRect().height,
      tableHeight: document
        .querySelector(".shared-query-table-shell .table-frame")
        ?.getBoundingClientRect().height,
    }));
    const exportButton = page
      .locator(".shared-query-table-shell .toolbar-menu")
      .last()
      .locator(".filter-toggle");
    await exportButton.click();
    const popover = page.locator(".shared-query-table-shell .export-popover");
    await expect(popover).toBeVisible();
    const afterExport = await page.evaluate(() => {
      const rect = document
        .querySelector(".shared-query-table-shell .export-popover")
        ?.getBoundingClientRect();
      return {
        scrollWidth: document.documentElement.scrollWidth,
        panelHeight: document
          .querySelector(".shared-query-panel")
          ?.getBoundingClientRect().height,
        panelClientHeight: document.querySelector(".shared-query-panel")
          ?.clientHeight,
        panelScrollHeight: document.querySelector(".shared-query-panel")
          ?.scrollHeight,
        panelWidth: document
          .querySelector(".shared-query-panel")
          ?.getBoundingClientRect().width,
        panelOverflow: document.querySelector(".shared-query-panel")
          ? getComputedStyle(
              document.querySelector(".shared-query-panel") as Element,
            ).overflow
          : "",
        toolbarWrap: document.querySelector(".shared-query-table-shell .query-bar")
          ? getComputedStyle(
              document.querySelector(
                ".shared-query-table-shell .query-bar",
              ) as Element,
            ).flexWrap
          : "",
        tableHeight: document
          .querySelector(".shared-query-table-shell .table-frame")
          ?.getBoundingClientRect().height,
        popoverLeft: rect?.left,
        popoverRight: rect?.right,
      };
    });
    expect(afterExport.scrollWidth).toBeLessThanOrEqual(before.innerWidth);
    expect(afterExport.panelHeight).toBeCloseTo(before.panelHeight ?? 0, 1);
    expect(afterExport.tableHeight).toBeCloseTo(before.tableHeight ?? 0, 1);
    expect(afterExport.popoverLeft ?? -1).toBeGreaterThanOrEqual(0);
    expect(afterExport.popoverRight ?? 1441).toBeLessThanOrEqual(
      before.innerWidth,
    );
    expect(afterExport.panelOverflow).toBe("visible");
    expect(afterExport.toolbarWrap).toBe("nowrap");

    await exportButton.click();
    const pageSize = page.locator(".query-bar .page-size-control select");
    await pageSize.click();
    await pageSize.selectOption("200");
    await expect(pageSize).toHaveValue("200");
    const afterPageSize = await page.evaluate(() => ({
      scrollWidth: document.documentElement.scrollWidth,
      panelHeight: document
        .querySelector(".shared-query-panel")
        ?.getBoundingClientRect().height,
      tableHeight: document
        .querySelector(".shared-query-table-shell .table-frame")
        ?.getBoundingClientRect().height,
    }));
    expect(afterPageSize.scrollWidth).toBeLessThanOrEqual(before.innerWidth);
    expect(afterPageSize.panelHeight).toBeCloseTo(before.panelHeight ?? 0, 1);
    expect(afterPageSize.tableHeight).toBeCloseTo(before.tableHeight ?? 0, 1);
  });

  test("narrow desktop export menu stays inside the viewport", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 800, height: 900 });
    await installShareMock(page);
    await page.goto("http://127.0.0.1:4173/s/mobile-export#query=contracts");
    await page.getByRole("button", { name: "执行查询" }).click();
    await expect(page.locator(".shared-query-table-shell")).toBeVisible();

    await page
      .locator(".shared-query-table-shell .toolbar-menu")
      .last()
      .locator(".filter-toggle")
      .click();
    const popover = page.locator(".shared-query-table-shell .export-popover");
    await expect(popover).toBeVisible();
    const bounds = await page.evaluate(() => {
      const rect = document
        .querySelector(".shared-query-table-shell .export-popover")
        ?.getBoundingClientRect();
      return {
        innerWidth: window.innerWidth,
        scrollWidth: document.documentElement.scrollWidth,
        left: rect?.left,
        right: rect?.right,
      };
    });
    expect(bounds.scrollWidth).toBeLessThanOrEqual(bounds.innerWidth);
    expect(bounds.left ?? -1).toBeGreaterThanOrEqual(0);
    expect(bounds.right ?? bounds.innerWidth + 1).toBeLessThanOrEqual(
      bounds.innerWidth,
    );
  });

  test("quick print keeps the PDF header colors", async ({ page }) => {
    await page.addInitScript(() => {
      window.print = () => undefined;
    });
    await installShareMock(page);
    await page.goto("http://127.0.0.1:4173/s/mobile-export#query=contracts");
    await page.getByRole("button", { name: "执行查询" }).click();
    await expect(page.locator(".shared-query-table-shell")).toBeVisible();

    await page.emulateMedia({ media: "print" });
    await page
      .locator(".shared-query-table-shell .toolbar-menu")
      .last()
      .locator(".filter-toggle")
      .click();
    await page.getByRole("button", { name: /快速打印/ }).click();

    const headerStyle = await page
      .locator(".share-print-table th")
      .first()
      .evaluate((element) => {
        const style = getComputedStyle(element);
        return {
          color: style.color,
          backgroundColor: style.backgroundColor,
          printColorAdjust: style.getPropertyValue("print-color-adjust"),
          webkitPrintColorAdjust: style.getPropertyValue(
            "-webkit-print-color-adjust",
          ),
        };
      });
    expect(headerStyle).toEqual({
      color: "rgb(255, 255, 255)",
      backgroundColor: "rgb(8, 127, 117)",
      printColorAdjust: "exact",
      webkitPrintColorAdjust: "exact",
    });
  });
});
