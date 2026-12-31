import { expect, test } from "@playwright/test";
import { dashboardFixtures, openHistory, openList, openRTL } from "./dashboard";

test.beforeEach(async ({ page }) => {
  await dashboardFixtures(page);
});

for (const [width, colorScheme] of [[360, "dark"], [1440, "light"]] as const) {
  test(`monitor list at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    await page.emulateMedia({ colorScheme });
    await openList(page);
    await expect(page).toHaveScreenshot(`monitors-${width}-${colorScheme}.png`, { fullPage: true });
  });

  test(`incident timeline at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    await page.emulateMedia({ colorScheme });
    await openHistory(page);
    await expect(page).toHaveScreenshot(`history-${width}-${colorScheme}.png`, { fullPage: true });
  });
}

test("invalid form and keyboard focus", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 900 });
  await openList(page);
  await page.getByRole("button", { name: "Add monitor" }).press("Enter");
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("button", { name: "Create monitor" }).press("Enter");
  await expect(dialog.getByLabel("Monitor name")).toBeFocused();
  await expect(dialog).toHaveScreenshot("create-360-light.png");
});

test("monitor settings", async ({ page }) => {
  await page.setViewportSize({ width: 768, height: 1024 });
  await page.emulateMedia({ colorScheme: "dark" });
  await openList(page);
  await page.getByRole("button", { name: "Settings for Checkout API" }).press("Enter");
  await expect(page.getByRole("dialog")).toHaveScreenshot("settings-768-dark.png");
});

test("paired English and Persian samples", async ({ page }) => {
  await page.setViewportSize({ width: 768, height: 1024 });
  const rtl = await openRTL(page);
  await expect(rtl).toHaveScreenshot("guide-rtl-768-light.png");
});
