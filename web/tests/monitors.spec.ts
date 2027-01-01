import { expect, test } from "@playwright/test";
import { monitors } from "../lib/fixtures";

const api = "/api/v1/monitors";

test("an overdue first check stays Unknown without a reading", async ({ page }) => {
  await page.route(api, (route) => route.fulfill({ json: [monitors.overdueFirstCheck] }));
  await page.goto("/monitors");
  const row = page.getByRole("article");
  await expect(row.getByText("Check overdue")).toBeVisible();
  await expect(row.locator(".status")).toHaveText("? Unknown");
  await expect(row.locator("dd")).toHaveText(["—", "—", "—", "0"]);
  await expect(page.getByRole("status")).toBeEmpty();
});

test("Go staleness leaves Up intact and does not imply a disconnected browser", async ({ page }) => {
  await page.route(api, (route) => route.fulfill({ json: [monitors.staleSuccess] }));
  await page.goto("/monitors");
  const row = page.getByRole("article");
  await expect(row.getByText("Check overdue")).toBeVisible();
  await expect(row.locator(".status")).toHaveText("✓ Up");
  await expect(page.getByRole("status")).toBeEmpty();
  await expect(row.locator("time")).toHaveText("2026-01-01 12:01:30 UTC");
});

test("browser offline preserves a healthy record and reconnect refreshes immediately", async ({ page, context }) => {
  let records = [monitors.healthy];
  await page.route(api, (route) => route.fulfill({ json: records }));
  await page.goto("/monitors");
  const row = page.getByRole("article");
  await expect(row.locator(".status")).toHaveText("✓ Up");
  await context.setOffline(true);
  await expect(page.getByRole("status")).toContainText("Browser offline");
  await expect(row.locator(".status")).toHaveText("✓ Up");
  await expect(row.getByText("Check overdue")).toHaveCount(0);
  await expect(row.locator("dd").last()).toHaveText("0");
  records = [];
  await context.setOffline(false);
  await expect(page.getByText("No monitors yet")).toBeVisible();
  await expect(page.getByRole("status")).toBeEmpty();
});

test("failed refresh retains last successful time, status and failure count until recovery", async ({ page }) => {
  let failing = false;
  let malformed = false;
  await page.route(api, (route) => failing
    ? route.abort("failed")
    : route.fulfill({ json: malformed ? [{ ...monitors.outage, last_checked_at: "invalid" }] : [monitors.timeout] }));
  await page.goto("/monitors");
  const row = page.getByRole("article");
  const refreshed = page.locator(".feed-header time");
  const stamp = await refreshed.getAttribute("datetime");
  expect(stamp).toBeTruthy();
  failing = true;
  await page.getByRole("button", { name: "Refresh" }).click();
  await expect(page.getByRole("status")).toContainText("Refresh failed");
  await expect(refreshed).toHaveAttribute("datetime", stamp!);
  await expect(row.locator(".status")).toHaveText("! Degraded");
  await expect(row.locator("dd").last()).toHaveText("1");
  await expect(row.getByText("Check overdue")).toHaveCount(0);
  failing = false;
  malformed = true;
  await page.getByRole("button", { name: "Refresh" }).click();
  await expect(page.getByRole("button", { name: "Refresh", exact: true })).toBeEnabled();
  await expect(page.getByRole("status")).toContainText("Refresh failed");
  await expect(row.locator(".status")).toHaveText("! Degraded");
  await expect(row.locator("dd").last()).toHaveText("1");
  await expect(refreshed).toHaveAttribute("datetime", stamp!);
  malformed = false;
  await page.getByRole("button", { name: "Refresh" }).click();
  await expect(page.getByRole("status")).toBeEmpty();
  await expect(refreshed).not.toHaveAttribute("datetime", stamp!);
});

test("a failed first load cannot masquerade as an empty list", async ({ page }) => {
  await page.route(api, (route) => route.fulfill({ status: 503, json: { error: "unavailable" } }));
  await page.goto("/monitors");
  await expect(page.getByRole("status")).toContainText("Refresh failed");
  await expect(page.getByText("No monitors yet")).toHaveCount(0);
  await expect(page.getByRole("article")).toHaveCount(0);
  await expect(page.locator(".feed-header time")).toHaveCount(0);
});

test("long names and copyable endpoint URLs wrap without losing the reading", async ({ page }) => {
  const name = "پرداخت " + "checkout".repeat(15);
  const url = "https://checkout.example.com/" + "health".repeat(18);
  await page.route(api, (route) => route.fulfill({ json: [{ ...monitors.healthy, name, url }] }));
  await page.goto("/monitors");
  const row = page.getByRole("article");
  await expect(row.getByRole("heading")).toHaveText(name);
  const field = row.getByLabel("Endpoint URL");
  await expect(field).toHaveValue(url);
  await expect(field).not.toBeEditable();
  await expect(field).toHaveCSS("direction", "ltr");
  await expect(row.locator("time")).toHaveCSS("direction", "ltr");
  for (const width of [320, 360, 768, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width);
    expect(await field.evaluate((el) => el.scrollWidth <= el.clientWidth && el.scrollHeight <= el.clientHeight)).toBe(true);
  }
});

