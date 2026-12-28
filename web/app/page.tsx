"use client";

import { useState } from "react";
import type { MonitorStatus } from "../lib/api";
import { monitors } from "../lib/fixtures";

const statusLabels = {
  unknown: "? Unknown",
  up: "✓ Up",
  degraded: "! Degraded",
  down: "↓ Down",
  paused: "Ⅱ Paused",
} satisfies Record<MonitorStatus, string>;

const snapshots = [
  {
    label: "Never checked",
    monitor: monitors.neverChecked,
    note: "The first check is pending. No response or latency has been recorded.",
  },
  {
    label: "Timeout",
    monitor: monitors.timeout,
    note: "The request timed out. This counts as one failure, with no HTTP status.",
  },
  {
    label: "Stale success",
    monitor: monitors.staleSuccess,
    note: "The last check succeeded, but the next check is overdue. The last known status stays Up.",
  },
] as const;

export default function Home() {
  const [selected, select] = useState<(typeof snapshots)[number]>(snapshots[0]);
  const { monitor, note } = selected;
  const pathStart = monitor.url.lastIndexOf("/");
  return (
    <>
      <header>
        <div className="wrap">
          <strong>
            <svg width="35" height="32" viewBox="0 0 35 32" aria-hidden="true">
              <path d="M2 16h8l5-13 6 26 5-13h7" fill="none" stroke="#214fd5" strokeWidth="3" strokeLinejoin="round" />
            </svg>
            Pulse
          </strong>
          <a href="https://github.com/AmirehsanK/pulse/blob/main/contracts/openapi.yaml">
            OpenAPI contract <span aria-hidden="true">↗</span>
          </a>
        </div>
      </header>
      <main className="wrap">
        <h1>Monitor snapshots</h1>
        <p>Explore sample responses from the Pulse API. These examples use fixed data.</p>
        <div className="preview">
          <div role="group" aria-label="Sample response">
            {snapshots.map((snapshot) => (
              <button
                key={snapshot.label}
                aria-pressed={selected === snapshot}
                onClick={() => select(snapshot)}
              >
                {snapshot.label}
              </button>
            ))}
          </div>
          <article>
            <div aria-live="polite" aria-atomic="true">
              <div className="summary">
                <h2>{monitor.name}</h2>
                <span className={monitor.status}>
                  {statusLabels[monitor.status]}
                </span>
              </div>
              <code>
                {monitor.url.slice(0, pathStart)}
                <wbr />
                {monitor.url.slice(pathStart)}
              </code>
              <dl>
                <div>
                  <dt>Last check</dt>
                  <dd>{monitor.last_checked_at?.replace("T", " ").replace("Z", " UTC") ?? "—"}</dd>
                </div>
                <div>
                  <dt>HTTP status</dt>
                  <dd>{monitor.last_http_status ?? "—"}</dd>
                </div>
                <div>
                  <dt>Latency</dt>
                  <dd>{monitor.latency_ms === null ? "—" : `${monitor.latency_ms} ms`}</dd>
                </div>
              </dl>
              <p>{note}</p>
            </div>
            <details>
              <summary>View response JSON</summary>
              <pre>{JSON.stringify(monitor, null, 2)}</pre>
            </details>
          </article>
        </div>
      </main>
    </>
  );
}
