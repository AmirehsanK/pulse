import assert from "node:assert/strict";
import test from "node:test";
import { monitors } from "./fixtures.ts";
import { changedSettings, validateMonitor } from "./monitor-form.ts";

function validate(overrides: Record<string, string>) {
  const form = new FormData();
  const defaults = { name: " API ", url: "http://localhost:9000/health?q=1", interval_seconds: "2", timeout_seconds: "1" };
  for (const [key, value] of Object.entries({ ...defaults, ...overrides })) form.set(key, value);
  return validateMonitor(form);
}

test("create trims names, accepts HTTP(S) and leaves thresholds to Go", () => {
  for (const url of ["https://example.com", "http://localhost:9000/health?q=1"]) {
    assert.deepEqual(validate({ url }), { config: { name: "API", url, interval_seconds: 2, timeout_seconds: 1 } });
  }
});

test("reject malformed endpoints, credentials and fragments", () => {
  for (const url of ["", "/health", "ftp://example.com", "http:///a", "https://user@a", "http://a/#",
    "http://a:0", "http://a:65536", "https://a b", "http://a:"]) {
    const result = validate({ url });
    assert.ok("errors" in result && result.errors.url, url);
  }
});

test("timing fields require whole int32 seconds and a shorter timeout", () => {
  for (const value of ["", "0", "-1", "1.1", "1e2", "2147483648"]) {
    const result = validate({ interval_seconds: value, timeout_seconds: value });
    assert.ok("errors" in result && result.errors.interval_seconds && result.errors.timeout_seconds);
  }
  for (const timeout_seconds of ["2", "3"]) {
    const result = validate({ timeout_seconds, name: "  " });
    assert.ok("errors" in result && result.errors.timeout_seconds && result.errors.name);
  }
});

test("settings validate both HTTP status and failure threshold as whole numbers", () => {
  for (const value of ["", "0", "-1", "100.5", "2147483648"]) {
    const result = validate({ expected_status: value, failure_threshold: value });
    assert.ok("errors" in result && result.errors.expected_status && result.errors.failure_threshold);
  }
  for (const status of ["99", "600"]) {
    const result = validate({ expected_status: status });
    assert.ok("errors" in result && result.errors.expected_status);
  }
  for (const status of ["100", "599"]) {
    const result = validate({ expected_status: status, failure_threshold: "1" });
    assert.ok("config" in result);
    assert.equal(result.config.expected_status, Number(status));
    assert.equal(result.config.failure_threshold, 1);
  }
});

test("PATCH includes only changed settings, independent of new readings", () => {
  assert.deepEqual(changedSettings(monitors.healthy, monitors.outage), {});
  assert.deepEqual(changedSettings(monitors.healthy, {
    ...monitors.staleSuccess, name: "Renamed", expected_status: 204, failure_threshold: 1,
  }), { name: "Renamed", expected_status: 204, failure_threshold: 1 });
});
