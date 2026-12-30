"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import type { Monitor } from "../../lib/api";
import { monitorClient } from "../../lib/monitor-client";
import { createPoller, type Feed } from "../../lib/poll";
import { Status } from "../status";

function Timestamp({ value }: { value: string }) {
  const utc = new Date(value).toISOString().slice(0, 19).replace("T", " ");
  return <time dateTime={value}>{utc} UTC</time>;
}

function Reading({ monitor }: { monitor: Monitor }) {
  return (
    <article className="panel reading">
      <div>
        <div className="reading-title">
          <h2><bdi>{monitor.name}</bdi></h2>
          <Status status={monitor.status} />
          {monitor.stale && <span className="overdue">Check overdue</span>}
        </div>
        <code dir="ltr">{monitor.url}</code>
      </div>
      <dl>
        <div>
          <dt>Last check</dt>
          <dd>{monitor.last_checked_at ? <Timestamp value={monitor.last_checked_at} /> : "—"}</dd>
        </div>
        <div><dt>HTTP status</dt><dd>{monitor.last_http_status ?? "—"}</dd></div>
        <div><dt>Latency</dt><dd>{monitor.latency_ms === null ? "—" : monitor.latency_ms + " ms"}</dd></div>
        <div><dt>Consecutive failures</dt><dd>{monitor.consecutive_failures}</dd></div>
      </dl>
    </article>
  );
}

export function MonitorFeed() {
  const [feed, setFeed] = useState<Feed<Monitor[]>>({ phase: "refreshing" });
  const refresh = useRef<() => void>(null);

  useEffect(() => {
    const poller = createPoller<Monitor[]>(monitorClient.list, setFeed);
    refresh.current = poller.refresh;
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
  const disconnected = phase === "offline" || phase === "failed";
  return (
    <div className="monitor-feed">
      <div className="feed-header">
        <h1>Monitors</h1>
        <p>Last successful refresh {refreshedAt ? <Timestamp value={refreshedAt.toISOString()} /> : "—"}</p>
        <button type="button" disabled={phase === "refreshing" || phase === "offline"}
          onClick={() => refresh.current?.()}>
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor"
            strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
            <path d="M20 5v6h-6M20 11a8 8 0 1 0-1.6 6" />
          </svg>
          {phase === "refreshing" ? "Refreshing…" : "Refresh"}
        </button>
      </div>
      <div role="status">
        {disconnected && (
          <p className="connection-note">
            {phase === "offline" ? "Browser offline. Refresh will resume when you reconnect."
              : "Refresh failed. Check the local Pulse API and database. Retrying automatically."}
            {data && " Showing the last successful results."}
          </p>
        )}
      </div>
      {data?.map((monitor) => <Reading key={monitor.id} monitor={monitor} />)}
      {data?.length === 0 && (
        <div className="panel empty-feed">
          <h2>No monitors yet</h2>
          <p>Create a monitor through the local API to see its checks here.</p>
        </div>
      )}
      <div className="feed-footer">
        <p>Refreshes every 10 seconds</p>
        <Link href="/">Explore sample snapshots <span aria-hidden="true">→</span></Link>
      </div>
    </div>
  );
}
