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
  if (!value || typeof value !== "object") throw new Error("Missing monitor response");
  return value;
}

// Do not replace good readings with an incomplete or malformed success body.
function validReading(m: Monitor) {
  return m && typeof m.id === "string" && typeof m.name === "string" && typeof m.url === "string"
    && typeof m.stale === "boolean" && Number.isInteger(m.consecutive_failures) && m.consecutive_failures >= 0
    && (m.last_checked_at === null ||
      (typeof m.last_checked_at === "string" && Number.isFinite(Date.parse(m.last_checked_at))))
    && (m.last_http_status === null || Number.isInteger(m.last_http_status))
    && (m.latency_ms === null || Number.isInteger(m.latency_ms))
    && ["unknown", "up", "degraded", "down", "paused"].includes(m.status);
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
  get: (id: string, signal?: AbortSignal) => request<Monitor>(path(id), "GET", signal),
  create: (config: CreateMonitor, signal?: AbortSignal) => write(root, signal, config),
  update: (id: string, config: UpdateMonitor, signal?: AbortSignal) =>
    request<Monitor>(path(id), "PATCH", signal, config),
  remove: (id: string, signal?: AbortSignal) => request<void>(path(id), "DELETE", signal),
  pause: (id: string, signal?: AbortSignal) => write(path(id) + "/pause", signal),
  resume: (id: string, signal?: AbortSignal) => write(path(id) + "/resume", signal),
  incidents: (id: string, signal?: AbortSignal) =>
    request<IncidentHistory>(path(id) + "/incidents", "GET", signal),
  checks(id: string, query: CheckQuery = {}, signal?: AbortSignal) {
    const params = new URLSearchParams();
    if (query.limit !== undefined) params.set("limit", String(query.limit));
    if (query.before !== undefined) params.set("before", String(query.before));
    return request<CheckPage>(path(id) + "/checks" + (params.size ? "?" + params : ""), "GET", signal);
  },
};
