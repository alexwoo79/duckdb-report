import { expect, test } from "@playwright/test";
import { openApp } from "./backend-fixture";

test("internal result grid filters columns from the header", async ({
  page,
}) => {
  await openApp(page);
  await page.getByRole("button", { name: "运行", exact: true }).click();
  const grid = page.locator(".result-grid-wrap");
  await expect(grid).toBeVisible();
  await expect(grid.locator(".result-table tbody tr")).toHaveCount(6);

  await grid.getByRole("button", { name: "筛选列「地区」" }).click();
  const popover = page.locator(".column-filter-popover");
  await expect(popover).toBeVisible();
  await expect(popover).toContainText("筛选 · 地区");
  const colors = await popover.evaluate((element) => {
    const style = getComputedStyle(element);
    return { background: style.backgroundColor, color: style.color };
  });
  expect(colors.background).toBe("rgb(24, 26, 28)");
  expect(colors.color).toBe("rgb(236, 236, 236)");

  await popover.getByPlaceholder("输入筛选值").fill("华东");
  await popover.getByRole("button", { name: "确定" }).click();
  await expect(grid.locator(".result-table tbody tr")).toHaveCount(2);
  await expect(grid).toContainText("筛选 2 / 6 行");
  await expect(
    grid.getByRole("button", { name: "筛选列「地区」" }),
  ).toContainText("1");

  await grid.getByRole("button", { name: /项列筛选 · 清除/ }).click();
  await expect(grid.locator(".result-table tbody tr")).toHaveCount(6);
  await expect(grid).toContainText("6 行");

  await grid.getByRole("button", { name: "筛选列「地区」" }).click();
  await expect(popover).toBeVisible();
  await popover.getByLabel("筛选方式").selectOption("not_contains");
  await popover.getByPlaceholder("输入筛选值").fill("华东");
  await popover.getByRole("button", { name: "确定" }).click();
  await expect(grid.locator(".result-table tbody tr")).toHaveCount(4);
  await expect(grid).toContainText("筛选 4 / 6 行");
});
