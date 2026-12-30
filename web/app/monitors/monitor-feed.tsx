"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import type { Monitor, MonitorStatus } from "../../lib/api";
import { monitorClient, MonitorError } from "../../lib/monitor-client";
import { createPoller, type Feed } from "../../lib/poll";
import { MonitorRow, Timestamp } from "../../components/monitoring/monitor-row";
import { Button } from "../../components/ui/button";
import { Field } from "../../components/ui/field";
import { CreateDialog } from "./create-dialog";

const filters = ["all", "up", "degraded", "down", "unknown", "paused"] as const;
type Filter = MonitorStatus | "all";

export function MonitorFeed() {
  const [feed, setFeed] = useState<Feed<Monitor[]>>({ phase: "refreshing" });
  const poll = useRef<ReturnType<typeof createPoller<Monitor[]>>>(null);
  const [creating, setCreating] = useState(false);
  const [pending, setPending] = useState<string>();
  const [failure, setFailure] = useState("");
  const [notice, setNotice] = useState("");
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<Filter>("all");

  useEffect(() => {
    const poller = createPoller<Monitor[]>(monitorClient.list, setFeed);
    poll.current = poller;
    window.addEventListener("offline", poller.offline);
    window.addEventListener("online", poller.refresh);
    if (navigator.onLine) void poller.refresh();
    else poller.offline();
    return () => {
      poller.stop();
      window.removeEventListener("offline", poller.offline);
      window.removeEventListener("online", poller.refresh);
    };
  }, []);

  const { phase, data, refreshedAt } = feed;
  const offline = phase === "offline";
  const search = query.trim().toLowerCase();
  const matches = data?.filter((m) =>
    m.name.toLowerCase().includes(search) || m.url.toLowerCase().includes(search)) ?? [];
  const counts: Record<Filter, number> = {
    all: matches.length, up: 0, degraded: 0, down: 0, unknown: 0, paused: 0,
  };
  for (const monitor of matches) counts[monitor.status]++;
  const visible = filter === "all" ? matches : matches.filter((m) => m.status === filter);

  function reset() {
    setQuery("");
    setFilter("all");
  }

  function accept(monitor: Monitor) {
    poll.current?.reconcile((records) => records.some((m) => m.id === monitor.id)
      ? records.map((m) => m.id === monitor.id ? monitor : m)
      : [monitor, ...records], navigator.onLine);
    setFailure("");
    setNotice(`${monitor.name} is now ${monitor.status}.`);
  }

  async function toggle(monitor: Monitor) {
    const action = monitor.status === "paused" ? "resume" : "pause";
    setPending(monitor.id);
    setFailure("");
    setNotice("");
    try {
      accept(await monitorClient[action](monitor.id));
    } catch (error) {
      const reason = error instanceof MonitorError ? error.message : "Refresh to confirm its current state.";
      setFailure(`Could not ${action} ${monitor.name}. ${reason}`);
    } finally {
      setPending(undefined);
    }
  }

  return (
    <div className="monitor-feed">
      <div className="feed-header">
        <div>
          <h1>Monitors</h1>
          <p>Last successful refresh {refreshedAt ? <Timestamp value={refreshedAt.toISOString()} /> : "—"}</p>
        </div>
        <div className="actions">
          <Button secondary busy={phase === "refreshing"} disabled={offline} onClick={() => poll.current?.refresh()}>
            <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor"
              strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <path d="M20 5v6h-6M20 11a8 8 0 1 0-1.6 6" />
            </svg>
            {phase === "refreshing" ? "Refreshing…" : "Refresh"}
          </Button>
          <Button disabled={!data || offline || !!pending} onClick={() => setCreating(true)}>
            <span aria-hidden="true">+</span> Add monitor
          </Button>
        </div>
      </div>
      {creating && <CreateDialog offline={offline} onClose={() => setCreating(false)}
        onCreated={(monitor) => { reset(); accept(monitor); }} />}
      <div role="status">
        {phase === "refreshing" && !data && <p>Loading monitors…</p>}
        {(offline || phase === "failed") && (
          <p className="connection-note">
            {offline ? "Browser offline. Refresh will resume when you reconnect."
              : "Refresh failed. Check the local Pulse API and database. Retrying automatically."}
            {data && " Showing the last successful results."}
          </p>
        )}
      </div>
      <div role="alert">{failure}</div>
      <div className="visually-hidden" aria-live="polite">{notice}</div>
      {data && data.length > 0 && (
        <>
          <div className="filter-bar">
            <Field label="Search monitors" input={{ type: "search", value: query, placeholder: "Name or URL",
              onChange: (event) => setQuery(event.target.value) }} />
            <div className="filters" role="group" aria-label="Filter by status">
              {filters.map((status) => (
                <button key={status} type="button" aria-pressed={status === filter} onClick={() => setFilter(status)}>
                  {status} <span>{counts[status]}</span>
                </button>
              ))}
            </div>
          </div>
          <p className="result-count" aria-live="polite">
            Showing {visible.length} of {data.length} {data.length === 1 ? "monitor" : "monitors"}
          </p>
          {visible.map((monitor) => (
            <MonitorRow key={monitor.id} monitor={monitor} action={
              <Button secondary busy={pending === monitor.id} disabled={offline || !!pending}
                aria-label={`${monitor.status === "paused" ? "Resume" : "Pause"} ${monitor.name}`}
                onClick={() => toggle(monitor)}>
                {pending === monitor.id ? "Saving…" : monitor.status === "paused" ? "Resume" : "Pause"}
              </Button>
            } />
          ))}
          {!visible.length && (
            <div className="panel empty-feed">
              <h2>No matching monitors</h2>
              <Button secondary onClick={reset}>Clear filters</Button>
            </div>
          )}
        </>
      )}
      {data?.length === 0 && (
        <div className="panel empty-feed">
          <h2>No monitors yet</h2>
          <p>Choose Add monitor to start checking a trusted endpoint.</p>
        </div>
      )}
      <div className="feed-footer">
        <p>Refreshes every 10 seconds</p>
        <Link href="/">Explore sample snapshots <span aria-hidden="true">→</span></Link>
      </div>
    </div>
  );
}
