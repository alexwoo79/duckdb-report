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
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          queryId: "contracts",
          columns: [
            "合同编号",
            "业务类型",
            "项目名称",
            "签订日期",
            "合同金额",
            "合同状态",
          ],
          rows: Array.from({ length: 12 }, (_, index) => [
            `CRCCRE-JT-JTZB-G-2023-${String(index + 1).padStart(4, "0")}`,
            "研究业务",
            "重点城市更新项目",
            "2023-09-07",
            123456.78,
            "正常推进",
          ]),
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
});
