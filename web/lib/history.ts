import type { CheckPage, IncidentHistory } from "./api";

type Check = CheckPage["checks"][number];
type Incident = IncidentHistory[number];

export function resultLabel(check: Check) {
  if (check.outcome === "timeout") return "Timeout";
  if (check.http_status === null) return "Transport error";
  return `HTTP ${check.http_status}`;
}

// The first failure may precede confirmation by several checks.
export function confirmedDuration(incident: Incident, asOf: Date) {
  const end = incident.resolved_at ? Date.parse(incident.resolved_at) : asOf.getTime();
  const elapsed = end - Date.parse(incident.opened_at);
  if (elapsed < 0 || !Number.isFinite(elapsed)) return "—";
  if (elapsed < 1000) return "<1s";
  const seconds = Math.floor(elapsed / 1000);
  const parts = [
    [Math.floor(seconds / 86400), "d"],
    [Math.floor(seconds / 3600) % 24, "h"],
    [Math.floor(seconds / 60) % 60, "m"],
    [seconds % 60, "s"],
  ];
  return parts.filter(([n]) => n).map(([n, unit]) => `${n}${unit}`).join(" ");
}

export function appendChecks(current: CheckPage, older: CheckPage): CheckPage {
  const seen = new Map(current.checks.map((check) => [check.job_id, check]));
  for (const check of older.checks) {
    if (!seen.has(check.job_id)) seen.set(check.job_id, check);
  }
  return { checks: [...seen.values()], next_before: older.next_before };
}
