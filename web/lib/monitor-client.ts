import type {
  CheckPage, CheckQuery, CreateMonitor, ErrorResponse, IncidentHistory, Monitor, UpdateMonitor,
} from "./api";

const root = "/api/v1/monitors";
const path = (id: string) => root + "/" + encodeURIComponent(id);

export class MonitorError extends Error {
  readonly status: number;
  constructor(status: number, response: ErrorResponse) {
    super(response.error);
    this.status = status;
  }
}

async function request<T>(url: string, method: string, signal?: AbortSignal, config?: UpdateMonitor): Promise<T> {
  const response = await fetch(url, {
    method, signal, mode: "same-origin", credentials: "omit", redirect: "error", cache: "no-store",
    headers: config ? { "Content-Type": "application/json" } : {},
    body: config && JSON.stringify(config),
  });
  if (response.status === 204 && method === "DELETE") return undefined as T;
  const value = await response.json();
  if (!response.ok) {
    throw new MonitorError(response.status, typeof value?.error === "string"
      ? value : { error: "Monitor request failed" });
  }
  if (method === "DELETE") throw new Error("Deletion was not confirmed");
  if (!value || typeof value !== "object") throw new Error("Missing monitor response");
  return value;
}

// Do not replace good readings with an incomplete or malformed success body.
function validReading(m: Monitor) {
  return m && typeof m.id === "string" && typeof m.name === "string" && typeof m.url === "string"
    && Number.isInteger(m.interval_seconds) && Number.isInteger(m.timeout_seconds)
    && Number.isInteger(m.expected_status) && Number.isInteger(m.failure_threshold)
    && typeof m.stale === "boolean" && Number.isInteger(m.consecutive_failures) && m.consecutive_failures >= 0
    && (m.last_checked_at === null || timestamp(m.last_checked_at))
    && (m.last_http_status === null || Number.isInteger(m.last_http_status))
    && (m.latency_ms === null || Number.isInteger(m.latency_ms))
    && ["unknown", "up", "degraded", "down", "paused"].includes(m.status);
}

function timestamp(value: unknown) {
  return typeof value === "string" && Number.isFinite(Date.parse(value));
}

async function write(url: string, signal?: AbortSignal, config?: CreateMonitor) {
  const result = await request<Monitor>(url, "POST", signal, config);
  if (!validReading(result)) throw new Error("Invalid monitor response");
  return result;
}

export const monitorClient = {
  async list(signal?: AbortSignal) {
    const records = await request<Monitor[]>(root, "GET", signal);
    if (!Array.isArray(records) || !records.every(validReading)) {
      throw new Error("Invalid monitor list");
    }
    return records;
  },
  async get(id: string, signal?: AbortSignal) {
    const monitor = await request<Monitor>(path(id), "GET", signal);
    if (!validReading(monitor) || monitor.id !== id) throw new Error("Invalid monitor response");
    return monitor;
  },
  create: (config: CreateMonitor, signal?: AbortSignal) => write(root, signal, config),
  async update(id: string, config: UpdateMonitor, signal?: AbortSignal) {
    const monitor = await request<Monitor>(path(id), "PATCH", signal, config);
    if (!validReading(monitor) || monitor.id !== id) throw new Error("Invalid monitor response");
    return monitor;
  },
  remove: (id: string, signal?: AbortSignal) => request<void>(path(id), "DELETE", signal),
  pause: (id: string, signal?: AbortSignal) => write(path(id) + "/pause", signal),
  resume: (id: string, signal?: AbortSignal) => write(path(id) + "/resume", signal),
  async incidents(id: string, signal?: AbortSignal) {
    const records = await request<IncidentHistory>(path(id) + "/incidents", "GET", signal);
    if (!Array.isArray(records) || !records.every((record) =>
      record && typeof record.id === "string" && typeof record.reason === "string"
      && timestamp(record.first_failure_at) && timestamp(record.opened_at)
      && (record.resolved_at === null || timestamp(record.resolved_at)))) {
      throw new Error("Invalid incident history");
    }
    return records;
  },
  async checks(id: string, query: CheckQuery = {}, signal?: AbortSignal) {
    const params = new URLSearchParams();
    if (query.limit !== undefined) params.set("limit", String(query.limit));
    if (query.before !== undefined) params.set("before", String(query.before));
    const page = await request<CheckPage>(path(id) + "/checks" + (params.size ? "?" + params : ""), "GET", signal);
    const cursor = page.next_before;
    if ((cursor !== null && (!Number.isSafeInteger(cursor) || cursor <= 0 || cursor >= (query.before ?? Infinity)))
      || !Array.isArray(page.checks) || !page.checks.every((check) =>
        check && Number.isSafeInteger(check.job_id) && timestamp(check.checked_at)
        && ["success", "failure", "timeout"].includes(check.outcome)
        && (check.http_status === null || Number.isInteger(check.http_status))
        && (check.latency_ms === null || Number.isInteger(check.latency_ms))
        && (check.error_message === null || typeof check.error_message === "string"))) {
      throw new Error("Invalid check history");
    }
    return page;
  },
};
