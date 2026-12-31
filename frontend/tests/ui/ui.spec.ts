import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { openApp } from "./backend-fixture";

async function openPrimaryView(page: Page, name: string): Promise<void> {
  await page
    .locator(".activity-rail")
    .getByRole("button", { name, exact: true })
    .click();
  await expect(page.locator(".main-workspace")).toBeVisible();
}

test.describe("workspace visual system", () => {
  test("workflow page is hidden from frontend navigation", async ({ page }) => {
    await openApp(page);
    await expect(
      page
        .locator(".activity-rail")
        .getByRole("button", { name: "工作流", exact: true }),
    ).toHaveCount(0);
    await expect(page.locator(".workflow-title-input")).toHaveCount(0);
    await expect(page.locator(".workflow-canvas")).toHaveCount(0);
  });

  test("asset explorer prioritizes the database tree and inspector owns the workflow", async ({
    page,
  }) => {
    await openApp(page);

    await expect(page.locator(".sidebar .analysis-flow-section")).toHaveCount(0);
    await expect(page.locator(".inspector .workflow-shortcut")).toHaveCount(5);
    await expect(
      page.locator(".inspector").getByText("导入数据 / 连接数据库"),
    ).toHaveCount(0);

    const tree = page.locator(".database-tree");
    const treeBox = await tree.boundingBox();
    expect(treeBox).not.toBeNull();
    expect(treeBox!.height).toBeGreaterThan(300);
    await expect(page.locator(".table-row")).toHaveCount(4);

    await page.getByRole("button", { name: "全部收起", exact: true }).click();
    await expect(page.locator(".table-row")).toHaveCount(0);
    await page.getByRole("button", { name: "展开当前数据库", exact: true }).click();
    await expect(page.locator(".table-row")).toHaveCount(4);

    await expect(page.locator(".source-disclosure")).not.toHaveAttribute("open");
    await page.locator(".source-disclosure summary").click();
    await expect(
      page.getByRole("button", { name: "移除数据源 orders", exact: true }),
    ).toBeVisible();

    await page
      .locator(".inspector .workflow-shortcut")
      .filter({ hasText: "生成报告" })
      .click();
    await expect(page.getByRole("heading", { name: "报告生成" })).toBeVisible();
  });

  test("inspector opens as a drawer at narrow desktop widths", async ({ page }) => {
    await page.setViewportSize({ width: 1000, height: 800 });
    await openApp(page);

    await expect(page.locator(".inspector")).toHaveCount(0);
    await page
      .locator(".titlebar")
      .getByRole("button", { name: "展开右侧检查器", exact: true })
      .click();
    await expect(page.locator(".inspector")).toBeVisible();
    await expect(page.locator(".inspector-scrim")).toBeVisible();

    await page
      .locator(".inspector .workflow-shortcut")
      .filter({ hasText: "生成报告" })
      .click();
    await expect(page.locator(".inspector")).toHaveCount(0);
    await expect(page.getByRole("heading", { name: "报告生成" })).toBeVisible();
  });

  test("workspace page headers stay compact and aligned with table data", async ({
    page,
  }) => {
    const views = [
      { nav: "数据", heading: "表数据工作台" },
      { nav: "SQL", heading: "SQL 分析" },
      { nav: "报告", heading: "报告生成" },
      { nav: "查询", heading: "参数化查询" },
      { nav: "分享", heading: "局域网分享" },
    ];
    const measureHeaders = async () => {
      const results: Array<{
        nav: string;
        headHeight: number;
        sameRow: boolean;
        horizontalOverflow: boolean;
      }> = [];
      for (const view of views) {
        await openPrimaryView(page, view.nav);
        await expect(
          page.getByRole("heading", { name: view.heading }),
        ).toBeVisible();
        const metrics = await page
          .locator(".main-workspace .view-panel")
          .evaluate((panel) => {
            const head = panel.querySelector<HTMLElement>(".page-head");
            const title = head?.querySelector<HTMLElement>("div:first-child");
            const actions = head?.querySelector<HTMLElement>(".page-actions");
            const headRect = head?.getBoundingClientRect();
            const titleRect = title?.getBoundingClientRect();
            const actionsRect = actions?.getBoundingClientRect();
            return {
              headHeight: headRect?.height ?? 999,
              sameRow:
                titleRect && actionsRect
                  ? Math.abs(titleRect.top - actionsRect.top) < 32
                  : false,
              horizontalOverflow: panel.scrollWidth > panel.clientWidth + 1,
            };
          });
        results.push({ nav: view.nav, ...metrics });
      }
      return results;
    };

    await openApp(page);
    for (const metrics of await measureHeaders()) {
      expect(
        metrics.sameRow,
        `${metrics.nav} header actions should align with the title`,
      ).toBe(true);
      expect(metrics.headHeight, `${metrics.nav} header height`).toBeLessThan(
        60,
      );
    }

    await page.setViewportSize({ width: 1200, height: 800 });
    const narrow = await measureHeaders();
    const dataHeight =
      narrow.find((metrics) => metrics.nav === "数据")?.headHeight ?? 0;
    expect(dataHeight).toBeGreaterThan(0);
    for (const metrics of narrow) {
      expect(metrics.headHeight, `${metrics.nav} header height`).toBeLessThanOrEqual(
        dataHeight + 4,
      );
      expect(metrics.horizontalOverflow, `${metrics.nav} header overflow`).toBe(
        false,
      );
    }
  });

  test("SQL tabs keep separate documents and update results only when run", async ({
    page,
  }) => {
    await openApp(page);
    await page.evaluate(() => {
      const holder = window as Window & { __sqlRunCount?: number };
      const app = (
        window as unknown as {
          go: {
            main: {
              App: {
                RunSQL: (
                  query: string,
                  limit: number,
                  basePath: string,
                ) => Promise<unknown>;
              };
            };
          };
        }
      ).go.main.App;
      holder.__sqlRunCount = 0;
      app.RunSQL = async (query: string) => {
        holder.__sqlRunCount = (holder.__sqlRunCount ?? 0) + 1;
        const second = query.includes("SECOND_TAB");
        await new Promise((resolve) =>
          window.setTimeout(resolve, second ? 80 : 1200),
        );
        const value = second ? "second" : "first";
        return {
          columns: [`${value}_result`],
          rows: [[value]],
          rowCount: 1,
          truncated: false,
          elapsedMs: 4,
          executedSql: query,
          rowsAffected: 0,
        };
      };
    });

    const tabs = page.locator(".sql-tab-item");
    const resultCard = page.locator(".sql-result-card");
    const sqlEditor = page.locator(".sql-code-mirror .cm-content");
    const runButton = page.getByRole("button", { name: "运行", exact: true });
    const setSQL = async (value: string) => {
      await sqlEditor.click();
      await page.keyboard.press("Meta+A");
      await page.keyboard.insertText(value);
      await page.waitForTimeout(220);
    };

    await expect(tabs).toHaveCount(1);
    await expect(page.locator(".sql-workbench-frame .sql-tab-bar")).toBeVisible();
    await expect(page.locator(".sql-workbench-frame .sql-editor-card")).toBeVisible();
    await expect(page.locator(".sql-workbench-frame .sql-result-card")).toBeVisible();
    const frameBox = await page.locator(".sql-workbench-frame").boundingBox();
    const firstTabBox = await tabs.first().boundingBox();
    expect(frameBox).not.toBeNull();
    expect(firstTabBox).not.toBeNull();
    expect(firstTabBox!.x - frameBox!.x).toBeLessThanOrEqual(1);
    expect(firstTabBox!.y - frameBox!.y).toBeLessThanOrEqual(1);
    await expect(page.locator(".sql-editor-card .editor-topline")).toHaveCount(0);
    await expect(resultCard.locator(".sql-output-tabs")).not.toContainText(
      "03_pivot.sql",
    );
    await expect(resultCard).toContainText("当前标签尚未运行查询");
    await setSQL("SELECT 'FIRST_TAB' AS source;");
    await runButton.click();
    await expect(tabs.first().locator(".sql-tab-status.running")).toBeVisible();

    await page
      .getByLabel("打开 SQL 文件")
      .selectOption("sql/01_join.sql");
    await expect(tabs).toHaveCount(2);
    await expect(tabs.nth(1)).toHaveClass(/active/);
    await expect(resultCard).toContainText("当前标签尚未运行查询");
    expect(
      await page.evaluate(
        () => (window as Window & { __sqlRunCount?: number }).__sqlRunCount,
      ),
    ).toBe(1);

    await setSQL("SELECT 'SECOND_TAB' AS source;");
    await expect(runButton).toBeEnabled();
    await runButton.click();
    await expect(resultCard).toContainText("second_result");
    await expect(resultCard).toContainText("second");

    await tabs.nth(1).focus();
    await page.keyboard.press("ArrowLeft");
    await expect(tabs.first()).toHaveClass(/active/);
    await page.keyboard.press("ArrowRight");
    await expect(tabs.nth(1)).toHaveClass(/active/);

    await tabs.first().click();
    await expect(resultCard).toContainText("first_result");
    await expect(resultCard).toContainText("first");
    expect(
      await page.evaluate(
        () => (window as Window & { __sqlRunCount?: number }).__sqlRunCount,
      ),
    ).toBe(2);

    await setSQL("SELECT 'FIRST_TAB_CHANGED' AS source;");
    await expect(resultCard.locator(".sql-result-notice")).toContainText(
      "SQL 已修改，运行后更新",
    );
    await tabs.nth(1).click();
    await expect(resultCard).toContainText("second_result");
    await tabs.first().click();
    await expect(resultCard).toContainText("first_result");
    await expect(resultCard.locator(".sql-result-notice")).toBeVisible();
    expect(
      await page.evaluate(
        () => (window as Window & { __sqlRunCount?: number }).__sqlRunCount,
      ),
    ).toBe(2);

    await runButton.click();
    await expect(resultCard.locator(".sql-result-notice")).toHaveCount(0);
    expect(
      await page.evaluate(
        () => (window as Window & { __sqlRunCount?: number }).__sqlRunCount,
      ),
    ).toBe(3);

    const tabBar = page.locator(".sql-tab-bar");
    const tabBarBox = await tabBar.boundingBox();
    expect(tabBarBox).not.toBeNull();
    await tabBar.dblclick({
      position: { x: tabBarBox!.width - 12, y: 16 },
    });
    await expect(tabs).toHaveCount(3);
    await expect(tabs.nth(2)).toHaveClass(/active/);
    await expect(tabs.nth(2)).toContainText("临时查询 1");
    await expect(resultCard).toContainText("当前标签尚未运行查询");
    expect(
      await page.evaluate(
        () => (window as Window & { __sqlRunCount?: number }).__sqlRunCount,
      ),
    ).toBe(3);

    await page.locator(".sql-editor-collapse").click();
    await expect(page.locator(".sql-editor-card")).toHaveCount(0);
    await page.getByRole("button", { name: "展开 SQL 编辑器" }).click();
    await expect(page.locator(".sql-workbench-frame .sql-editor-card")).toBeVisible();
  });

  test("SQL history records runs and restores SQL into a new tab", async ({
    page,
  }) => {
    await openApp(page);
    await page.evaluate(() => {
      const holder = window as Window & { __historyRunCount?: number };
      const app = (
        window as unknown as {
          go: {
            main: {
              App: {
                RunSQL: (
                  query: string,
                  limit: number,
                  basePath: string,
                ) => Promise<unknown>;
              };
            };
          };
        }
      ).go.main.App;
      holder.__historyRunCount = 0;
      app.RunSQL = async (query: string) => {
        holder.__historyRunCount = (holder.__historyRunCount ?? 0) + 1;
        if (query.includes("BROKEN_SQL")) {
          throw new Error("syntax error near BROKEN_SQL");
        }
        return {
          columns: ["answer"],
          rows: [[42]],
          rowCount: 1,
          truncated: false,
          elapsedMs: 3,
          executedSql: query,
          rowsAffected: 0,
        };
      };
    });

    const sqlEditor = page.locator(".sql-code-mirror .cm-content");
    const runButton = page.getByRole("button", { name: "运行", exact: true });
    const setSQL = async (value: string) => {
      await sqlEditor.click();
      await page.keyboard.press("Meta+A");
      await page.keyboard.insertText(value);
      await page.waitForTimeout(220);
    };

    await setSQL("select 42 as answer;");
    await runButton.click();
    await expect(page.locator(".sql-result-card")).toContainText("42");

    await setSQL("SELECT BROKEN_SQL;");
    await runButton.click();
    await expect(page.locator(".toast.error")).toContainText("BROKEN_SQL");

    await page.locator("#sql-history-tab").click();
    const historyItems = page.locator(".sql-history-item");
    await expect(historyItems).toHaveCount(2);
    await expect(historyItems.nth(0)).toHaveClass(/failed/);
    await expect(historyItems.nth(0)).toContainText("执行失败");
    await expect(historyItems.nth(0)).toContainText("BROKEN_SQL");
    await expect(historyItems.nth(1)).toContainText("select 42 as answer;");
    await expect(historyItems.nth(1)).toHaveAttribute("title", /1 行/);
    expect(
      await historyItems
        .first()
        .evaluate((element) => getComputedStyle(element).borderBottomWidth),
    ).toBe("2px");
    await expect(page.locator(".sql-history-preview")).toContainText(
      "syntax error near BROKEN_SQL",
    );
    await historyItems.nth(1).hover();
    await expect(page.locator(".sql-history-preview-code")).toContainText(
      "SELECT 42 AS answer;",
    );
    expect(
      await page.locator(".sql-history-preview-code .cm-content span").count(),
    ).toBeGreaterThan(0);

    const storedCount = await page.evaluate(() => {
      const value = localStorage.getItem(
        "duckdb-report-sql-history:/Users/alex/Analytics/月度销售分析",
      );
      return value ? JSON.parse(value).length : 0;
    });
    expect(storedCount).toBe(2);

    await page.getByLabel("筛选 SQL 历史记录").fill("BROKEN");
    await expect(historyItems).toHaveCount(1);
    await expect(historyItems.first()).toContainText("BROKEN_SQL");
    await page.getByLabel("筛选 SQL 历史记录").fill("");
    await expect(historyItems).toHaveCount(2);

    await historyItems.nth(1).click();
    await expect(page.locator(".sql-tab-item")).toHaveCount(2);
    await expect(page.locator(".sql-tab-item.active")).toContainText("历史查询");
    await expect(sqlEditor).toContainText("select 42 as answer;");
    await expect(page.locator(".sql-result-card")).toContainText(
      "当前标签尚未运行查询",
    );
    expect(
      await page.evaluate(
        () => (window as Window & { __historyRunCount?: number }).__historyRunCount,
      ),
    ).toBe(2);

    await page.locator("#sql-history-tab").click();
    page.once("dialog", (dialog) => dialog.accept());
    await page.getByRole("button", { name: "清空历史", exact: true }).click();
    await expect(page.locator(".sql-history-empty")).toContainText(
      "还没有执行记录",
    );
  });

  test("SQL workspace keeps its desktop layout in dark mode", async ({ page }) => {
    await openApp(page);
    await expect(page.getByRole("heading", { name: "SQL 分析" })).toBeVisible();
    await expect(page.locator(".sql-editor-shell .cm-editor")).toBeVisible();
    await expect(page).toHaveScreenshot("sql-dark.png", {
      animations: "disabled",
      caret: "hide",
    });
  });

  test("deep sea theme preserves focus in the SQL workspace", async ({
    page,
  }) => {
    await openApp(page, { theme: "abyss" });
    await expect(page.getByRole("heading", { name: "SQL 分析" })).toBeVisible();
    await expect(page).toHaveScreenshot("sql-abyss.png", {
      animations: "disabled",
      caret: "hide",
    });
  });

  test("report workspace remains legible in light mode", async ({ page }) => {
    await openApp(page, { theme: "light" });
    await openPrimaryView(page, "报告");
    await expect(page.getByRole("heading", { name: "报告生成" })).toBeVisible();
    await expect(page).toHaveScreenshot("report-light.png", {
      animations: "disabled",
      caret: "hide",
    });
  });

  test("QMD editor status stays pinned to the bottom while typing", async ({
    page,
  }) => {
    await openApp(page, { theme: "light" });
    await openPrimaryView(page, "报告");

    const editor = page.locator(".report-editor");
    const status = page.locator(".qmd-editor-status");
    await expect(status).toBeVisible();
    const editorBox = await editor.boundingBox();
    const statusBox = await status.boundingBox();
    expect(editorBox).not.toBeNull();
    expect(statusBox).not.toBeNull();
    expect(
      Math.abs(
        statusBox!.y + statusBox!.height - (editorBox!.y + editorBox!.height),
      ),
    ).toBeLessThanOrEqual(2);

    await page.locator(".qmd-code-mirror .cm-content").click();
    await page.keyboard.press("Enter");
    const afterStatus = await status.boundingBox();
    expect(afterStatus).not.toBeNull();
    expect(Math.abs(afterStatus!.y - statusBox!.y)).toBeLessThanOrEqual(1);
  });

  test("settings page keeps clear hierarchy and spacing", async ({ page }) => {
    await openApp(page, { theme: "light" });
    await openPrimaryView(page, "设置");
    await expect(page.getByRole("heading", { name: "设置", exact: true })).toBeVisible();
    await expect(page.locator(".version-build-badge")).toHaveCount(2);
    await expect(page.locator(".version-build-badge").first()).toHaveText(
      "build a1b2c3d-dirty",
    );
    const columns = page.locator(".settings-layout > .settings-column");
    await expect(columns).toHaveCount(2);
    const leftColumn = await columns.nth(0).boundingBox();
    const rightColumn = await columns.nth(1).boundingBox();
    expect(leftColumn).not.toBeNull();
    expect(rightColumn).not.toBeNull();
    expect(Math.abs(leftColumn!.width - rightColumn!.width)).toBeLessThanOrEqual(
      2,
    );
    expect(Math.abs(leftColumn!.y - rightColumn!.y)).toBeLessThanOrEqual(1);
    expect(rightColumn!.x).toBeGreaterThan(
      leftColumn!.x + leftColumn!.width,
    );
    await expect(page).toHaveScreenshot("settings-light.png", {
      animations: "disabled",
    });

    await page.setViewportSize({ width: 1100, height: 900 });
    const stackedLeft = await columns.nth(0).boundingBox();
    const stackedRight = await columns.nth(1).boundingBox();
    expect(stackedLeft).not.toBeNull();
    expect(stackedRight).not.toBeNull();
    expect(stackedRight!.y).toBeGreaterThanOrEqual(
      stackedLeft!.y + stackedLeft!.height - 1,
    );
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth > window.innerWidth,
      ),
    ).toBe(false);
  });

  test("data editor exposes a calm, scan-friendly table workspace", async ({
    page,
  }) => {
    await openApp(page);
    await openPrimaryView(page, "数据");
    await expect(page.getByRole("heading", { name: "表数据工作台" })).toBeVisible();
    await expect(page.locator(".data-toolbar strong")).toHaveText("8 行 · 4 列");
    await expect(page.locator(".data-panel .result-search")).toBeVisible();
    await page.locator(".data-panel .result-search input").fill("10,482");
    await expect(page.locator(".data-panel .result-meta")).toContainText(
      "筛选 1 / 8 行",
    );
    await expect(page.locator(".data-panel .result-table tbody tr")).toHaveCount(1);
    await page.locator(".data-panel .result-search input").fill("");
    await expect(page.locator(".data-panel .result-table tbody tr")).toHaveCount(8);
    await expect(page.getByText("10,482", { exact: true })).toBeVisible();
    await expect(page).toHaveScreenshot("data-dark.png", {
      animations: "disabled",
    });
  });

  test("property DDL preview expands when run logs are collapsed", async ({
    page,
  }) => {
    await openApp(page, { theme: "light" });
    await openPrimaryView(page, "数据");
    await page.getByRole("tab", { name: "Properties" }).click();

    const shell = page.locator(".table-editor-shell");
    const preview = page.locator(".ddl-preview-frame .sql-preview");
    const editor = preview.locator(".cm-editor");
    await expect(preview).toBeVisible();
    await expect(editor).toBeVisible();

    const readHeights = async () => ({
      shell: (await shell.boundingBox())?.height ?? 0,
      preview: (await preview.boundingBox())?.height ?? 0,
      editor: (await editor.boundingBox())?.height ?? 0,
    });

    const expanded = await readHeights();
    await expect.poll(() => readHeights()).toEqual(expanded);
    expect(expanded.preview).toBeGreaterThan(220);
    expect(expanded.editor).toBeGreaterThan(220);
    expect(
      Math.abs(expanded.editor - expanded.preview),
    ).toBeLessThanOrEqual(2);

    await page.locator('.activity-rail button[title="运行日志"]').click();
    const drawer = page.locator(".log-drawer");
    await expect(drawer).toBeVisible();
    await expect
      .poll(async () => (await readHeights()).shell)
      .toBeLessThan(expanded.shell - 100);
    const withLogs = await readHeights();

    await drawer.getByRole("button", { name: "收起", exact: true }).click();
    await expect(drawer).toHaveCount(0);
    await expect
      .poll(async () => (await readHeights()).shell)
      .toBeCloseTo(expanded.shell, 0);
    const restored = await readHeights();
    expect(restored.preview).toBeCloseTo(expanded.preview, 0);
    expect(
      Math.abs(restored.editor - expanded.editor),
    ).toBeLessThanOrEqual(2);
    expect(withLogs.preview).toBeLessThan(expanded.preview);
  });

  test("properties overview and DDL can be resized from the divider", async ({
    page,
  }) => {
    await openApp(page, { theme: "light" });
    await openPrimaryView(page, "数据");
    await page.getByRole("tab", { name: "Properties" }).click();

    const overview = page.locator(".properties-overview");
    const preview = page.locator(".ddl-preview-frame .sql-preview");
    const splitter = page.getByRole("separator", {
      name: "调整字段结构与表定义区域高度",
    });
    await expect(splitter).toBeVisible();
    const beforeOverview = await overview.boundingBox();
    const beforePreview = await preview.boundingBox();
    const handle = await splitter.boundingBox();
    expect(beforeOverview).not.toBeNull();
    expect(beforePreview).not.toBeNull();
    expect(handle).not.toBeNull();

    await page.mouse.move(
      handle!.x + handle!.width / 2,
      handle!.y + handle!.height / 2,
    );
    await page.mouse.down();
    await page.mouse.move(
      handle!.x + handle!.width / 2,
      handle!.y + handle!.height / 2 - 44,
      { steps: 4 },
    );
    await page.mouse.up();
    const afterOverview = await overview.boundingBox();
    const afterPreview = await preview.boundingBox();
    expect(afterOverview).not.toBeNull();
    expect(afterPreview).not.toBeNull();
    expect(afterOverview!.height).toBeLessThan(beforeOverview!.height - 35);
    expect(afterPreview!.height).toBeGreaterThan(beforePreview!.height + 35);

    await splitter.focus();
    await page.keyboard.press("ArrowDown");
    const afterKeyboardOverview = await overview.boundingBox();
    const afterKeyboardPreview = await preview.boundingBox();
    expect(afterKeyboardOverview).not.toBeNull();
    expect(afterKeyboardPreview).not.toBeNull();
    expect(afterKeyboardOverview!.height).toBeGreaterThan(
      afterOverview!.height + 15,
    );
    expect(afterKeyboardPreview!.height).toBeLessThan(
      afterPreview!.height - 15,
    );
  });

  test("structure editor follows a grouped three-step workflow", async ({
    page,
  }) => {
    await openApp(page, { theme: "light" });
    await openPrimaryView(page, "数据");
    await page.getByRole("tab", { name: "Structure" }).click();

    await expect(
      page.getByRole("heading", { name: "编辑表结构" }),
    ).toBeVisible();
    await expect(page.locator(".structure-step")).toHaveCount(2);
    await expect(
      page.locator(".structure-operation-field select optgroup"),
    ).toHaveCount(3);
    const columns = await page
      .locator(".structure-workbench")
      .evaluate((element) =>
        getComputedStyle(element).gridTemplateColumns.split(" ").length,
      );
    expect(columns).toBe(2);

    const operation = page.locator(".structure-operation-field select");
    await operation.selectOption("alter_column_type");
    const typeInput = page.getByPlaceholder(
      "VARCHAR / BIGINT / DECIMAL(18,2)",
    );
    await expect(typeInput).toHaveValue("BIGINT");

    await page
      .locator(".structure-form .form-field select")
      .selectOption("order_date");
    await expect(typeInput).toHaveValue("DATE");

    await operation.selectOption("drop_column");
    await expect(page.getByText("破坏性操作", { exact: true })).toBeVisible();
    await expect(
      operation.locator('option[value="add_primary_key"]'),
    ).toHaveAttribute("disabled", "");
  });

  test("row editor stays compact and resets confirmation after edits", async ({
    page,
  }) => {
    await openApp(page, { theme: "light" });
    await openPrimaryView(page, "数据");
    await page.getByRole("button", { name: "更新此行" }).first().click();

    const card = page.locator(".table-write-card");
    await expect(card).toBeVisible();
    await expect(page.locator(".write-mode-switch")).toBeVisible();
    const fieldGrid = page.locator(".write-fields");
    const columnCount = await fieldGrid.evaluate(
      (element) =>
        getComputedStyle(element).gridTemplateColumns.split(" ").length,
    );
    expect(columnCount).toBeGreaterThanOrEqual(2);

    await page.locator(".write-include input").first().check();
    await page.getByRole("button", { name: "检查并更新" }).click();
    await expect(page.locator(".write-confirm")).toBeVisible();
    await expect(
      page.getByRole("button", { name: "确认执行更新" }),
    ).toBeVisible();

    await page
      .locator('.write-field-control.update-control input:not([type="checkbox"])')
      .first()
      .fill("999");
    await expect(page.locator(".write-confirm")).toHaveCount(0);
    await expect(
      page.getByRole("button", { name: "检查并更新" }),
    ).toBeVisible();
  });

  test("ER diagram presents a navigable table graph", async ({ page }) => {
    await openApp(page, { erDiagram: true });
    await openPrimaryView(page, "数据");
    await page.getByRole("tab", { name: "Diagram" }).click();

    await expect(page.locator(".er-table-node")).toHaveCount(4);
    await expect(page.locator(".er-edge-path")).toHaveCount(3);
    await expect(page.locator(".er-edge-flow")).toHaveCount(3);
    await expect(page.locator(".er-edge-cardinality")).toHaveCount(3);
    expect(
      await page
        .locator(".er-node-head")
        .first()
        .evaluate((element) => getComputedStyle(element).height),
    ).toBe("36px");
    const surfaceStyle = await page.locator(".er-table-node").first().evaluate(
      (element) => {
        const style = getComputedStyle(element);
        return {
          background: style.backgroundColor,
          color: style.color,
        };
      },
    );
    expect(surfaceStyle.background).toBe("rgb(26, 36, 51)");
    expect(surfaceStyle.color).toBe("rgb(231, 238, 248)");
    await expect(page.locator(".er-group-box")).toHaveCount(0);
    const edgeColors = await page
      .locator(".er-edge-path")
      .evaluateAll((elements) => [
        ...new Set(
          elements.map(
            (element) => getComputedStyle(element).stroke,
          ),
        ),
      ]);
    expect(edgeColors.length).toBeGreaterThan(1);
    await expect(
      page.locator(".er-edge-label").filter({ hasText: "customer_id" }),
    ).toContainText("N:1");
    await expect(page.locator(".er-table-node.selected")).toHaveCount(1);

    await page.getByRole("button", { name: "自动排布" }).click();
    const customersNode = page
      .locator(".er-table-node")
      .filter({ hasText: "customers" });
    const beforeDrag = await customersNode.boundingBox();
    if (!beforeDrag) {
      throw new Error("ER diagram node not visible");
    }
    await page.mouse.move(
      beforeDrag.x + beforeDrag.width / 2,
      beforeDrag.y + 22,
    );
    await page.mouse.down();
    await page.mouse.move(
      beforeDrag.x + beforeDrag.width / 2 + 34,
      beforeDrag.y + 52,
      { steps: 6 },
    );
    await page.mouse.up();
    const afterDrag = await customersNode.boundingBox();
    if (!afterDrag) {
      throw new Error("ER diagram node missing after drag");
    }
    expect(Math.abs(afterDrag.x - beforeDrag.x)).toBeGreaterThan(4);
    expect(Math.abs(afterDrag.y - beforeDrag.y)).toBeGreaterThan(4);

    await page.getByRole("button", { name: "适应画布" }).click();
    await page.locator(".er-table-node.selected").click();
    await expect(page.locator(".er-focus-chip")).toContainText("orders");

    await page.getByLabel("查找表名或字段").fill("customers");
    await page.keyboard.press("Enter");
    await expect(page.locator(".er-focus-chip")).toContainText(
      "customers",
    );

    const zoomValue = page.locator(".er-zoom-value");
    const initialZoom = await zoomValue.textContent();
    await page.getByRole("button", { name: "放大" }).click();
    await expect(zoomValue).not.toHaveText(initialZoom ?? "");

    await expect(page.locator(".er-canvas")).toBeVisible();
  });

  test("field relations expand from the selected table to the full database", async ({
    page,
  }) => {
    await openApp(page, { erDiagram: true });
    await openPrimaryView(page, "数据");
    await page.getByRole("tab", { name: "Diagram" }).click();

    const currentScope = page.getByRole("tab", {
      name: "当前表",
      exact: true,
    });
    const allScope = page.getByRole("tab", {
      name: "全库",
      exact: true,
    });
    await expect(currentScope).toHaveAttribute("aria-selected", "true");
    await expect(page.locator(".er-table-node")).toHaveCount(4);
    await expect(page.locator(".er-edge-path")).toHaveCount(3);

    await allScope.click();
    await expect(allScope).toHaveAttribute("aria-selected", "true");
    await expect(
      page.getByRole("heading", { name: "全库字段关系" }),
    ).toBeVisible();
    await expect(page.locator(".er-table-node")).toHaveCount(4);
    await expect(page.locator(".er-edge-path")).toHaveCount(4);
    await expect(page.locator(".er-table-node.selected")).toHaveCount(1);

    await currentScope.click();
    await expect(currentScope).toHaveAttribute("aria-selected", "true");
    await expect(page.locator(".er-edge-path")).toHaveCount(3);
    await expect(
      page.getByRole("heading", { name: "orders 字段关系" }),
    ).toBeVisible();
  });

  test("ER diagram lets users tune and reset an edge bend", async ({
    page,
  }) => {
    await openApp(page, { erDiagram: true });
    await openPrimaryView(page, "数据");
    await page.getByRole("tab", { name: "Diagram" }).click();
    await page.getByRole("button", { name: "自动排布" }).click();

    const label = page
      .locator(".er-edge-label.is-adjustable:not(.is-vertical)")
      .first();
    await expect(label).toBeVisible();
    const edgeId = await label.getAttribute("data-edge-id");
    expect(edgeId).toBeTruthy();
    const edgeIndex = await page
      .locator(".er-edge-label")
      .evaluateAll(
        (elements, targetId) =>
          elements.findIndex(
            (element) => element.getAttribute("data-edge-id") === targetId,
          ),
        edgeId,
      );
    const edgePath = page
      .locator(".er-edge-group")
      .nth(edgeIndex)
      .locator(".er-edge-path");
    const beforePath = await edgePath.getAttribute("d");
    const beforeBox = await label.boundingBox();
    if (!beforeBox) {
      throw new Error("Adjustable edge label is not visible");
    }

    await page.mouse.move(
      beforeBox.x + beforeBox.width / 2,
      beforeBox.y + beforeBox.height / 2,
    );
    await page.mouse.down();
    await page.mouse.move(
      beforeBox.x + beforeBox.width / 2 + 64,
      beforeBox.y + beforeBox.height / 2,
      { steps: 6 },
    );
    await page.mouse.up();

    await expect(page.locator(".er-layout-note")).toContainText(
      "折线位置已调整",
    );
    expect(await edgePath.getAttribute("d")).not.toBe(beforePath);
    await expect(
      page.getByRole("button", { name: "恢复自动连线" }),
    ).toBeVisible();

    await page
      .getByRole("button", { name: "暂存布局", exact: true })
      .click();
    const storedChannel = await page.evaluate((targetEdgeId) => {
      const key = Object.keys(localStorage).find((item) =>
        item.startsWith("duckdb-report:er-layout:v1:"),
      );
      if (!key) return null;
      const snapshot = JSON.parse(localStorage.getItem(key) ?? "null") as {
        edgeRoutes?: Record<string, { channel: number }>;
      };
      return snapshot.edgeRoutes?.[targetEdgeId]?.channel ?? null;
    }, edgeId);
    expect(storedChannel).not.toBeNull();

    await page
      .getByRole("button", { name: "恢复自动连线", exact: true })
      .click();
    await expect(page.locator(".er-layout-note")).toContainText(
      "已恢复全部自动折线",
    );
    expect(await edgePath.getAttribute("d")).toBe(beforePath);
    await expect(
      page.getByRole("button", { name: "恢复自动连线" }),
    ).toHaveCount(0);
  });

  test("workflow view aligns nodes inside each layer", async ({ page }) => {
    await openApp(page, { erDiagram: true });
    await openPrimaryView(page, "数据");
    await page.getByRole("tab", { name: "Diagram" }).click();
    await page.getByRole("tab", { name: "整体流程", exact: true }).click();
    await page.getByRole("button", { name: "自动排布" }).click();

    const snapToggle = page.getByRole("button", { name: "层内吸附" });
    await expect(snapToggle).toHaveAttribute("aria-pressed", "true");
    await snapToggle.click();
    await expect(snapToggle).toHaveAttribute("aria-pressed", "false");

    const productsNode = page
      .locator(".er-table-node")
      .filter({ hasText: "products" });
    const customersNode = page
      .locator(".er-table-node")
      .filter({ hasText: "customers" });
    const productBox = await productsNode.boundingBox();
    if (!productBox) throw new Error("products node is not visible");
    await page.mouse.move(
      productBox.x + productBox.width / 2,
      productBox.y + 22,
    );
    await page.mouse.down();
    await page.mouse.move(
      productBox.x + productBox.width / 2 + 68,
      productBox.y + 22,
      { steps: 6 },
    );
    await page.mouse.up();

    const readLeft = (locator: typeof productsNode) =>
      locator.evaluate((element) =>
        Number.parseFloat((element as HTMLElement).style.left),
      );
    expect(await readLeft(productsNode)).not.toBeCloseTo(
      await readLeft(customersNode),
      1,
    );

    await page.getByRole("button", { name: "层内对齐" }).click();
    await expect(page.locator(".er-layout-note")).toContainText(
      "各层内节点已对齐",
    );
    expect(await readLeft(productsNode)).toBeCloseTo(
      await readLeft(customersNode),
      3,
    );
  });

  test("Diagram editor expands to the viewport and exits with Escape", async ({
    page,
  }) => {
    await openApp(page, { erDiagram: true });
    await openPrimaryView(page, "数据");
    await page.getByRole("tab", { name: "Diagram" }).click();

    const shell = page.locator(".er-shell");
    const canvas = page.locator(".er-canvas");
    const originalShell = await shell.boundingBox();
    const originalCanvas = await canvas.boundingBox();
    if (!originalShell || !originalCanvas) {
      throw new Error("Diagram canvas is not visible");
    }

    await page.getByRole("button", { name: "全屏编辑" }).click();
    await expect(
      page.getByRole("button", { name: "退出全屏" }),
    ).toBeVisible();
    await expect(shell).toHaveClass(/is-fullscreen/);
    const viewport = page.viewportSize();
    if (!viewport) throw new Error("Missing viewport size");
    await expect.poll(async () => (await shell.boundingBox())?.width).toBe(
      viewport.width,
    );
    const expandedCanvas = await canvas.boundingBox();
    expect(expandedCanvas?.width ?? 0).toBeGreaterThan(
      originalCanvas.width + 100,
    );

    await page.keyboard.press("Escape");
    await expect(
      page.getByRole("button", { name: "全屏编辑" }),
    ).toBeVisible();
    await expect(shell).not.toHaveClass(/is-fullscreen/);
    await expect
      .poll(async () => (await shell.boundingBox())?.width)
      .toBeLessThan(viewport.width);
  });

  test("ER diagram keeps moved nodes and restores a staged canvas", async ({
    page,
  }) => {
    await openApp(page, { erDiagram: true });
    await openPrimaryView(page, "数据");
    await page.getByRole("tab", { name: "Diagram" }).click();

    const customersNode = page
      .locator(".er-table-node")
      .filter({ hasText: "customers" });
    await expect(customersNode).toBeVisible();

    const readPosition = () =>
      customersNode.evaluate((element) => ({
        x: Number.parseFloat((element as HTMLElement).style.left),
        y: Number.parseFloat((element as HTMLElement).style.top),
      }));

    const beforeDrag = await customersNode.boundingBox();
    if (!beforeDrag) {
      throw new Error("ER diagram node not visible");
    }
    await page.mouse.move(
      beforeDrag.x + beforeDrag.width / 2,
      beforeDrag.y + 22,
    );
    await page.mouse.down();
    await page.mouse.move(
      beforeDrag.x + beforeDrag.width / 2 + 42,
      beforeDrag.y + 54,
      { steps: 6 },
    );
    await page.mouse.up();

    const movedPosition = await readPosition();
    expect(movedPosition.x).toBeGreaterThan(0);
    expect(movedPosition.y).toBeGreaterThan(0);

    await page
      .getByRole("button", { name: "全部字段", exact: true })
      .click();
    await expect(
      page.getByRole("button", { name: "精简字段", exact: true }),
    ).toHaveAttribute("aria-pressed", "true");
    expect(await readPosition()).toEqual(movedPosition);

    await page
      .getByRole("button", { name: "精简字段", exact: true })
      .click();
    await expect(
      page.getByRole("button", { name: "全部字段", exact: true }),
    ).toHaveAttribute("aria-pressed", "false");
    expect(await readPosition()).toEqual(movedPosition);

    await page.getByRole("button", { name: "放大" }).click();
    const stagedZoom = await page.locator(".er-zoom-value").textContent();
    await page
      .getByRole("button", { name: "暂存布局", exact: true })
      .click();
    await expect(page.locator(".er-layout-note")).toContainText(
      "布局已暂存",
    );

    const storedLayout = await page.evaluate(() => {
      const key = Object.keys(localStorage).find((item) =>
        item.startsWith("duckdb-report:er-layout:v1:"),
      );
      if (!key) return null;
      return {
        key,
        snapshot: JSON.parse(localStorage.getItem(key) ?? "null") as {
          version: number;
          zoom: number;
          panX: number;
          panY: number;
          showAllFields: boolean;
          expandedNodeKeys: string[];
          nodePositions: Record<string, { x: number; y: number }>;
        },
      };
    });
    expect(storedLayout).not.toBeNull();
    expect(storedLayout?.key).toContain(
      "/Users/alex/Analytics/月度销售分析",
    );
    expect(storedLayout?.snapshot.version).toBe(1);
    const customerPosition = Object.entries(
      storedLayout?.snapshot.nodePositions ?? {},
    ).find(([key]) => key.endsWith("\u0000customers"))?.[1];
    expect(customerPosition?.x).toBeCloseTo(movedPosition.x, 3);
    expect(customerPosition?.y).toBeCloseTo(movedPosition.y, 3);
    expect(Array.isArray(storedLayout?.snapshot.expandedNodeKeys)).toBe(
      true,
    );
    expect(storedLayout?.snapshot.showAllFields).toBe(false);

    await page
      .getByRole("button", { name: "自动排布", exact: true })
      .click();
    await expect.poll(async () => readPosition()).not.toEqual(movedPosition);

    await page
      .getByRole("button", { name: "恢复暂存", exact: true })
      .click();
    await expect(page.locator(".er-layout-note")).toContainText(
      "已恢复暂存布局",
    );
    await expect.poll(async () => readPosition()).toEqual(movedPosition);
    await expect(page.locator(".er-zoom-value")).toHaveText(
      stagedZoom ?? "",
    );

    await page
      .getByRole("button", { name: "自动排布", exact: true })
      .click();
    await expect.poll(async () => readPosition()).not.toEqual(movedPosition);

    await page.getByRole("tab", { name: "Data", exact: true }).click();
    await page.getByRole("tab", { name: "Diagram", exact: true }).click();
    await expect(page.locator(".er-layout-note")).toContainText(
      "已恢复暂存布局",
    );
    await expect.poll(async () => readPosition()).toEqual(movedPosition);
    await expect(page.locator(".er-zoom-value")).toHaveText(
      stagedZoom ?? "",
    );
  });

  test("ER diagram separates field relations from the workflow view", async ({
    page,
  }) => {
    await openApp(page, { erDiagram: true });
    await openPrimaryView(page, "数据");
    await page.getByRole("tab", { name: "Diagram" }).click();

    await expect(
      page.getByRole("tab", { name: "字段关系", exact: true }),
    ).toHaveAttribute("aria-selected", "true");
    await expect(page.locator(".er-edge-path")).toHaveCount(3);
    await expect(page.locator(".er-node-columns").first()).toBeVisible();
    await expect(
      page.locator(".er-edge-label").filter({ hasText: "product_id" }),
    ).toHaveCount(1);
    await expect(
      page.locator(".er-edge-label").filter({ hasText: "月度汇总" }),
    ).toHaveCount(0);
    await expect(
      page.locator(".er-edge-label").filter({ hasText: "清洗批次" }),
    ).toHaveCount(0);

    await page
      .getByRole("tab", { name: "整体流程", exact: true })
      .click();
    await expect(
      page.getByRole("heading", { name: "整体流程与层次" }),
    ).toBeVisible();
    await expect(page.locator(".er-edge-path")).toHaveCount(5);
    await expect(page.locator(".er-node-columns")).toHaveCount(0);
    await expect(page.locator(".er-node-empty")).toHaveCount(0);
    await expect(
      page.locator(".er-edge-label").filter({ hasText: "清洗批次" }),
    ).toBeVisible();
    await expect(
      page.locator(".er-edge-label").filter({ hasText: "月度汇总" }),
    ).toBeVisible();
    await expect(page.locator(".er-group-box")).toHaveCount(4);
    expect(
      await page
        .locator(".er-node-head")
        .first()
        .evaluate((element) => getComputedStyle(element).height),
    ).toBe("46px");
    const groupBorder = await page
      .locator(".er-group-box")
      .first()
      .evaluate((element) => getComputedStyle(element).borderTopStyle);
    expect(groupBorder).toBe("dashed");

    await page.getByRole("button", { name: "自动排布" }).click();
    const basicGroup = page
      .locator(".er-group-box")
      .filter({ hasText: "基础表" });
    const collectionGroup = page
      .locator(".er-group-box")
      .filter({ hasText: "采集层" });
    const basicBox = await basicGroup.boundingBox();
    const collectionBox = await collectionGroup.boundingBox();
    const customersNode = page
      .locator(".er-table-node")
      .filter({ hasText: "customers" });
    const beforeGroupDrag = await customersNode.boundingBox();
    if (!basicBox || !collectionBox || !beforeGroupDrag) {
      throw new Error("Workflow groups or nodes are not visible");
    }
    const groupsSeparated =
      basicBox.x + basicBox.width <= collectionBox.x - 4 ||
      collectionBox.x + collectionBox.width <= basicBox.x - 4 ||
      basicBox.y + basicBox.height <= collectionBox.y - 4 ||
      collectionBox.y + collectionBox.height <= basicBox.y - 4;
    expect(groupsSeparated).toBe(true);

    await page.mouse.move(
      basicBox.x + basicBox.width - 24,
      basicBox.y + 16,
    );
    await page.mouse.down();
    await page.mouse.move(
      basicBox.x + basicBox.width + 18,
      basicBox.y + 50,
      { steps: 6 },
    );
    await page.mouse.up();
    const afterGroupDrag = await customersNode.boundingBox();
    if (!afterGroupDrag) {
      throw new Error("Workflow node missing after group drag");
    }
    expect(
      Math.abs(afterGroupDrag.x - beforeGroupDrag.x),
    ).toBeGreaterThan(4);
    expect(
      Math.abs(afterGroupDrag.y - beforeGroupDrag.y),
    ).toBeGreaterThan(4);

    await page.locator(".er-export-menu > button").click();
    await page
      .getByRole("menuitem", { name: /SVG 矢量图/ })
      .click();
    await expect(page.locator(".er-export-note")).toContainText(
      "er-diagram-workflow.svg",
    );
    const workflowExport = await page.evaluate(() => {
      const value = (
        window as Window & {
          __lastERDiagramExport?: {
            filename: string;
            content: string;
          };
        }
      ).__lastERDiagramExport;
      if (!value) return null;
      const binary = atob(value.content);
      const bytes = Uint8Array.from(binary, (character) =>
        character.charCodeAt(0),
      );
      return new TextDecoder().decode(bytes);
    });
    expect(workflowExport).toContain("Data Workflow");
    expect(workflowExport).toContain("清洗批次");
    expect(workflowExport).toContain("er-export-group-");
    expect(workflowExport).not.toContain("customer_id");

    await page
      .getByRole("tab", { name: "字段关系", exact: true })
      .click();
    await expect(page.locator(".er-edge-path")).toHaveCount(3);
    await expect(page.locator(".er-node-columns").first()).toBeVisible();
    await expect(page.locator(".er-group-box")).toHaveCount(0);
  });

  test("field view ignores ER_DIAGRAM when no physical foreign keys exist", async ({
    page,
  }) => {
    await openApp(page, {
      erDiagram: true,
      physicalFKs: false,
    });
    await openPrimaryView(page, "数据");
    await page.getByRole("tab", { name: "Diagram" }).click();

    await expect(page.locator(".er-edge-path")).toHaveCount(0);
    await expect(
      page.getByText("没有检测到物理外键", { exact: true }),
    ).toBeVisible();
    await expect(
      page.getByText(/逻辑加载、映射与汇总关系请在整体流程中查看/),
    ).toBeVisible();

    await page
      .getByRole("tab", { name: "整体流程", exact: true })
      .click();
    await expect(page.locator(".er-edge-path")).toHaveCount(5);
  });

  test("workflow view explains when ER_DIAGRAM is missing", async ({
    page,
  }) => {
    await openApp(page, {
      erDiagram: true,
      erDiagramManifest: false,
    });
    await openPrimaryView(page, "数据");
    await page.getByRole("tab", { name: "Diagram" }).click();
    await page
      .getByRole("tab", { name: "整体流程", exact: true })
      .click();

    await expect(
      page.getByText("尚未构造 ER_DIAGRAM", { exact: true }),
    ).toBeVisible();
    await expect(page.locator(".er-edge-path")).toHaveCount(0);
  });

  test("ER diagram keeps a light paper surface in light theme", async ({
    page,
  }) => {
    await openApp(page, { theme: "light", erDiagram: true });
    await openPrimaryView(page, "数据");
    await page.getByRole("tab", { name: "Diagram" }).click();

    const surface = await page.locator(".er-table-node").first().evaluate(
      (element) => {
        const style = getComputedStyle(element);
        return {
          background: style.backgroundColor,
          color: style.color,
        };
      },
    );
    expect(surface.background).toBe("rgb(255, 255, 255)");
    expect(surface.color).toBe("rgb(30, 41, 59)");
  });

  test("ER diagram animates directed relationship flow", async ({ page }) => {
    await page.emulateMedia({ reducedMotion: "no-preference" });
    await openApp(page, { erDiagram: true });
    await openPrimaryView(page, "数据");
    await page.getByRole("tab", { name: "Diagram" }).click();

    const flow = page.locator(".er-edge-flow").first();
    await expect(flow).toBeVisible();
    const animation = await flow.evaluate((element) => {
      const style = getComputedStyle(element);
      return {
        name: style.animationName,
        iterationCount: style.animationIterationCount,
        dasharray: style.strokeDasharray,
      };
    });
    expect(animation.name).toContain("er-data-flow");
    expect(animation.iterationCount).toBe("infinite");
    expect(animation.dasharray).not.toBe("none");
  });

  test("ER diagram routes self relations outside the table node", async ({
    page,
  }) => {
    await openApp(page, { erDiagram: true, selfRelation: true });
    await openPrimaryView(page, "数据");
    await page.getByRole("tab", { name: "Diagram" }).click();

    await expect(page.locator(".er-edge-path")).toHaveCount(2);
    const selfLabel = page
      .locator(".er-edge-label")
      .filter({ hasText: "referred_by_id" });
    await expect(selfLabel).toContainText("N:0..1");

    const geometry = await page.evaluate(() => {
      const edgeGroup =
        document.querySelectorAll(".er-edge-group")[1];
      const path = edgeGroup?.querySelector(
        ".er-edge-path",
      ) as SVGPathElement | null;
      const customers = Array.from(
        document.querySelectorAll<HTMLElement>(".er-table-node"),
      ).find((node) => node.textContent?.includes("customers"));
      if (!path || !customers) return null;
      const nodeRight =
        Number.parseFloat(customers.style.left) +
        Number.parseFloat(customers.style.width);
      const length = path.getTotalLength();
      let minX = Number.POSITIVE_INFINITY;
      for (let step = 0; step <= 40; step += 1) {
        const point = path.getPointAtLength(
          (length * step) / 40,
        );
        minX = Math.min(minX, point.x);
      }
      return { minX, nodeRight };
    });
    expect(geometry).not.toBeNull();
    expect(geometry!.minX).toBeGreaterThanOrEqual(
      geometry!.nodeRight - 0.5,
    );
  });

  test("ER diagram exports SVG and hi-res PNG", async ({ page }) => {
    await openApp(page, { erDiagram: true });
    await openPrimaryView(page, "数据");
    await page.getByRole("tab", { name: "Diagram" }).click();
    await expect(page.locator(".er-canvas")).toBeVisible();
    await expect(page.locator(".er-table-node")).toHaveCount(4);
    const nodeBounds = await page
      .locator(".er-table-node")
      .evaluateAll((elements) =>
        elements.map((element) => {
          const node = element as HTMLElement;
          const left = Number.parseFloat(node.style.left);
          const top = Number.parseFloat(node.style.top);
          const width = Number.parseFloat(node.style.width);
          const height = Number.parseFloat(node.style.height);
          return {
            left,
            top,
            right: left + width,
            bottom: top + height,
          };
        }),
      );

    await page.locator(".er-export-menu > button").click();
    await page
      .getByRole("menuitem", { name: /SVG 矢量图/ })
      .click();
    await expect(page.locator(".er-export-note")).toContainText(
      "exports/er-diagram-orders.svg",
    );
    const svgExport = await page.evaluate(() => {
      const value = (
        window as Window & {
          __lastERDiagramExport?: {
            filename: string;
            content: string;
          };
        }
      ).__lastERDiagramExport;
      if (!value) return null;
      const binary = atob(value.content);
      const bytes = Uint8Array.from(binary, (character) =>
        character.charCodeAt(0),
      );
      return {
        filename: value.filename,
        text: new TextDecoder().decode(bytes),
      };
    });
    expect(svgExport?.filename).toBe("er-diagram-orders.svg");
    expect(svgExport?.text).toContain("<svg");
    expect(svgExport?.text).toContain("customers");
    expect(svgExport?.text).toContain("orders");
    expect(svgExport?.text).not.toContain("er-export-group-");
    const svgRoot = svgExport?.text.match(
      /<svg xmlns="[^"]+" width="(\d+)" height="(\d+)" viewBox="([^"]+)"/,
    );
    expect(svgRoot).not.toBeNull();
    const [viewMinX, viewMinY, viewWidth, viewHeight] = svgRoot![3]
      .split(" ")
      .map(Number);
    expect(viewMinX).toBeLessThanOrEqual(
      Math.min(...nodeBounds.map((node) => node.left)),
    );
    expect(viewMinY).toBeLessThanOrEqual(
      Math.min(...nodeBounds.map((node) => node.top)),
    );
    expect(viewMinX + viewWidth).toBeGreaterThanOrEqual(
      Math.max(...nodeBounds.map((node) => node.right)),
    );
    expect(viewMinY + viewHeight).toBeGreaterThanOrEqual(
      Math.max(...nodeBounds.map((node) => node.bottom)),
    );

    await page.evaluate(() => {
      const target = window as Window & {
        __erExportTextRuns?: Array<{ text: string; font: string }>;
        __erFillTextOriginal?: CanvasRenderingContext2D["fillText"];
      };
      target.__erExportTextRuns = [];
      const original = CanvasRenderingContext2D.prototype.fillText;
      target.__erFillTextOriginal = original;
      CanvasRenderingContext2D.prototype.fillText = function (
        ...args: Parameters<CanvasRenderingContext2D["fillText"]>
      ) {
        target.__erExportTextRuns?.push({
          text: args[0],
          font: this.font,
        });
        return original.apply(this, args);
      };
    });
    await page.locator(".er-export-menu > button").click();
    await page
      .getByRole("menuitem", { name: /PNG 高清图/ })
      .click();
    await expect(page.locator(".er-export-note")).toContainText(
      "exports/er-diagram-orders.png",
    );
    const pngExport = await page.evaluate(() => {
      const value = (
        window as Window & {
          __lastERDiagramExport?: {
            filename: string;
            content: string;
          };
        }
      ).__lastERDiagramExport;
      if (!value) return null;
      const binary = atob(value.content);
      const bytes = Uint8Array.from(binary, (character) =>
        character.charCodeAt(0),
      );
      const view = new DataView(bytes.buffer);
      return {
        filename: value.filename,
        header: Array.from(bytes.slice(0, 8)),
        width: view.getUint32(16),
        height: view.getUint32(20),
      };
    });
    expect(pngExport?.filename).toBe("er-diagram-orders.png");
    expect(pngExport?.header).toEqual([137, 80, 78, 71, 13, 10, 26, 10]);
    const svgWidth = Number(svgRoot![1]);
    const svgHeight = Number(svgRoot![2]);
    const pngScale = Math.max(
      0.5,
      Math.min(2, 8192 / svgWidth, 8192 / svgHeight),
    );
    expect(pngExport?.width).toBe(Math.ceil(svgWidth * pngScale));
    expect(pngExport?.height).toBe(Math.ceil(svgHeight * pngScale));

    const exportTextRuns = await page.evaluate(() => {
      const target = window as Window & {
        __erExportTextRuns?: Array<{ text: string; font: string }>;
        __erFillTextOriginal?: CanvasRenderingContext2D["fillText"];
      };
      if (target.__erFillTextOriginal) {
        CanvasRenderingContext2D.prototype.fillText =
          target.__erFillTextOriginal;
      }
      return target.__erExportTextRuns ?? [];
    });
    const monoFamily = await page
      .locator(".er-column-name")
      .first()
      .evaluate((element) => getComputedStyle(element).fontFamily);
    const primaryFamily = monoFamily
      .split(",")[0]
      .trim()
      .replace(/^["']|["']$/g, "");
    expect(exportTextRuns.length).toBeGreaterThan(10);
    expect(
      exportTextRuns
        .filter((run) => /[A-Za-z]/.test(run.text))
        .every((run) => run.font.includes(primaryFamily)),
    ).toBe(true);
  });

  test("light ER exports share one header surface and deterministic font weights", async ({
    page,
  }) => {
    await openApp(page, { theme: "light", erDiagram: true });
    await openPrimaryView(page, "数据");
    await page.getByRole("tab", { name: "Diagram" }).click();

    await page.locator(".er-export-menu > button").click();
    await page
      .getByRole("menuitem", { name: /SVG 矢量图/ })
      .click();
    await expect(page.locator(".er-export-note")).toContainText(
      "er-diagram-orders.svg",
    );
    const svg = await page.evaluate(() => {
      const value = (
        window as Window & {
          __lastERDiagramExport?: {
            filename: string;
            content: string;
          };
        }
      ).__lastERDiagramExport;
      if (!value) return "";
      return new TextDecoder().decode(
        Uint8Array.from(atob(value.content), (character) =>
          character.charCodeAt(0),
        ),
      );
    });
    const surfaceTag = svg.match(
      /<rect data-role="node-surface"[^>]*>/,
    )?.[0];
    const headerTag = svg.match(
      /<rect data-role="node-header"[^>]*>/,
    )?.[0];
    const attribute = (tag: string | undefined, name: string) =>
      tag?.match(new RegExp(`${name}="([^"]+)"`))?.[1];
    expect(surfaceTag).toBeTruthy();
    expect(headerTag).toBeTruthy();
    expect(attribute(headerTag, "fill")).toBe(
      attribute(surfaceTag, "fill"),
    );
    expect(attribute(headerTag, "fill-opacity")).toBe("1");
    expect(svg).toContain('font-synthesis="none"');
    expect(svg).not.toContain('font-weight="500"');
    expect(svg).not.toContain('font-weight="600"');
    expect(svg).toContain('font-weight="700"');

    const svgRoot = svg.match(
      /<svg[^>]*width="(\d+)" height="(\d+)" viewBox="([^"]+)"/,
    );
    const surfaceX = Number(attribute(surfaceTag, "x"));
    const surfaceY = Number(attribute(surfaceTag, "y"));
    const surfaceWidth = Number(attribute(surfaceTag, "width"));
    const surfaceHeight = Number(attribute(surfaceTag, "height"));
    expect(svgRoot).not.toBeNull();
    const [viewMinX, viewMinY, svgWidth, svgHeight] =
      svgRoot![3].split(" ").map(Number);
    const headerPoint = {
      x: surfaceX + surfaceWidth - 18,
      y: surfaceY + 23,
    };
    const bodyPoint = {
      x: surfaceX + surfaceWidth - 18,
      y: surfaceY + surfaceHeight - 9,
    };

    await page.locator(".er-export-menu > button").click();
    await page
      .getByRole("menuitem", { name: /PNG 高清图/ })
      .click();
    await expect(page.locator(".er-export-note")).toContainText(
      "er-diagram-orders.png",
    );
    const pngPixels = await page.evaluate(
      ({ header, body, minX, minY, width, height }) => {
        const value = (
          window as Window & {
            __lastERDiagramExport?: {
              filename: string;
              content: string;
            };
          }
        ).__lastERDiagramExport;
        if (!value) return null;
        return new Promise<{
          image: [number, number, number, number];
          header: [number, number, number, number];
          body: [number, number, number, number];
        } | null>((resolve) => {
          const image = new Image();
          image.onload = () => {
            const canvas = document.createElement("canvas");
            canvas.width = image.naturalWidth;
            canvas.height = image.naturalHeight;
            const context = canvas.getContext("2d");
            if (!context) {
              resolve(null);
              return;
            }
            context.drawImage(image, 0, 0);
            const sample = (point: { x: number; y: number }) =>
              Array.from(
                context.getImageData(
                  Math.round(
                    ((point.x - minX) / width) * canvas.width,
                  ),
                  Math.round(
                    ((point.y - minY) / height) * canvas.height,
                  ),
                  1,
                  1,
                ).data,
              ) as [number, number, number, number];
            resolve({
              image: [
                image.naturalWidth,
                image.naturalHeight,
                0,
                0,
              ],
              header: sample(header),
              body: sample(body),
            });
          };
          image.onerror = () => resolve(null);
          image.src = `data:image/png;base64,${value.content}`;
        });
      },
      {
        header: headerPoint,
        body: bodyPoint,
        minX: viewMinX,
        minY: viewMinY,
        width: svgWidth,
        height: svgHeight,
      },
    );
    expect(pngPixels?.image[0]).toBeGreaterThan(0);
    expect(pngPixels?.header).toEqual(pngPixels?.body);
  });

  test("ER diagram export stays reachable at the minimum desktop width", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1120, height: 720 });
    await openApp(page, { erDiagram: true });
    await openPrimaryView(page, "数据");
    await page.getByRole("tab", { name: "Diagram" }).click();

    const exportButton = page.locator(".er-export-menu > button");
    await expect(exportButton).toBeInViewport({ ratio: 1 });
    await exportButton.click();

    const svgOption = page.getByRole("menuitem", { name: /SVG 矢量图/ });
    const pngOption = page.getByRole("menuitem", { name: /PNG 高清图/ });
    await expect(svgOption).toBeInViewport({ ratio: 1 });
    await expect(pngOption).toBeInViewport({ ratio: 1 });
  });

  test("parameterized query page keeps its configuration hierarchy", async ({
    page,
  }) => {
    await openApp(page);
    await openPrimaryView(page, "查询");
    await expect(page.getByRole("heading", { name: "参数化查询" })).toBeVisible();
    expect(
      await page
        .locator(".app-body")
        .evaluate((element) =>
          getComputedStyle(element).getPropertyValue("--wails-draggable").trim(),
        ),
    ).toBe("no-drag");
    await expect(page).toHaveScreenshot("query-dark.png", {
      animations: "disabled",
    });
  });

  test("parameter controls use an aligned list and the SQL divider resizes the editor", async ({
    page,
  }) => {
    await openApp(page, { theme: "light" });
    await page.evaluate(() => {
      const app = (window as unknown as {
        go: { main: { App: Record<string, unknown> } };
      }).go.main.App;
      app.ReadText = (path: string) => ({
        path,
        content:
          "SELECT * FROM orders " +
          "WHERE region = $region AND status = $status " +
          "AND min_amount = $min_amount AND order_date >= $start_date;",
      });
    });
    await openPrimaryView(page, "查询");
    await page
      .getByRole("button", { name: "内联 SQL", exact: true })
      .click();
    await expect(page.locator(".query-parameter-item")).toHaveCount(4);
    await expect(
      page.locator(".query-parameter-field select").first(),
    ).toHaveCSS("appearance", "none");
    await expect(page.locator(".query-parameter-options-panel")).toHaveCSS(
      "background-color",
      "rgba(0, 0, 0, 0)",
    );
    await expect(page.locator(".query-parameter-item").nth(1)).toHaveCSS(
      "border-top-width",
      "2px",
    );
    const firstParameter = page.locator(".query-parameter-item").first();
    const controlTypeBox = await firstParameter
      .locator(".query-parameter-grid > .query-parameter-field")
      .nth(1)
      .boundingBox();
    const defaultValueBox = await firstParameter
      .locator(".query-parameter-grid > .query-parameter-field")
      .nth(2)
      .boundingBox();
    const optionSourceBox = await firstParameter
      .locator(".query-parameter-options-grid > :first-child")
      .boundingBox();
    const optionListBox = await firstParameter
      .locator(".query-parameter-options-grid > :last-child")
      .boundingBox();
    expect(controlTypeBox).not.toBeNull();
    expect(defaultValueBox).not.toBeNull();
    expect(optionSourceBox).not.toBeNull();
    expect(optionListBox).not.toBeNull();
    expect(Math.abs(controlTypeBox!.x - optionSourceBox!.x)).toBeLessThanOrEqual(
      1,
    );
    expect(Math.abs(defaultValueBox!.x - optionListBox!.x)).toBeLessThanOrEqual(
      1,
    );
    await firstParameter
      .locator(".query-parameter-options-grid > :first-child select")
      .selectOption("distinct");
    const distinctSourceSelect = firstParameter.locator(
      ".query-parameter-options-grid > :first-child select",
    );
    const distinctColumnInput = firstParameter.locator(
      ".query-option-column-field input",
    );
    await expect(distinctColumnInput).toBeVisible();
    const distinctSourceBox = await distinctSourceSelect.boundingBox();
    const distinctColumnBox = await distinctColumnInput.boundingBox();
    expect(distinctSourceBox).not.toBeNull();
    expect(distinctColumnBox).not.toBeNull();
    expect(
      Math.abs(distinctSourceBox!.y - distinctColumnBox!.y),
    ).toBeLessThanOrEqual(1);
    expect(
      Math.abs(distinctSourceBox!.height - distinctColumnBox!.height),
    ).toBeLessThanOrEqual(1);

    const firstBox = await page
      .locator(".query-parameter-item")
      .nth(0)
      .boundingBox();
    const secondBox = await page
      .locator(".query-parameter-item")
      .nth(1)
      .boundingBox();
    expect(firstBox).not.toBeNull();
    expect(secondBox).not.toBeNull();
    expect(Math.abs(firstBox!.x - secondBox!.x)).toBeLessThanOrEqual(1);
    expect(Math.abs(firstBox!.width - secondBox!.width)).toBeLessThanOrEqual(1);
    expect(secondBox!.y).toBeGreaterThanOrEqual(
      firstBox!.y + firstBox!.height - 1,
    );
    await expect(page.locator(".query-parameter-grid").first()).toHaveCSS(
      "grid-template-columns",
      /px .*px .*px .*px/,
    );

    const splitter = page.getByRole("separator", {
      name: "调整 SQL 编辑器高度",
    });
    await expect(splitter).toBeVisible();
    const editor = page.locator(".query-sql-editor");
    const before = await editor.boundingBox();
    const handle = await splitter.boundingBox();
    expect(before).not.toBeNull();
    expect(handle).not.toBeNull();
    await page.mouse.move(
      handle!.x + handle!.width / 2,
      handle!.y + handle!.height / 2,
    );
    await page.mouse.down();
    await page.mouse.move(
      handle!.x + handle!.width / 2,
      handle!.y + handle!.height / 2 + 48,
      { steps: 4 },
    );
    await page.mouse.up();
    const after = await editor.boundingBox();
    expect(after).not.toBeNull();
    expect(after!.height).toBeGreaterThan(before!.height + 35);

    await splitter.focus();
    await page.keyboard.press("ArrowUp");
    const afterKeyboard = await editor.boundingBox();
    expect(afterKeyboard).not.toBeNull();
    expect(afterKeyboard!.height).toBeLessThan(after!.height - 15);
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth > window.innerWidth,
      ),
    ).toBe(false);
  });

  test("select controls keep the same flat appearance across workspaces", async ({
    page,
  }) => {
    await openApp(page);

    await openPrimaryView(page, "查询");
    const querySelect = page.locator(".query-pages-page select").first();
    await expect(querySelect).toHaveCSS("appearance", "none");
    await expect(querySelect).toHaveCSS("background-image", /gradient/);

    await openPrimaryView(page, "分享");
    const shareSelect = page.locator(".share-page select").first();
    await expect(shareSelect).toHaveCSS("appearance", "none");
    await expect(shareSelect).toHaveCSS("background-image", /gradient/);

    await openPrimaryView(page, "数据");
    const dataSelect = page.locator(".table-editor-picker").first();
    await expect(dataSelect).toHaveCSS("appearance", "none");
    await expect(dataSelect).toHaveCSS("background-image", /gradient/);
  });

  test("distinct select source loads column values into the run form", async ({
    page,
  }) => {
    await openApp(page);
    await openPrimaryView(page, "查询");
    await page.getByLabel("选项来源").selectOption("distinct");
    await page.getByLabel("来源列（表.列）").fill("orders.region");
    await expect(
      page.getByText("已自动加载 3 个选项，最多 500 项"),
    ).toBeVisible();

    const runSelect = page.locator(".query-run-inputs select");
    await expect(
      runSelect.locator("option", { hasText: "华东" }),
    ).toHaveCount(1);
    await runSelect.selectOption("华东");
    await expect(runSelect).toHaveValue("华东");
  });

  test("LAN sharing page stays readable in light mode", async ({ page }) => {
    await openApp(page, { theme: "light" });
    await openPrimaryView(page, "分享");
    await expect(page.getByRole("heading", { name: "局域网分享" })).toBeVisible();
    const side = await page.locator(".share-side-column").boundingBox();
    const main = await page.locator(".share-main-column").boundingBox();
    expect(side).not.toBeNull();
    expect(main).not.toBeNull();
    expect(side!.width).toBeLessThanOrEqual(301);
    expect(main!.width).toBeGreaterThan(side!.width + 80);
    await expect(page).toHaveScreenshot("share-light.png", {
      animations: "disabled",
    });
  });

  test("LAN share link shows copyable and downloadable QR code", async ({
    page,
  }) => {
    await page.addInitScript(() => {
      const state = window as Window & { __qrClipboard?: string };
      Object.defineProperty(navigator, "clipboard", {
        configurable: true,
        value: {
          write: async () => {
            state.__qrClipboard = "image";
          },
          writeText: async () => {
            state.__qrClipboard = "text";
          },
        },
      });
      class MockClipboardItem {
        constructor(readonly items: Record<string, Blob>) {}
      }
      Object.defineProperty(window, "ClipboardItem", {
        configurable: true,
        value: MockClipboardItem,
      });
    });
    await openApp(page, { theme: "light", shareLink: true });
    await openPrimaryView(page, "分享");
    await expect(page.getByRole("heading", { name: "局域网分享" })).toBeVisible();

    await page
      .getByRole("button", { name: "复制链接", exact: true })
      .click();
    const qrPanel = page.locator(".share-qr-panel");
    await expect(qrPanel).toBeVisible();
    const qrLayout = await qrPanel.evaluate((element) => {
      const panel = element as HTMLElement;
      const canvas = panel.querySelector("canvas");
      const rect = panel.getBoundingClientRect();
      return {
        canvasWidth: canvas?.getBoundingClientRect().width ?? 0,
        clientWidth: panel.clientWidth,
        scrollWidth: panel.scrollWidth,
        right: rect.right,
        viewportWidth: window.innerWidth,
      };
    });
    expect(qrLayout.canvasWidth).toBeCloseTo(132, 1);
    expect(qrLayout.scrollWidth).toBeLessThanOrEqual(qrLayout.clientWidth + 1);
    expect(qrLayout.right).toBeLessThanOrEqual(qrLayout.viewportWidth);
    const qrCanvas = qrPanel.locator("canvas");
    await expect(qrCanvas).toHaveAttribute("aria-label", "张经理链接二维码");
    const qrMetrics = await qrCanvas.evaluate((element) => {
      const canvas = element as HTMLCanvasElement;
      const context = canvas.getContext("2d");
      if (!context) return { width: 0, height: 0, darkPixels: 0 };
      const pixels = context.getImageData(0, 0, canvas.width, canvas.height).data;
      let darkPixels = 0;
      for (let index = 0; index < pixels.length; index += 4) {
        if (pixels[index] < 80 && pixels[index + 1] < 80 && pixels[index + 2] < 80) {
          darkPixels += 1;
        }
      }
      return {
        width: canvas.width,
        height: canvas.height,
        darkPixels,
      };
    });
    expect(qrMetrics.width).toBeGreaterThanOrEqual(160);
    expect(qrMetrics.width).toBe(qrMetrics.height);
    expect(qrMetrics.darkPixels).toBeGreaterThan(500);

    await qrPanel
      .getByRole("button", { name: "复制二维码", exact: true })
      .click();
    await expect(page.locator(".recipient-notice")).toContainText(
      "二维码图片已复制到剪贴板。",
    );
    expect(
      await page.evaluate(
        () => (window as Window & { __qrClipboard?: string }).__qrClipboard,
      ),
    ).toBe("image");

    await qrPanel
      .getByRole("button", { name: "下载二维码", exact: true })
      .click();
    await expect(page.locator(".recipient-notice")).toContainText(
      "二维码 PNG 图片已保存到：exports/张经理-分享二维码.png",
    );
    const savedQr = await page.evaluate(
      () =>
        (
          window as Window & {
            __lastShareQRCodeExport?: {
              filename: string;
              content: string;
            };
          }
        ).__lastShareQRCodeExport,
    );
    expect(savedQr?.filename).toBe("张经理-分享二维码.png");
    expect(
      Array.from(Buffer.from(savedQr?.content ?? "", "base64").subarray(0, 8)),
    ).toEqual([137, 80, 78, 71, 13, 10, 26, 10]);
  });

  test("LAN sharing exposes a persistent keep-awake control", async ({
    page,
  }) => {
    await openApp(page, { theme: "light", shareLink: true });
    await openPrimaryView(page, "分享");

    const keepAwake = page.locator(".share-power-panel input");
    await expect(keepAwake).toBeChecked();
    await expect(page.locator(".share-power-status")).toContainText(
      "已阻止系统自动休眠",
    );

    await keepAwake.uncheck();
    await expect(keepAwake).not.toBeChecked();
    await expect(page.locator(".share-power-status")).toContainText("未启用");

    await keepAwake.check();
    await expect(page.locator(".share-power-status")).toContainText(
      "已阻止系统自动休眠",
    );
  });

  test("warm paper theme keeps sharing controls easy to scan", async ({
    page,
  }) => {
    await openApp(page, { theme: "paper" });
    await openPrimaryView(page, "分享");
    await expect(page.getByRole("heading", { name: "局域网分享" })).toBeVisible();
    await expect(page).toHaveScreenshot("share-paper.png", {
      animations: "disabled",
    });
  });

  test("theme selection is explicit and persists across reloads", async ({
    page,
  }) => {
    await openApp(page, { theme: "paper" });
    await openPrimaryView(page, "设置");
    const abyssOption = page.getByRole("button", { name: /^深海/ });
    await expect(abyssOption).toHaveAttribute("aria-pressed", "false");
    await abyssOption.click();
    await expect(page.locator("html")).toHaveAttribute("data-theme", "abyss");
    await expect(abyssOption).toHaveAttribute("aria-pressed", "true");

    await page.reload();
    await page.locator(".app-body").waitFor();
    await expect(page.locator("html")).toHaveAttribute("data-theme", "abyss");
  });
});

