import { expect, type Page } from "@playwright/test";
import type { CheckPage } from "../lib/api";
import { incidents, monitors } from "../lib/fixtures";

const api = "/api/v1/monitors";
const item = api + "/" + monitors.healthy.id;
export const historyPath = "/monitors/" + monitors.healthy.id;

// Keep browser captures independent of the local API, current time and worker.
export async function dashboardFixtures(page: Page) {
  await page.clock.setFixedTime(new Date("2026-01-01T12:03:00Z"));
  await page.route(api + "**", (route) => route.abort());
  await page.route(api, (route) => route.fulfill({ json: [monitors.healthy] }));
  const incident = incidents[0]!;
  const recovered = { ...monitors.healthy, last_checked_at: incident.resolved_at };
  const checks: CheckPage = {
    checks: [recovered, monitors.outage].map((record, index) => ({
      job_id: 2 - index, checked_at: record.last_checked_at, http_status: record.last_http_status,
      latency_ms: record.latency_ms, outcome: index === 0 ? "success" : "failure", error_message: null,
    })),
    next_before: null,
  };
  await page.route(item, (route) => route.fulfill({ json: recovered }));
  await page.route(item + "/checks?*", (route) => route.fulfill({ json: checks }));
  await page.route(item + "/incidents", (route) => route.fulfill({ json: incidents }));
}

export async function openList(page: Page) {
  await page.goto("/monitors");
  await expect(page.getByRole("heading", { name: "Checkout API" })).toBeVisible();
}

export async function openHistory(page: Page) {
  await page.goto(historyPath);
  await expect(page.getByText("Confirmed duration 1m")).toBeVisible();
}

export async function openRTL(page: Page) {
  await page.goto("/design-system");
  const rtl = page.getByRole("region", { name: "Persian RTL" });
  for (const summary of await rtl.locator("summary").all()) await summary.press("Enter");
  await expect(rtl.getByText("HTTP 200")).toHaveCount(2);
  return rtl;
}
