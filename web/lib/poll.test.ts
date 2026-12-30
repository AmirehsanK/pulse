import assert from "node:assert/strict";
import test from "node:test";
import { createPoller, type Feed } from "./poll.ts";

test("slow requests never overlap, even on manual refresh, and timers stop on cleanup", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const pending = Promise.withResolvers<string>();
  const read = t.mock.fn(() => pending.promise);
  const poller = createPoller(read, () => {}, 100);
  const first = poller.refresh();
  await poller.refresh();
  t.mock.timers.tick(1000);
  assert.equal(read.mock.callCount(), 1);
  pending.resolve("first");
  await first;
  t.mock.timers.tick(99);
  assert.equal(read.mock.callCount(), 1);
  t.mock.timers.tick(1);
  assert.equal(read.mock.callCount(), 2);
  poller.stop();
  t.mock.timers.tick(1000);
  assert.equal(read.mock.callCount(), 2);
});

test("offline and disposal abort reads and ignore their late successes and failures", async () => {
  const pending = Array.from({ length: 3 }, () => Promise.withResolvers<number>());
  const signals: AbortSignal[] = [];
  const events: Feed<number>[] = [];
  const poller = createPoller((signal) => pending[signals.push(signal) - 1]!.promise,
    (state) => events.push(state));
  const obsolete = poller.refresh();
  poller.offline();
  assert.ok(signals[0]!.aborted);
  const latest = poller.refresh();
  pending[1]!.resolve(2);
  await latest;
  pending[0]!.resolve(1);
  await obsolete;
  assert.equal(events.at(-1)?.data, 2);
  const last = poller.refresh();
  poller.stop();
  assert.ok(signals[2]!.aborted);
  pending[2]!.reject(new Error("late failure"));
  await last;
  assert.deepEqual(events.map((e) => e.phase), ["refreshing", "offline", "refreshing", "ready", "refreshing"]);
});

test("a write supersedes a slow read and survives a failed follow-up refresh", async () => {
  const pending = Promise.withResolvers<number>();
  const events: Feed<number>[] = [];
  let reads = 0;
  const poller = createPoller(async () => {
    if (++reads === 1) return 1;
    if (reads === 2) return pending.promise;
    throw new Error("unavailable");
  }, (state) => events.push(state));
  await poller.refresh();
  const stamp = events.at(-1)?.refreshedAt;
  const obsolete = poller.refresh();
  poller.reconcile(() => 2, true);
  pending.resolve(1);
  await obsolete;
  assert.deepEqual(events.at(-1), { data: 2, refreshedAt: stamp, phase: "failed" });
  poller.reconcile(() => 3, false);
  assert.deepEqual(events.at(-1), { data: 3, refreshedAt: stamp, phase: "offline" });
  assert.equal(reads, 3);
  poller.stop();
});