test.describe("accessibility", () => {
  for (const view of ["数据", "SQL", "报告", "查询", "分享", "设置"]) {
    test(`${view} view has no serious automated accessibility violations`, async ({
      page,
    }) => {
      await openApp(page, { theme: view === "分享" ? "light" : "dark" });
      await openPrimaryView(page, view);
      const results = await new AxeBuilder({ page })
        .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
        .analyze();
      const serious = results.violations.filter((violation) =>
        ["critical", "serious"].includes(violation.impact ?? ""),
      );
      expect(
        serious.map(({ id, help, nodes }) => ({
          id,
          help,
          nodes: nodes.map((node) => node.target.join(" ")),
        })),
      ).toEqual([]);
    });
  }

  for (const theme of ["abyss", "paper"]) {
    for (const view of ["SQL", "报告", "分享", "设置"]) {
      test(`${theme} theme keeps ${view} accessible`, async ({ page }) => {
        await openApp(page, { theme });
        await openPrimaryView(page, view);
        const results = await new AxeBuilder({ page })
          .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
          .analyze();
        const serious = results.violations.filter((violation) =>
          ["critical", "serious"].includes(violation.impact ?? ""),
        );
        expect(
          serious.map(({ id, help, nodes }) => ({
            id,
            help,
            nodes: nodes.map((node) => node.target.join(" ")),
          })),
        ).toEqual([]);
      });
    }
  }
});
