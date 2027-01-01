import assert from "node:assert/strict";
import test from "node:test";

import type { CheckPage, IncidentHistory, MonitorStatus } from "./api";
import { checks, createMonitor, incidents, monitors, updateMonitor } from "./fixtures.ts";

test("create and patch allow the server to supply defaults", () => {
  const { name, url } = monitors.neverChecked;
  assert.deepEqual(createMonitor, { name, url });
  assert.deepEqual(updateMonitor, { interval_seconds: 45 });
});

test("the examples cover every monitor status", () => {
  const states = {
    unknown: monitors.neverChecked,
    up: monitors.healthy,
    degraded: monitors.timeout,
    down: monitors.outage,
    paused: monitors.paused,
  } satisfies Record<MonitorStatus, unknown>;

  for (const [status, monitor] of Object.entries(states)) {
    assert.equal(monitor.status, status);
  }
});

test("a new monitor has no observation", () => {
  const monitor = monitors.neverChecked;
  assert.equal(monitor.last_checked_at, null);
  assert.equal(monitor.last_http_status, null);
  assert.equal(monitor.latency_ms, null);
  assert.equal(monitor.stale, false);
  assert.deepEqual(monitors.overdueFirstCheck, { ...monitor, stale: true });
});

test("a timeout counts as a failure without an HTTP status", () => {
  const monitor = monitors.timeout;
  assert.ok(monitor.last_checked_at);
  assert.equal(monitor.last_http_status, null);
  assert.equal(monitor.consecutive_failures, 1);
  assert.equal(checks.checks[0]?.outcome, "timeout");
  assert.equal(checks.checks[0]?.http_status, null);
});

test("staleness preserves the last successful observation", () => {
  assert.deepEqual(monitors.staleSuccess, { ...monitors.healthy, stale: true });
});

test("history supports an open incident and a nullable page cursor", () => {
  const [incident] = incidents;
  assert.ok(incident);
  assert.equal(incident.id, monitors.outage.active_incident_id);
  assert.equal(incident.monitor_id, monitors.outage.id);
  assert.ok(incident.resolved_at);
  const open: IncidentHistory = [{ ...incident, resolved_at: null }];
  assert.equal(open[0]?.resolved_at, null);

  const first = checks.checks[0];
  assert.ok(first);
  const page: CheckPage = { ...checks, next_before: first.job_id };
  assert.equal(typeof page.next_before, "number");
  assert.equal(checks.next_before, null);
});
