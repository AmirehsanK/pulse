import type { MonitorStatus } from "../lib/api";

const statusLabels = {
  unknown: "? Unknown",
  up: "✓ Up",
  degraded: "! Degraded",
  down: "↓ Down",
  paused: "Ⅱ Paused",
} satisfies Record<MonitorStatus, string>;

export function Status({ status }: { status: MonitorStatus }) {
  return <span className={`status ${status}`}>{statusLabels[status]}</span>;
}
