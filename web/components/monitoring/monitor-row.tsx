import type { ReactNode } from "react";
import type { Monitor } from "../../lib/api";
import { Field } from "../ui/field";
import { StatusBadge } from "../ui/status-badge";
import "./monitor-row.css";

export function Timestamp({ value }: { value: string }) {
  const utc = new Date(value).toISOString().slice(0, 19).replace("T", " ");
  return <time dir="ltr" dateTime={value}>{utc} UTC</time>;
}

export function MonitorRow({ monitor, heading: Heading = "h2", action }: {
  monitor: Monitor;
  action?: ReactNode;
  heading?: "h2" | "h3";
}) {
  return (
    <article className="panel reading">
      <div>
        <div className="reading-title">
          <Heading><bdi>{monitor.name}</bdi></Heading>
          <StatusBadge status={monitor.status} />
          {monitor.stale && <span className="overdue">Check overdue</span>}
          {action}
        </div>
        <Field label="Endpoint URL" textarea={{ rows: 2, dir: "ltr", value: monitor.url, readOnly: true }} />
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
