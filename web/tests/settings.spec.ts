import { expect, test, type Page } from "@playwright/test";
import { monitors } from "../lib/fixtures";

const api = "/api/v1/monitors";
const saved = { ...monitors.staleSuccess, interval_seconds: 45, timeout_seconds: 8, expected_status: 204, failure_threshold: 4 };
const item = api + "/" + saved.id;

async function openSettings(page: Page) {
  await page.goto("/monitors");
  await page.getByRole("button", { name: "Settings for Checkout API" }).press("Enter");
  return page.getByRole("dialog", { name: "Monitor settings" });
}

test("prefill stale readings, keep invalid drafts and apply only the server-confirmed edit", async ({ page }) => {
  let reads = 0;
  let patches = 0;
  const confirm = Promise.withResolvers<void>();
  await page.route(api, (route) => ++reads === 1
    ? route.fulfill({ json: [saved] })
    : route.fulfill({ status: 503, json: { error: "Unavailable" } }));
  await page.route(item, async (route) => {
    if (route.request().method() === "GET") return route.fulfill({ json: { ...saved, stale: false } });
    expect(route.request().method()).toBe("PATCH");
    expect(route.request().postDataJSON()).toEqual({ name: "New name", expected_status: 200, failure_threshold: 2 });
    if (++patches === 1) return route.fulfill({ status: 400, json: { error: "url origin is not allowed" } });
    await confirm.promise;
    return route.fulfill({ json: { ...monitors.neverChecked, name: "Saved name", failure_threshold: 2 } });
  });
  const dialog = await openSettings(page);
  const name = dialog.getByLabel("Monitor name");
  const url = dialog.getByLabel("Endpoint URL");
  const timeout = dialog.getByLabel("Timeout (seconds)");
  const status = dialog.getByLabel("Expected HTTP status");
  const threshold = dialog.getByLabel("Failure threshold");
  await expect(name).toHaveValue(saved.name);
  await expect(url).toHaveValue(saved.url);
  await expect(dialog.getByLabel("Interval (seconds)")).toHaveValue("45");
  await expect(timeout).toHaveValue("8");
  await expect(status).toHaveValue("204");
  await expect(threshold).toHaveValue("4");
  await expect(dialog).toContainText("pending check");
  await name.fill("New name");
  await timeout.fill("45");
  await status.fill("600");
  await threshold.fill("0");
  await threshold.press("Enter");
  await expect(timeout).toBeFocused();
  await expect(timeout).toHaveAccessibleDescription(/shorter/);
  await expect(status).toHaveAccessibleDescription(/100 to 599/);
  await expect(threshold).toHaveAccessibleDescription(/positive/);
  expect(patches).toBe(0);
  await timeout.fill("8");
  await status.fill("200");
  await threshold.fill("2");
  await threshold.press("Enter");
  await expect(url).toHaveAccessibleDescription("url origin is not allowed");
  await expect(name).toHaveValue("New name");
  await expect(status).toHaveValue("200");
  await expect(threshold).toHaveValue("2");
  await url.press("Enter");
  await expect.poll(() => patches).toBe(2);
  await expect(dialog.getByRole("button", { name: "Saving…" })).toBeDisabled();
  expect(reads).toBe(1);
  confirm.resolve();
  await expect(page.getByRole("heading", { name: "Saved name" })).toBeVisible();
  await expect(page.getByRole("status")).toContainText("Refresh failed");
  await expect(page.locator(".status")).toHaveText("? Unknown");
  await expect(page.getByRole("button", { name: "Settings for Saved name" })).toBeFocused();
});

test("a changed configuration or missing record blocks writes without losing the draft", async ({ page }) => {
  await page.route(api, (route) => route.fulfill({ json: [saved] }));
  const methods: string[] = [];
  let missing = false;
  await page.route(item, (route) => {
    methods.push(route.request().method());
    return missing ? route.fulfill({ status: 404, json: { error: "monitor not found" } })
      : route.fulfill({ json: { ...saved, failure_threshold: 5 } });
  });
  const dialog = await openSettings(page);
  const name = dialog.getByLabel("Monitor name");
  await name.fill("My draft");
  await name.press("Enter");
  await expect(dialog.getByRole("alert")).toContainText("changed elsewhere");
  await dialog.getByRole("button", { name: "Delete monitor" }).click();
  const confirmation = page.getByRole("dialog", { name: /Delete Checkout API/ });
  await confirmation.getByRole("button", { name: "Permanently delete" }).click();
  await expect(confirmation.getByRole("alert")).toContainText("changed elsewhere");
  await page.keyboard.press("Escape");
  missing = true;
  await name.press("Enter");
  await expect(dialog.getByRole("alert")).toContainText("no longer exists");
  await expect(name).toHaveValue("My draft");
  expect(methods).toEqual(["GET", "GET", "GET"]);
});

test("keyboard cancel restores focus and draft, then deletion waits for 204", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 700 });
  const confirmed = Promise.withResolvers<void>();
  let deletes = 0;
  let reads = 0;
  await page.route(api, (route) => route.fulfill({ json: ++reads === 1 ? [saved] : [] }));
  await page.route(item, async (route) => {
    if (route.request().method() === "GET") return route.fulfill({ json: saved });
    expect(route.request().method()).toBe("DELETE");
    if (++deletes === 1) return route.fulfill({ status: 503, json: { error: "Try again later" } });
    await confirmed.promise;
    return route.fulfill({ status: 204 });
  });
  const dialog = await openSettings(page);
  const name = dialog.getByLabel("Monitor name");
  for (const width of [1440, 768, 360, 320]) {
    await page.setViewportSize({ width, height: 700 });
    expect(await dialog.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
  }
  await name.fill("Unsaved rename");
  const trigger = dialog.getByRole("button", { name: "Delete monitor" });
  await trigger.press("Enter");
  const confirmation = page.getByRole("dialog", { name: "Delete Checkout API?" });
  await expect(confirmation).toHaveAccessibleDescription(/checks, incidents and alerts/);
  await expect(confirmation.getByRole("button", { name: "Cancel" })).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(trigger).toBeFocused();
  await expect(name).toHaveValue("Unsaved rename");
  await trigger.press("Enter");
  await page.keyboard.press("Enter");
  await expect(trigger).toBeFocused();
  expect(deletes).toBe(0);
  await page.keyboard.press("Escape");
  await expect(page.getByRole("button", { name: "Settings for Checkout API" })).toBeFocused();
  await page.keyboard.press("Enter");
  await trigger.press("Enter");
  const remove = confirmation.getByRole("button", { name: "Permanently delete" });
  await remove.click();
  await expect(confirmation.getByRole("alert")).toHaveText("Try again later");
  await remove.click();
  await expect.poll(() => deletes).toBe(2);
  expect(reads).toBe(1);
  await expect(confirmation).toBeVisible();
  confirmed.resolve();
  await expect(page.getByText("No monitors yet")).toBeVisible();
  await expect(page.getByRole("button", { name: "Add monitor" })).toBeFocused();
  await expect.poll(() => reads).toBe(2);
});
