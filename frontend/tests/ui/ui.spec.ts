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

  test("settings page keeps clear hierarchy and spacing", async ({ page }) => {
    await openApp(page, { theme: "light" });
    await openPrimaryView(page, "设置");
    await expect(page.getByRole("heading", { name: "设置", exact: true })).toBeVisible();
    await expect(page).toHaveScreenshot("settings-light.png", {
      animations: "disabled",
    });
  });

  test("data editor exposes a calm, scan-friendly table workspace", async ({
    page,
  }) => {
    await openApp(page);
    await openPrimaryView(page, "数据");
    await expect(page.getByRole("heading", { name: "表数据工作台" })).toBeVisible();
    await expect(page.getByText("10,482", { exact: true })).toBeVisible();
    await expect(page).toHaveScreenshot("data-dark.png", {
      animations: "disabled",
    });
  });

  test("ER diagram presents a navigable table graph", async ({ page }) => {
    await openApp(page, { erDiagram: true });
    await openPrimaryView(page, "数据");
    await page.getByRole("tab", { name: "Diagram" }).click();

    await expect(page.locator(".er-table-node")).toHaveCount(4);
    await expect(page.locator(".er-edge-path")).toHaveCount(3);
    await expect(page.locator(".er-edge-flow")).toHaveCount(3);
    await expect(page.locator(".er-edge-cardinality")).toHaveCount(3);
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
    await expect(page).toHaveScreenshot("query-dark.png", {
      animations: "disabled",
    });
  });

  test("LAN sharing page stays readable in light mode", async ({ page }) => {
    await openApp(page, { theme: "light" });
    await openPrimaryView(page, "分享");
    await expect(page.getByRole("heading", { name: "局域网分享" })).toBeVisible();
    await expect(page).toHaveScreenshot("share-light.png", {
      animations: "disabled",
    });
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