test("loading, keyboard validation and a rejected create preserve the draft until success", async ({ page }) => {
  const loaded = Promise.withResolvers<void>();
  let created = false;
  let attempts = 0;
  await page.route(api, async (route) => {
    if (route.request().method() === "GET") {
      await loaded.promise;
      return route.fulfill({ json: created ? [monitors.neverChecked] : [] });
    }
    expect(route.request().postDataJSON()).toEqual({
      name: "Checkout API", url: monitors.healthy.url, interval_seconds: 15, timeout_seconds: 3,
    });
    if (++attempts === 1) return route.fulfill({ status: 400, json: { error: "url origin is not allowed" } });
    if (attempts === 2) return route.fulfill({ status: 503, json: { error: "Database unavailable" } });
    created = true;
    return route.fulfill({ status: 201, json: monitors.neverChecked });
  });
  await page.goto("/monitors");
  await expect(page.getByRole("status")).toContainText("Loading monitors");
  await expect(page.getByText("No monitors yet")).toHaveCount(0);
  loaded.resolve();
  await expect(page.getByText("No monitors yet")).toBeVisible();
  const add = page.getByRole("button", { name: "Add monitor" });
  await add.press("Enter");
  const dialog = page.getByRole("dialog");
  const name = dialog.getByLabel("Monitor name");
  const url = dialog.getByLabel("Endpoint URL");
  const interval = dialog.getByLabel("Interval (seconds)");
  const timeout = dialog.getByLabel("Timeout (seconds)");
  await expect(name).toBeFocused();
  await name.fill("Checkout API");
  await url.fill("ftp://example.com");
  await interval.fill("15");
  await timeout.fill("15");
  await timeout.press("Enter");
  await expect(url).toBeFocused();
  await expect(url).toHaveAccessibleDescription(/HTTP or HTTPS/);
  await expect(timeout).toHaveAccessibleDescription(/shorter/);
  expect(attempts).toBe(0);
  await url.fill(monitors.healthy.url);
  await timeout.fill("3");
  await timeout.press("Enter");
  await expect(url).toHaveAccessibleDescription("url origin is not allowed");
  await expect(url).toBeFocused();
  await url.press("Enter");
  await expect(dialog.getByRole("alert")).toHaveText("Database unavailable");
  await expect(name).toHaveValue("Checkout API");
  await expect(url).toHaveValue(monitors.healthy.url);
  await expect(interval).toHaveValue("15");
  await expect(timeout).toHaveValue("3");
  await name.press("Enter");
  await expect(dialog).toHaveCount(0);
  await expect(add).toBeFocused();
  await expect(page.locator(".status")).toHaveText("? Unknown");
  await add.press("Enter");
  await page.keyboard.press("Escape");
  await expect(add).toBeFocused();
});

test("counts follow search and status filters at mobile and desktop widths", async ({ page }) => {
  const other = { ...monitors.paused, id: "another", name: "Docs", url: "https://docs.example.com" };
  await page.route(api, (route) => route.fulfill({ json: [monitors.healthy, other] }));
  await page.goto("/monitors");
  for (const width of [360, 768, 1440]) {
    await page.setViewportSize({ width, height: 800 });
    const search = page.getByLabel("Search monitors");
    await expect(page.getByText("Showing 2 of 2 monitors")).toBeVisible();
    await search.fill("CHECKOUT");
    await expect(page.getByRole("button", { name: /^All 1/i })).toBeVisible();
    await page.getByRole("button", { name: /^Paused 0/i }).click();
    await expect(page.getByText("No matching monitors")).toBeVisible();
    await search.fill("docs.example.com");
    await expect(page.getByRole("heading", { name: "Docs" })).toBeVisible();
    await expect(page.getByText("Showing 1 of 2 monitors")).toBeVisible();
    await page.getByRole("button", { name: /^Up 0/i }).click();
    await page.getByRole("button", { name: "Clear filters" }).click();
    await expect(page.getByRole("article")).toHaveCount(2);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width);
  }
});

test("failed pause retains the reading and successful writes use returned statuses", async ({ page }) => {
  let current: typeof monitors[keyof typeof monitors] = monitors.healthy;
  let fail = true;
  await page.route(api, (route) => route.fulfill({ json: [current] }));
  await page.route(api + "/" + current.id + "/pause", (route) => {
    if (fail) return route.fulfill({ status: 503, json: { error: "Unavailable" } });
    current = monitors.paused;
    return route.fulfill({ json: current });
  });
  await page.route(api + "/" + current.id + "/resume", (route) => {
    current = monitors.neverChecked;
    return route.fulfill({ json: current });
  });
  await page.goto("/monitors");
  const pause = page.getByRole("button", { name: "Pause Checkout API" });
  await pause.press("Enter");
  await expect(page.getByRole("main").getByRole("alert")).toContainText("Unavailable");
  await expect(page.locator(".status")).toHaveText("✓ Up");
  fail = false;
  await pause.press("Enter");
  await expect(page.locator(".status")).toHaveText("Ⅱ Paused");
  const announcement = page.locator('[aria-live="polite"]').filter({ hasText: "Checkout API is now" });
  await expect(announcement).toHaveText("Checkout API is now paused.");
  await expect(page.getByRole("main").getByRole("alert")).toBeEmpty();
  await page.getByRole("button", { name: "Resume Checkout API" }).press("Space");
  await expect(announcement).toHaveText("Checkout API is now unknown.");
  await expect(page.locator(".status")).toHaveText("? Unknown");
});
