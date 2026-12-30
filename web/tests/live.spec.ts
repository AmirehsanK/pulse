import { expect, test } from "@playwright/test";
import { randomUUID } from "node:crypto";

test("create, observe, pause and resume against the local Go worker", async ({ page, request, baseURL }) => {
  test.skip(process.env.PULSE_LIVE_TEST !== "1", "Requires the local Pulse stack and trusted test target");
  test.setTimeout(60_000);
  const name = "Browser test " + randomUUID();
  const api = "/api/v1/monitors";
  await page.goto("/monitors");
  await page.getByRole("button", { name: "Add monitor" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Monitor name").fill(name);
  await dialog.getByLabel("Endpoint URL").fill("http://127.0.0.1:9000/health");
  await dialog.getByLabel("Interval (seconds)").fill("5");
  await dialog.getByLabel("Timeout (seconds)").fill("2");
  const created = page.waitForResponse((r) => r.url().endsWith(api) && r.request().method() === "POST");
  await dialog.getByLabel("Timeout (seconds)").press("Enter");
  const response = await created;
  expect(response.status()).toBe(201);
  const monitor = await response.json();
  expect(monitor.name).toBe(name);
  expect(monitor.id).toMatch(/^[0-9a-f-]{36}$/);
  try {
    expect(monitor.status).toBe("unknown");
    const row = page.getByRole("article").filter({ hasText: name });
    await expect(row.locator(".status")).toHaveText("✓ Up", { timeout: 20_000 });
    await expect(row.getByText("200", { exact: true })).toBeVisible();
    await row.getByRole("button", { name: /Pause/ }).click();
    await expect(row.locator(".status")).toHaveText("Ⅱ Paused");
    const resumed = page.waitForResponse((r) => r.url().endsWith(monitor.id + "/resume"));
    await row.getByRole("button", { name: /Resume/ }).click();
    expect((await (await resumed).json()).status).toBe("unknown");
    await expect(row.locator(".status")).toHaveText("✓ Up", { timeout: 20_000 });
    await row.getByRole("link", { name: /History/ }).click();
    await expect(page.getByRole("region", { name: "Recent checks" }).getByText("Success · HTTP 200").first()).toBeVisible();
    await expect(page.getByText("No incidents recorded.")).toBeVisible();
  } finally {
    // Remove only the monitor created by this run.
    const cleanup = await request.delete(api + "/" + monitor.id, { headers: { Origin: baseURL! } });
    expect(cleanup.status()).toBe(204);
  }
});
