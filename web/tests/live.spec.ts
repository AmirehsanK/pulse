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

test("edit and permanently delete only this run's temporary monitor", async ({ page, request, baseURL }) => {
  test.skip(process.env.PULSE_LIVE_TEST !== "1", "Requires the local Pulse stack and trusted test target");
  const name = "Settings test " + randomUUID();
  const api = "/api/v1/monitors";
  const headers = { Origin: baseURL! };
  const response = await request.post(api, { headers, data: { name, url: "http://127.0.0.1:9000/health" } });
  expect(response.status()).toBe(201);
  const monitor = await response.json();
  expect(monitor.name).toBe(name);
  expect(monitor.id).toMatch(/^[0-9a-f-]{36}$/);
  const path = api + "/" + monitor.id;
  let deleted = false;
  try {
    await page.goto("/monitors");
    await page.getByRole("button", { name: "Settings for " + name }).click();
    const settings = page.getByRole("dialog", { name: "Monitor settings" });
    const renamed = "Edited " + name;
    await settings.getByLabel("Monitor name").fill(renamed);
    await settings.getByLabel("Failure threshold").fill("5");
    await settings.getByRole("button", { name: "Save changes" }).click();
    await page.getByRole("button", { name: "Settings for " + renamed }).click();
    await expect(settings.getByLabel("Failure threshold")).toHaveValue("5");
    expect(await (await request.get(path)).json()).toMatchObject({ name: renamed, failure_threshold: 5 });
    await settings.getByRole("button", { name: "Delete monitor" }).click();
    const confirmation = page.getByRole("dialog", { name: "Delete " + renamed + "?" });
    const removal = page.waitForResponse((r) => r.url().endsWith(path) && r.request().method() === "DELETE");
    await confirmation.getByRole("button", { name: "Permanently delete" }).click();
    expect((await removal).status()).toBe(204);
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await expect(page.getByRole("heading", { name: renamed })).toHaveCount(0);
    expect((await request.get(path)).status()).toBe(404);
    deleted = true;
  } finally {
    if (!deleted) {
      const cleanup = await request.delete(path, { headers });
      expect([204, 404]).toContain(cleanup.status());
    }
  }
});
