import { expect, test } from "@playwright/test";

const light = "rgb(255, 255, 255)";
const dark = "rgb(18, 28, 48)";

test("system changes stay automatic until an explicit, reversible choice", async ({ page }) => {
  const preference = () => page.evaluate(() => localStorage.getItem("pulse.theme"));
  const header = page.getByRole("banner");
  const themes = page.getByRole("region", { name: "Themes" }).getByRole("article");
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/design-system");
  await expect(header).toHaveCSS("background-color", light);
  await expect(themes.nth(1)).toHaveCSS("background-color", dark);
  await page.emulateMedia({ colorScheme: "dark" });
  await expect(header).toHaveCSS("background-color", dark);
  await expect(themes.first()).toHaveCSS("background-color", light);
  expect(await preference()).toBeNull();

  const system = page.getByRole("radio", { name: "System" });
  await system.focus();
  await page.keyboard.press("ArrowRight");
  await expect(header).toHaveCSS("background-color", light);
  expect(await preference()).toBe("light");
  await page.reload();
  await expect(page.getByRole("radio", { name: "Light" })).toBeChecked();
  await expect(header).toHaveCSS("background-color", light);

  await page.getByRole("link", { name: "Snapshots" }).click();
  await expect(page.getByRole("heading", { name: "Monitor snapshots" })).toBeVisible();
  await page.emulateMedia({ colorScheme: "light" });
  await page.locator('label:has([value="dark"])').click();
  await page.reload();
  await expect(header).toHaveCSS("background-color", dark);
  await expect(page.getByRole("radio", { name: "Dark" })).toBeChecked();
  await page.locator('label:has([value="system"])').click();
  await expect(header).toHaveCSS("background-color", light);
  expect(await preference()).toBeNull();
  await page.reload();
  await page.emulateMedia({ colorScheme: "dark" });
  await expect(header).toHaveCSS("background-color", dark);
});

test("blocked storage still allows an in-page override", async ({ page }) => {
  await page.addInitScript(() => {
    Object.defineProperty(window, "localStorage", {
      get() { throw new DOMException("Storage unavailable", "SecurityError"); },
    });
  });
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/design-system");
  await page.locator('label:has([value="dark"])').click();
  await expect(page.getByRole("banner")).toHaveCSS("background-color", dark);
  await page.reload();
  await expect(page.getByRole("banner")).toHaveCSS("background-color", light);
});

test("keyboard jumps reach mirrored Persian controls and an isolated time axis", async ({ page }) => {
  await page.goto("/design-system");
  const nav = page.getByRole("navigation", { name: "On this page" });
  await nav.getByRole("link", { name: "Persian RTL" }).press("Enter");
  await expect(page.getByRole("heading", { name: "Persian RTL" })).toBeFocused();
  const region = page.getByRole("region", { name: "Persian RTL" });
  const sample = region.locator('article[lang="fa"][dir="rtl"]');
  const summary = sample.locator("summary");
  await expect(summary.locator("svg")).toHaveCSS("transform", "matrix(-1, 0, 0, 1, 0, 0)");
  await page.keyboard.press("Tab");
  await page.keyboard.press("Tab");
  await expect(summary).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(sample.getByText("HTTP 200")).toBeVisible();
  await expect(sample.locator('bdi[dir="ltr"]')).toHaveCount(6);
  await expect(sample.locator("figure")).toHaveCSS("direction", "ltr");
  const times = sample.locator("figcaption bdi");
  const [start, end] = await times.evaluateAll((nodes) => nodes.map((node) => node.getBoundingClientRect().x));
  expect(start).toBeLessThan(end!);
});

test("guide, monitors and snapshots fit small screens and controls meet the 44px target", async ({ page }) => {
  await page.route("/api/v1/monitors", (route) => route.fulfill({ json: [] }));
  for (const url of ["/design-system", "/", "/monitors"]) {
    await page.goto(url);
    for (const width of [320, 360, 768, 1440]) {
      await page.setViewportSize({ width, height: 900 });
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width);
      const small = await page.locator("a:not(.skip), button, summary, label").evaluateAll((controls) =>
        controls.filter((node) => {
          const { height, width } = node.getBoundingClientRect();
          return height < 44 || width < 44;
        }).map((node) => node.textContent)
      );
      expect(small).toEqual([]);
    }
  }
});
