import assert from "node:assert/strict";
import test from "node:test";
import { forwardMonitor } from "./monitor-proxy.ts";
import { monitors } from "./fixtures.ts";

const host = "127.0.0.1:3000";
const origin = "http://" + host;
const base = "/api/v1/monitors";
const one = base + "/" + monitors.healthy.id;

function req(method: string, route: string, headers = {}, body?: string) {
  return new Request(origin + route, {
    method, body,
    headers: { host, origin, "content-type": "application/json", ...headers },
  });
}

test("only documented paths, verbs, pagination and local writes reach the API", async (t) => {
  const calls = t.mock.method(globalThis, "fetch", async () => Response.json([]));
  for (const [request, status] of [
    [req("GET", "/internal/v1/checks/claim"), 404],
    [req("POST", "/internal/v1/notifications/claim"), 404],
    [req("GET", "/health"), 404],
    [req("GET", base + "/https://example.org"), 404],
    [req("GET", one + "%2fchecks"), 404],
    [req("GET", one + "/checks/extra"), 404],
    [req("GET", base + "?url=http://example.org"), 400],
    [req("GET", one + "/incidents?before=1"), 400],
    [req("GET", one + "/checks?limit=1&limit=2"), 400],
    [req("GET", one + "/checks?limit=101"), 400],
    [req("GET", one + "/checks?before=0"), 400],
    [req("GET", one + "/checks?before=9223372036854775808"), 400],
    [req("GET", one + "/checks?target=other"), 400],
    [req("HEAD", base), 405],
    [req("DELETE", base), 405],
    [req("POST", one), 405],
    [req("PATCH", one + "/checks"), 405],
    [req("GET", one + "/pause"), 405],
    [req("POST", base, { origin: "http://example.org", "x-forwarded-host": "example.org" }), 403],
    [req("PATCH", one, { origin: "http://127.0.0.1:4000" }), 403],
    [req("DELETE", one, { origin: "null" }), 403],
    [req("POST", one + "/resume", { "sec-fetch-site": "cross-site" }), 403],
    [req("POST", one + "/pause", { origin: "http://other", host: "other" }), 403],
    [req("POST", base, { "content-type": "text/plain" }), 415],
    [req("PATCH", one, {}, "x".repeat(16385)), 413],
  ] as const) {
    assert.equal((await forwardMonitor(request)).status, status, request.url);
  }
  const missing = req("DELETE", one);
  missing.headers.delete("origin");
  assert.equal((await forwardMonitor(missing)).status, 403);
  assert.equal(calls.mock.callCount(), 0);
});

test("forward only JSON to fixed loopback, without cookies, authorization or upstream headers", async (t) => {
  const body = JSON.stringify({ name: "Checkout" });
  const calls = t.mock.method(globalThis, "fetch", async () =>
    Response.json(monitors.healthy, { status: 201, headers: { "Set-Cookie": "test=1", Location: one } }));
  const result = await forwardMonitor(req("POST", base, {
    cookie: "session=private", authorization: "private", "x-forwarded-host": "other",
  }, body));
  const [url, options] = calls.mock.calls[0]!.arguments;
  assert.equal(String(url), "http://127.0.0.1:8080" + base);
  assert.ok(options?.body instanceof ArrayBuffer);
  assert.equal(options.method, "POST");
  assert.equal(options.redirect, "error");
  assert.equal(options.cache, "no-store");
  assert.deepEqual(options.headers, { "Content-Type": "application/json" });
  assert.equal(new TextDecoder().decode(options.body), body);
  assert.equal(result.status, 201);
  assert.equal(result.headers.get("location"), one);
  assert.equal(result.headers.get("set-cookie"), null);
  assert.equal(result.headers.get("cache-control"), "no-store");
  assert.deepEqual(await result.json(), monitors.healthy);
});

test("pagination is preserved, redirects and private error details stay upstream", async (t) => {
  const route = one + "/checks?limit=50&before=11";
  const calls = t.mock.method(globalThis, "fetch", async () => Response.redirect("http://example.org"));
  const result = await forwardMonitor(req("GET", route));
  assert.equal(String(calls.mock.calls[0]!.arguments[0]), "http://127.0.0.1:8080" + route);
  assert.equal(result.status, 502);
  assert.equal(result.headers.get("location"), null);
  calls.mock.mockImplementation(async () => { throw new Error("private diagnostic"); });
  const failure = await forwardMonitor(req("GET", base));
  assert.equal(failure.status, 502);
  assert.deepEqual(await failure.json(), { error: "Pulse API unavailable" });
});
