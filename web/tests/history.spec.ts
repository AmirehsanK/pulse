import { expect, test, type Page } from "@playwright/test";
import type { CheckPage, IncidentHistory } from "../lib/api";
import { checks, incidents, monitors } from "../lib/fixtures";

const api = "/api/v1/monitors";
const root = api + "/" + monitors.healthy.id;
const history = "/monitors/" + monitors.healthy.id;

async function monitorRoutes(page: Page) {
  await page.route(api, (route) => route.fulfill({ json: [monitors.healthy] }));
  await page.route(root, (route) => route.fulfill({ json: monitors.healthy }));
}

test("README outage distinguishes detection from first failure and renders one recovery", async ({ page }) => {
  await page.clock.setFixedTime(new Date("2026-01-01T12:02:00Z"));
  const sequence = [200, 503, 503, 503, 503, 200].map((code, index) => ({
    job_id: index + 1,
    checked_at: new Date(Date.UTC(2026, 0, 1, 12, 0, index * 30)).toISOString(),
    outcome: code === 200 ? "success" : "failure",
    http_status: code, latency_ms: 42, error_message: null,
  } as const));
  let count = 4;
  await page.route(api, (route) => route.fulfill({ json: [monitors.outage] }));
  await page.route(root, (route) => route.fulfill({ json: count === 6 ? monitors.healthy : monitors.outage }));
  await page.route(root + "/checks?*", (route) => route.fulfill({
    json: { checks: sequence.slice(0, count).reverse(), next_before: null } satisfies CheckPage,
  }));
  await page.route(root + "/incidents", (route) => route.fulfill({
    json: count === 6 ? incidents : [{ ...incidents[0]!, resolved_at: null }] satisfies IncidentHistory,
  }));

  await page.goto("/monitors");
  await page.getByRole("link", { name: "History for Checkout API" }).press("Enter");
  await expect(page).toHaveURL(history);
  const timeline = page.getByRole("region", { name: "Incident timeline" });
  const refresh = page.getByRole("button", { name: "Refresh", exact: true });
  await expect(timeline.getByText("Open", { exact: true })).toBeVisible();
  await expect(timeline).toContainText("Confirmed duration so far 30s");
  await expect(timeline.locator("li")).toHaveText([
    "First failure 2026-01-01 12:00:30 UTC", "Incident opened 2026-01-01 12:01:30 UTC",
  ]);
  count = 5;
  await refresh.click();
  await expect(page.locator(".observations li")).toHaveCount(5);
  await expect(timeline.getByRole("article")).toHaveCount(1);
  await expect(timeline.getByText(/Recovered/)).toHaveCount(0);
  count = 6;
  await refresh.click();
  await expect(page.locator(".observations li")).toHaveCount(6);
  await expect(timeline).toContainText("Confirmed duration 1m");
  await refresh.click();
  await expect(refresh).toBeEnabled();
  await expect(timeline.getByRole("article")).toHaveCount(1);
  await expect(timeline.getByText(/Recovered/)).toHaveCount(1);
  await expect(timeline.locator("time").last()).toHaveText("2026-01-01 12:02:30 UTC");
  for (const width of [320, 360, 768, 1440]) {
    await page.setViewportSize({ width, height: 800 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width);
  }
});

test("older pages keep their cursor on retry and their rows across refreshes", async ({ page }) => {
  await monitorRoutes(page);
  await page.route(root + "/incidents", (route) => route.fulfill({ json: [] }));
  const timeout = checks.checks[0]!;
  const transport = { ...timeout, job_id: 42, outcome: "failure", error_message: "Connection refused" };
  const success = { ...timeout, job_id: 39, outcome: "success", http_status: 200, latency_ms: 0, error_message: null };
  let first = true;
  let updated = false;
  const cursors: (string | null)[] = [];
  await page.route(root + "/checks?*", (route) => {
    const cursor = new URL(route.request().url()).searchParams.get("before");
    cursors.push(cursor);
    if (!cursor) return route.fulfill({
      json: updated ? { checks: [success], next_before: null } : { ...checks, next_before: 48 },
    });
    if (first) {
      first = false;
      return route.fulfill({ status: 503, json: { error: "Unavailable" } });
    }
    return route.fulfill({ json: cursor === "48"
      ? { checks: [timeout, transport], next_before: 42 }
      : { checks: [success], next_before: null } });
  });
  await page.goto(history);
  const older = page.getByRole("button", { name: "Load older checks" });
  const rows = page.locator(".observations li");
  await expect(rows.first()).toContainText("Timeout");
  await expect(rows.first()).toContainText("Latency —");
  await older.click();
  await expect(page.getByText(/Could not load older checks/)).toBeVisible();
  await older.click();
  await expect(rows).toHaveCount(2);
  await expect(rows.last()).toContainText("Transport error");
  await expect(rows.last()).toContainText("Connection refused");
  await older.click();
  await expect(rows).toHaveCount(3);
  await expect(rows.last()).toContainText("Latency 0 ms");
  await expect(older).toHaveCount(0);
  expect(cursors).toEqual([null, "48", "48", "42"]);
  updated = true;
  await page.getByRole("button", { name: "Refresh" }).click();
  await expect(page.getByRole("button", { name: "Refresh", exact: true })).toBeEnabled();
  await expect(rows).toHaveCount(3);
  await page.getByRole("button", { name: "Back to latest" }).click();
  await expect(rows).toHaveCount(1);
});

test("missing observations and failed refreshes do not imply a failed check", async ({ page }) => {
  await page.route(root, (route) => route.fulfill({ json: monitors.neverChecked }));
  await page.route(root + "/incidents", (route) => route.fulfill({ json: [] }));
  let failed = false;
  await page.route(root + "/checks?*", (route) => route.fulfill({
    json: failed ? {} : { checks: [], next_before: null },
  }));
  await page.goto(history);
  await expect(page.getByText("No observations recorded yet.")).toBeVisible();
  await expect(page.getByText("No incidents recorded.")).toBeVisible();
  failed = true;
  await page.getByRole("button", { name: "Refresh" }).click();
  await expect(page.getByRole("status")).toContainText("Showing the last successful update");
  await expect(page.locator(".status")).toHaveText("? Unknown");
  await expect(page.locator(".observations li")).toHaveCount(0);
});
