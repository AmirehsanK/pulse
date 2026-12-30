import { expect, test } from "@playwright/test";
import { monitors } from "../lib/fixtures";

const api = "/api/v1/monitors";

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
