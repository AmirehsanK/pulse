import assert from "node:assert/strict";
import test from "node:test";
import { checks, incidents } from "./fixtures.ts";
import { appendChecks, confirmedDuration, resultLabel } from "./history.ts";

test("confirmed duration excludes the first two failed checks and stops at recovery", () => {
  const incident = incidents[0]!;
  const open = { ...incident, resolved_at: null };
  const asOf = new Date("2026-01-01T12:02:00Z");
  assert.equal(confirmedDuration(open, asOf), "30s");
  assert.equal(confirmedDuration(open, new Date("2026-01-02T13:02:32Z")), "1d 1h 1m 2s");
  assert.equal(confirmedDuration(incident, new Date("2026-01-03T00:00:00Z")), "1m");
  assert.equal(confirmedDuration(open, new Date("2026-01-01T12:00:00Z")), "—");
});

test("a timeout, a transport failure and an HTTP response are different observations", () => {
  const timeout = checks.checks[0]!;
  assert.equal(resultLabel(timeout), "Timeout");
  assert.equal(resultLabel({ ...timeout, outcome: "failure" }), "Transport error");
  assert.equal(resultLabel({ ...timeout, outcome: "failure", http_status: 503 }), "HTTP 503");
});

test("pagination merges overlapping job IDs once and honors the final null cursor", () => {
  const first = checks.checks[0]!;
  const page = appendChecks({ checks: [first], next_before: first.job_id }, {
    checks: [first, { ...first, job_id: 47 }], next_before: null,
  });
  assert.deepEqual(page.checks.map((check) => check.job_id), [48, 47]);
  assert.equal(page.next_before, null);
});
