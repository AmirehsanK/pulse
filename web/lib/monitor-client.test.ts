import assert from "node:assert/strict";
import test from "node:test";
import { checks, createMonitor, incidents, monitors, updateMonitor } from "./fixtures.ts";
import { monitorClient as client, MonitorError } from "./monitor-client.ts";

const root = "/api/v1/monitors";
const { id } = monitors.healthy;
const one = root + "/" + id;

test("client uses relative monitor routes, supports cancellation and a bodyless delete", async (t) => {
  const signal = new AbortController().signal;
  const calls = t.mock.method(globalThis, "fetch", async (url: string, init: RequestInit) => {
    if (init.method === "DELETE") return new Response(null, { status: 204 });
    if (url.includes("/checks")) return Response.json(checks);
    if (url.includes("/incidents")) return Response.json(incidents);
    if (url === root && init.method === "GET") return Response.json([]);
    return Response.json(monitors.healthy);
  });
  assert.deepEqual(await client.list(signal), []);
  await client.create(createMonitor);
  await client.get(id);
  await client.update(id, updateMonitor);
  await client.pause(id);
  await client.resume(id);
  assert.deepEqual(await client.checks(id, { limit: 1, before: 49 }), checks);
  assert.deepEqual(await client.incidents(id), incidents);
  assert.equal(await client.remove(id), undefined);
  const sent = calls.mock.calls.map(({ arguments: [url, init] }) => [init?.method, url, init?.body]);
  assert.deepEqual(sent, [
    ["GET", root, undefined],
    ["POST", root, JSON.stringify(createMonitor)],
    ["GET", one, undefined],
    ["PATCH", one, JSON.stringify(updateMonitor)],
    ["POST", one + "/pause", undefined],
    ["POST", one + "/resume", undefined],
    ["GET", one + "/checks?limit=1&before=49", undefined],
    ["GET", one + "/incidents", undefined],
    ["DELETE", one, undefined],
  ]);
  assert.equal(calls.mock.calls[0]!.arguments[1]?.signal, signal);
});

test("validation and missing records keep the Go error message and status", async (t) => {
  const calls = t.mock.method(globalThis, "fetch", async () =>
    Response.json({ error: "invalid interval" }, { status: 400 }));
  await assert.rejects(client.update(id, { interval_seconds: 0 }), (e) =>
    e instanceof MonitorError && e.status === 400 && e.message === "invalid interval");
  calls.mock.mockImplementation(async () => Response.json({ error: "monitor not found" }, { status: 404 }));
  await assert.rejects(client.get(id), (e) =>
    e instanceof MonitorError && e.status === 404 && e.message === "monitor not found");
  calls.mock.mockImplementation(async () => new Response(null, { status: 204 }));
  await assert.rejects(client.list());
  calls.mock.mockImplementation(async () => Response.json([{}]));
  await assert.rejects(client.list());
});

test("malformed writes cannot replace a known reading", async (t) => {
  t.mock.method(globalThis, "fetch", async () => Response.json({ id }));
  await assert.rejects(client.create(createMonitor), /Invalid monitor response/);
  await assert.rejects(client.pause(id), /Invalid monitor response/);
  await assert.rejects(client.resume(id), /Invalid monitor response/);
});

test("history rejects invalid event dates and cursors that cannot advance", async (t) => {
  const calls = t.mock.method(globalThis, "fetch", async () =>
    Response.json([{ ...incidents[0], opened_at: "not a date" }]));
  await assert.rejects(client.incidents(id), /Invalid incident history/);
  calls.mock.mockImplementation(async () => Response.json({ ...checks, next_before: 48 }));
  await assert.rejects(client.checks(id, { before: 48 }), /Invalid check history/);
});

test("settings reject incomplete or mismatched responses and require 204 to confirm deletion", async (t) => {
  const calls = t.mock.method(globalThis, "fetch", async () => Response.json({ ...monitors.healthy, id: "other" }));
  await assert.rejects(client.update(id, updateMonitor), /Invalid monitor response/);
  await assert.rejects(client.get(id), /Invalid monitor response/);
  calls.mock.mockImplementation(async () => Response.json({ ...monitors.healthy, failure_threshold: undefined }));
  await assert.rejects(client.update(id, updateMonitor), /Invalid monitor response/);
  await assert.rejects(client.remove(id), /Deletion was not confirmed/);
});
