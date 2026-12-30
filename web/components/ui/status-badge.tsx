import type { MonitorStatus } from "../../lib/api";

const states = {
  unknown: ["?", "Unknown", "نامشخص"],
  up: ["✓", "Up", "فعال"],
  degraded: ["!", "Degraded", "اختلال"],
  down: ["↓", "Down", "قطع"],
  paused: ["Ⅱ", "Paused", "متوقف"],
} satisfies Record<MonitorStatus, [string, string, string]>;

export function StatusBadge({ status, persian = false }: { status: MonitorStatus; persian?: boolean }) {
  const [icon, english, farsi] = states[status];
  return (
    <span className={`status ${status}`}>
      <span aria-hidden="true">{icon}</span> {persian ? farsi : english}
    </span>
  );
}
