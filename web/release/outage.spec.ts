import { execFileSync } from "node:child_process";
import { expect, test } from "@playwright/test";

const api = "/api/v1/monitors";
const sequence = [
  [200, "Up"], [503, "Degraded"], [503, "Degraded"],
  [503, "Down"], [503, "Down"], [200, "Up"],
] as const;

function fixture(action: "fail" | "ok" | "replay" | "verify") {
  const args = action === "fail" || action === "ok"
    ? ["web", "node", "target-mode.mjs", action]
    : ["-e", "PULSE_BROWSER_OUTAGE=" + action, "api", "outage.test", "-test.run=^TestBrowserOutage$", "-test.v", "-test.timeout=25s"];
  // Never print raw command output, which can include connection details.
  try {
    const output = execFileSync("docker", ["compose", "exec", "-T", ...args], {
      encoding: "utf8", stdio: "pipe", timeout: 30_000,
    });
    if (action === "replay" && !output.includes("replayed job")) throw new Error();
    if (action === "verify" && !output.includes("2 confirmed stub deliveries")) throw new Error();
  } catch {
    throw new Error(`Demo helper failed during ${action}. Check the release project diagnostics.`);
  }
}

test("dashboard outage, replay and recovery", async ({ page, request }) => {
  expect(process.env.COMPOSE_PROJECT_NAME).toMatch(/^pulse-release-\d+$/);
  expect(await (await request.get(api)).json()).toEqual([]);
  const button = (name: string) => page.getByRole("button", { name, exact: true });
  const row = page.getByRole("article").filter({ hasText: "Checkout API" });
  const refresh = button("Refresh");

  await page.goto("/monitors");
  await button("Add monitor").click();
  const form = page.getByRole("dialog");
  await form.getByLabel("Monitor name").fill("Checkout API");
  await form.getByLabel("Endpoint URL").fill("http://127.0.0.1:9000/health");
  await form.getByLabel("Interval (seconds)").fill("6");
  await form.getByLabel("Timeout (seconds)").fill("2");
  await button("Create monitor").click();
  await expect(row).toBeVisible();

  // Match a new observation, even when adjacent checks have identical states.
  const times: string[] = [];
  for (const [index, [code, status]] of sequence.entries()) {
    await test.step(`Check ${index + 1} — HTTP ${code}, ${status}`, async () => {
      await expect.poll(async () => {
        await refresh.click();
        await expect(refresh).toBeEnabled();
        const time = await row.evaluate(el => el.querySelector("time")?.dateTime);
        return !!time && !times.includes(time);
      }, { timeout: 15_000, intervals: [300, 500] }).toBe(true);
      times.push((await row.locator("time").getAttribute("datetime"))!);
      await expect(row.locator("dd").nth(1)).toHaveText(String(code));
      await expect(row.locator(".status")).toContainText(status);
      console.log(`Check ${index + 1} — HTTP ${code}, ${status}`);
      if (index === 0) fixture("fail");
      if (index === 3) {
        fixture("replay");
        await page.getByRole("link", { name: "History for Checkout API" }).click();
        await expect(page.getByText("Open", { exact: true })).toBeVisible();
        await page.getByRole("link", { name: /All monitors/ }).click();
      }
      if (index === 4) fixture("ok");
    });
  }

  // Freeze scheduling before counting results. Resume requests a new check.
  await button("Pause Checkout API").click();
  await expect(row.locator(".status")).toContainText("Paused");
  fixture("verify");
  console.log("6 unique checks, 1 resolved incident, 2 queued alerts, 2 confirmed stub deliveries");

  await page.getByRole("link", { name: "History for Checkout API" }).click();
  const timeline = page.getByRole("region", { name: "Incident timeline" });
  await expect(timeline.getByRole("article")).toHaveCount(1);
  await expect(timeline.getByText("Resolved", { exact: true })).toBeVisible();
  const events = timeline.getByRole("listitem");
  await expect(events).toHaveText([/^First failure /, /^Incident opened /, /^Recovered /]);
  for (const [i, check] of [1, 3, 5].entries()) {
    await expect(events.nth(i).locator("time")).toHaveAttribute("datetime", times[check]!);
  }
  const checks = page.getByRole("region", { name: "Recent checks" }).getByRole("listitem");
  await expect(checks).toHaveCount(6);
  for (const [i, time] of times.entries()) {
    await expect(checks.nth(5 - i).locator("time")).toHaveAttribute("datetime", time);
  }

  await test.step("A failed history refresh preserves the last successful readings", async () => {
    const readings = await checks.allTextContents();
    const incident = await timeline.textContent();
    await page.route(api + "/*/checks?*", route => route.abort("failed"), { times: 1 });
    await refresh.click();
    await expect(page.getByRole("status")).toContainText("Showing the last successful update");
    await expect(checks).toHaveText(readings);
    expect(await timeline.textContent()).toEqual(incident);
    await refresh.click();
    await expect(page.getByRole("status")).toBeEmpty();
  });

  await page.getByRole("link", { name: /All monitors/ }).click();
  await button("Resume Checkout API").click();
  await expect(button("Pause Checkout API")).toBeEnabled();
  await button("Settings for Checkout API").click();
  await form.getByLabel("Monitor name").fill("Recovered API");
  await button("Save changes").click();
  await button("Settings for Recovered API").click();
  await button("Delete monitor").click();
  const confirmation = page.getByRole("dialog", { name: "Delete Recovered API?" });
  await confirmation.getByRole("button", { name: "Permanently delete" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.getByRole("article")).toHaveCount(0);
  expect(await (await request.get(api)).json()).toEqual([]);
});
