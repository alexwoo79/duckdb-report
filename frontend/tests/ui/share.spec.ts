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
    filters?: Array<{ column: string; operator: string; value: string }>;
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

  await popover.getByPlaceholder("输入筛选值").fill("正常推进");
  await popover.getByRole("button", { name: "确定" }).click();
  await expect.poll(() => filterRequests.length).toBeGreaterThanOrEqual(1);
  expect(filterRequests.at(-1)?.filters).toEqual([
    { column: "合同状态", operator: "contains", value: "正常推进" },
  ]);
  await expect(
    page.locator(".column-filter-trigger.active"),
  ).toContainText("1");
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
