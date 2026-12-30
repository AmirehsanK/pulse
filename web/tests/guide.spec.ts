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
      const small = await page.locator("a:not(.skip), button, summary, label, input:not(.visually-hidden), textarea").evaluateAll((controls) =>
        controls.filter((node) => {
          const { height, width } = node.getBoundingClientRect();
          return height < 44 || width < 44;
        }).map((node) => node.textContent)
      );
      expect(small).toEqual([]);
    }
  }
});

test("both palettes show five distinct badges and preserve missing and stale observations", async ({ page }) => {
  await page.goto("/design-system");
  for (const theme of ["light", "dark"]) {
    const panel = `[data-theme="${theme}"]`;
    const badges = page.locator(`#badges ~ .pair ${panel} .status`);
    await expect(badges).toHaveText(["? Unknown", "✓ Up", "! Degraded", "↓ Down", "Ⅱ Paused"]);
    const icons = await badges.locator('[aria-hidden="true"]').allTextContents();
    expect(new Set(icons).size).toBe(5);
    const rows = page.locator(`#rows ~ .pair ${panel} article`);
    await expect(rows).toHaveCount(6);
    await expect(rows.first().locator("dd")).toHaveText(["—", "—", "—", "0"]);
    const timeout = rows.filter({ hasText: "Degraded" });
    await expect(timeout.locator("dd")).toHaveText(["2026-01-01 12:01:30 UTC", "—", "—", "1"]);
    await expect(rows.filter({ hasText: "Check overdue" }).locator(".status")).toHaveText("✓ Up");
  }
});

test("keyboard examples associate errors, show focus and skip busy and disabled buttons", async ({ page }) => {
  await page.goto("/design-system");
  await page.getByRole("link", { name: "Fields & buttons" }).press("Enter");
  await page.keyboard.press("Tab");
  const controls = page.getByRole("region", { name: "Fields & buttons" });
  for (const theme of ["light", "dark"]) {
    const card = controls.locator(`[data-theme="${theme}"]`);
    const field = card.getByLabel("Endpoint URL");
    await expect(field).toBeFocused();
    await expect(field).toHaveCSS("outline-style", "solid");
    await expect(field).toHaveAttribute("aria-invalid", "true");
    await expect(field).toHaveAccessibleDescription("Enter an endpoint URL.");
    await field.fill("invalid");
    await expect(field).toHaveAccessibleDescription(/complete URL/);
    await page.keyboard.press("Tab");
    const button = card.getByRole("button", { name: "Use sample URL" });
    await expect(button).toBeFocused();
    await expect(button).toHaveCSS("outline-style", "solid");
    await page.keyboard.press("Space");
    await expect(field).toHaveValue("https://checkout.example.com/health");
    await expect(field).not.toHaveAttribute("aria-invalid");
    await expect(card.locator('[aria-busy="true"]')).toBeDisabled();
    await expect(card.getByRole("button", { name: "Refresh", exact: true })).toBeDisabled();
    await page.keyboard.press("Tab");
  }
});

test("badge text, controls, errors and focus rings contrast with both palettes", async ({ page }) => {
  await page.goto("/design-system");
  const failures = await page.locator(".specimens").evaluateAll((panels) => {
    // Composite translucent badge fills over the actual surface before measuring contrast.
    const ctx = document.createElement("canvas").getContext("2d")!;
    function luminance(...layers: string[]) {
      for (const layer of layers) {
        ctx.fillStyle = layer;
        ctx.fillRect(0, 0, 1, 1);
      }
      const linear = Array.from(ctx.getImageData(0, 0, 1, 1).data, (byte) => {
        const c = byte / 255;
        return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
      });
      return 0.2126 * linear[0]! + 0.7152 * linear[1]! + 0.0722 * linear[2]!;
    }
    const issues: string[] = [];
    for (const panel of panels) {
      const surface = getComputedStyle(panel).backgroundColor;
      function check(color: string, background: string, minimum: number) {
        const a = luminance(surface, background);
        const b = luminance(color);
        const ratio = (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
        if (ratio < minimum) issues.push(`${color} on ${background} over ${surface}: ${ratio}`);
      }
      for (const element of panel.querySelectorAll(".status, button, input, label, .field span")) {
        const style = getComputedStyle(element);
        check(style.color, style.backgroundColor, 4.5);
        if (element.matches("input")) check(style.borderColor, surface, 3);
        if (element.matches("input, button:enabled")) {
          (element as HTMLElement).focus();
          check(getComputedStyle(element).outlineColor, surface, 3);
        }
      }
    }
    return issues;
  });
  expect(failures).toEqual([]);
});
