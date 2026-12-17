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
