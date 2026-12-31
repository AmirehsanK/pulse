import { execFileSync } from "node:child_process";
import { expect, test } from "@playwright/test";

function compose(...args: string[]) {
  return execFileSync("docker", [
    "compose", "-p", "pulse-browser", "-f", "compose.demo.yaml", "-f", "compose.browser.yaml", ...args,
  ], { cwd: new URL("../../", import.meta.url), encoding: "utf8", timeout: 10_000 }).trim();
}

function mode(value: "ok" | "fail" | "timeout") {
  compose("exec", "-T", "web", "node", "target-mode.mjs", value);
}

// Stop before changing the fixture if the isolation checks fail.
test.describe.configure({ mode: "serial" });

test("only the dashboard is published and the demo owns its data and webhook", async ({ request }) => {
  const ids = compose("ps", "-q").split("\n");
  const containers = JSON.parse(execFileSync("docker", ["inspect", ...ids], { encoding: "utf8" }));
  const ports = [];
  const services = new Set<string>();
  for (const { HostConfig, Config } of containers) {
    ports.push(...Object.entries(HostConfig.PortBindings ?? {}));
    const service = Config.Labels["com.docker.compose.service"];
    services.add(service);
    if (service === "db") {
      expect(Object.keys(HostConfig.Tmpfs)).toContain("/var/lib/postgresql/data");
    }
    if (service === "api" || service === "worker") {
      expect(Config.Env).toContain("PULSE_ALLOWED_ORIGINS=http://127.0.0.1:9000");
    }
    if (service === "api") {
      expect(Config.Env).toContain("PULSE_DB_PORT=5432");
      expect(Config.Env).toContain("POSTGRES_PASSWORD=pulse-demo-only");
    }
    if (service === "notifier") {
      expect(Config.Env).toContain("PULSE_DISCORD_WEBHOOK_URL=http://127.0.0.1:9100/hook");
    }
  }
  expect(services).toEqual(new Set(["db", "api", "target", "worker", "notifier", "webhook", "web"]));
  expect(ports).toEqual([["3100/tcp", [{ HostIp: "127.0.0.1", HostPort: "3100" }]]]);
  expect(compose("exec", "-T", "db", "psql", "-U", "pulse", "-Atc", "SHOW listen_addresses")).toBe("127.0.0.1");
  expect((await request.put("/mode/ok")).status()).toBe(404);
  expect((await request.get("/messages")).status()).toBe(404);
  expect((await request.post("/hook")).status()).toBe(404);
  expect((await request.post("/internal/v1/checks/claim")).status()).toBe(404);
});

test("a browser observes success, failure, timeout and recovery via the worker", async ({ page, request, baseURL }) => {
  const api = "/api/v1/monitors";
  expect(await (await request.get(api)).json()).toEqual([]);
  await page.goto("/monitors");
  await page.getByRole("button", { name: "Add monitor" }).click();
  const form = page.getByRole("dialog");
  await form.getByLabel("Monitor name").fill("Compose fixture");
  await form.getByLabel("Endpoint URL").fill("http://127.0.0.1:9000/health");
  await form.getByLabel("Interval (seconds)").fill("3");
  await form.getByLabel("Timeout (seconds)").fill("1");
  const created = page.waitForResponse(r => r.url().endsWith(api) && r.request().method() === "POST");
  await form.getByRole("button", { name: "Create monitor" }).click();
  const response = await created;
  expect(response.status()).toBe(201);
  const { id } = await response.json();
  try {
    await page.getByRole("link", { name: /History/ }).click();
    const newest = page.getByRole("region", { name: "Recent checks" }).getByRole("listitem").first();
    await expect(newest).toContainText("Success · HTTP 200", { timeout: 20_000 });
    for (const [state, label] of [["fail", "Failure · HTTP 503"], ["timeout", "Timeout"], ["ok", "Success · HTTP 200"]] as const) {
      mode(state);
      await expect(newest).toContainText(label, { timeout: 20_000 });
    }
  } finally {
    mode("ok");
    expect((await request.delete(api + "/" + id, { headers: { Origin: baseURL! } })).status()).toBe(204);
  }
});
