import { AxeBuilder } from "@axe-core/playwright";
import { mkdir, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { chromium, expect, test, type Page } from "@playwright/test";
import { checkContrast } from "./contrast";
import { dashboardFixtures, openHistory, openList, openRTL } from "./dashboard";

async function audit(page: Page, state: string) {
  await test.step(state, async () => {
    const results = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
      .analyze();
    const violations = results.violations.map(({ id, help, nodes }) => ({
      id, help, nodes: nodes.map(({ target, failureSummary }) => ({ target, failureSummary })),
    }));
    expect.soft(violations, state).toEqual([]);
  });
}

async function layout(page: Page) {
  const issues = await page.evaluate(() => {
    const root = Array.from(document.querySelectorAll("dialog:modal")).at(-1) ?? document.documentElement;
    const failures: string[] = [];
    if (root.scrollWidth > root.clientWidth) failures.push("horizontal scrolling");
    for (const el of root.querySelectorAll("button, a:not(.skip), summary, label, input:not(.visually-hidden), textarea")) {
      const { width, height } = el.getBoundingClientRect();
      if (width && height && (width < 44 || height < 44)) failures.push(el.outerHTML.slice(0, 120));
    }
    for (const motion of document.getAnimations()) {
      if (motion.playState === "running") failures.push("unexpected motion with reduced motion enabled");
    }
    return failures;
  });
  expect.soft(issues).toEqual([]);
}

async function exercise(page: Page, scan: boolean) {
  const check = async (state: string) => {
    await layout(page);
    if (scan) {
      await checkContrast(page);
      await audit(page, state);
    }
  };
  await dashboardFixtures(page);
  await openList(page);
  const header = page.getByRole("banner");
  const before = await header.boundingBox();
  await page.keyboard.press("Tab");
  await expect(page.getByRole("link", { name: "Skip to content" })).toBeFocused();
  // Moving the header on blur can move a pointer target between down and up.
  expect(await header.boundingBox()).toEqual(before);
  await check("monitor list");
  if (scan) {
    for (const name of ["Add monitor", "Settings for Checkout API", "Pause Checkout API"]) {
      const button = page.getByRole("button", { name });
      await button.hover();
      await button.focus();
      await expect(button).toHaveCSS("outline-style", "solid");
      await checkContrast(page);
    }
  }
  const add = page.getByRole("button", { name: "Add monitor" });
  await add.press("Enter");
  const form = page.getByRole("dialog", { name: "Add monitor" });
  await form.getByRole("button", { name: "Create monitor" }).press("Enter");
  await expect(form.getByLabel("Monitor name")).toBeFocused();
  await check("invalid creation form");
  await page.keyboard.press("Tab");
  await expect(form.getByLabel("Endpoint URL")).toBeFocused();
  await page.keyboard.press("Shift+Tab");
  await expect(form.getByLabel("Monitor name")).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(add).toBeFocused();
  const settings = page.getByRole("button", { name: "Settings for Checkout API" });
  await settings.press("Enter");
  const remove = page.getByRole("button", { name: "Delete monitor" });
  await expect(remove).toBeVisible();
  await check("settings");
  await remove.press("Enter");
  await expect(page.getByRole("dialog", { name: /Delete Checkout/ })).toBeVisible();
  await check("delete confirmation");
  await page.keyboard.press("Escape");
  await expect(remove).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(settings).toBeFocused();
  await openHistory(page);
  await check("checks and incident timeline");
  const rtl = await openRTL(page);
  await expect(rtl.locator('[lang="fa"]')).toHaveCSS("direction", "rtl");
  await check("guide with expanded RTL examples");
}

test.use({ reducedMotion: "reduce" });
for (const colorScheme of ["light", "dark"] as const) {
  for (const width of [360, 768, 1440]) {
    test(`${colorScheme} dashboard at ${width}px`, async ({ page }) => {
      await page.emulateMedia({ colorScheme, reducedMotion: "reduce" });
      await page.setViewportSize({ width, height: 900 });
      await exercise(page, true);
    });
  }
}

test("Chrome at native 200% zoom reflows the dashboard and dialogs", async ({ baseURL }, info) => {
  test.skip(process.env.PULSE_ZOOM_TEST !== "1", "Needs desktop Chrome");
  // Headless shell ignores browser zoom preferences. Use a new, disposable
  // Chrome profile and verify the effective viewport before exercising the UI.
  const profile = info.outputPath("profile");
  await mkdir(join(profile, "Default"), { recursive: true });
  const level = Math.log(2) / Math.log(1.2);
  await writeFile(join(profile, "Default", "Preferences"), JSON.stringify({
    partition: { default_zoom_level: { x: level } },
  }));
  const context = await chromium.launchPersistentContext(profile, {
    baseURL, channel: "chrome", viewport: null, reducedMotion: "reduce", args: ["--window-size=1440,900"],
  });
  try {
    const page = context.pages()[0]!;
    await page.goto("/design-system");
    expect(await page.evaluate(() => [outerWidth, innerWidth, devicePixelRatio])).toEqual([1440, 720, 2]);
    for (const colorScheme of ["light", "dark"] as const) {
      await page.emulateMedia({ colorScheme, reducedMotion: "reduce" });
      await exercise(page, false);
    }
  } finally {
    await context.close();
  }
});
