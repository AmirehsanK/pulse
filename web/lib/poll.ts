export type Feed<T> = {
  data?: T;
  refreshedAt?: Date;
  phase: "refreshing" | "ready" | "offline" | "failed";
};

// Schedule only after settlement. An aborted request can still finish parsing,
// so check ownership before publishing a result or scheduling another timer.
export function createPoller<T>(
  read: (signal: AbortSignal) => Promise<T>,
  publish: (state: Feed<T>) => void,
  interval = 10_000,
) {
  let timer: ReturnType<typeof setTimeout> | undefined;
  let active: AbortController | undefined;
  let last: Pick<Feed<T>, "data" | "refreshedAt"> = {};
  let stopped = false;

  function cancel() {
    clearTimeout(timer);
    active?.abort();
    active = undefined;
  }

  async function refresh() {
    if (stopped || active) return;
    clearTimeout(timer);
    const controller = new AbortController();
    active = controller;
    publish({ ...last, phase: "refreshing" });
    try {
      const data = await read(AbortSignal.any([controller.signal, AbortSignal.timeout(15_000)]));
      if (active !== controller) return;
      last = { data, refreshedAt: new Date() };
      publish({ ...last, phase: "ready" });
    } catch {
      if (active !== controller) return;
      publish({ ...last, phase: "failed" });
    }
    if (active !== controller) return;
    active = undefined;
    timer = setTimeout(refresh, interval);
  }

  return {
    refresh,
    // A confirmed write supersedes reads started before it. Keep the original
    // list timestamp until the full refresh succeeds.
    reconcile(update: (current: T) => T, online: boolean) {
      if (stopped || last.data === undefined) return;
      cancel();
      last = { ...last, data: update(last.data) };
      if (online) void refresh();
      else publish({ ...last, phase: "offline" });
    },
    offline() {
      if (stopped) return;
      cancel();
      publish({ ...last, phase: "offline" });
    },
    stop() {
      stopped = true;
      cancel();
    },
  };
}
