import type { CreateMonitor, Monitor, UpdateMonitor } from "./api";

export type Errors = Partial<Record<keyof UpdateMonitor, string>>;

function validEndpoint(value: string) {
  if (!/^https?:\/\/[^/]/i.test(value) || /[\s#\\]/.test(value)) return false;
  const authority = value.split("/")[2]!.split("?")[0]!;
  if (authority.includes("@") || authority.endsWith(":")) return false;
  const url = URL.parse(value);
  return url && url.hostname && url.port !== "0";
}

export function validateMonitor(form: FormData): { errors: Errors } | { config: CreateMonitor } {
  const text = (key: string) => String(form.get(key) ?? "").trim();
  const name = text("name");
  const url = text("url");
  const integer = (key: string) => /^\d+$/.test(text(key)) ? Number(text(key)) : NaN;
  const interval = integer("interval_seconds");
  const timeout = integer("timeout_seconds");
  const errors: Errors = {};
  if (!name) errors.name = "Enter a monitor name.";
  if (!validEndpoint(url)) errors.url = "Enter a full HTTP or HTTPS URL without credentials or a fragment.";
  if (!(interval >= 2 && interval <= 2147483647)) {
    errors.interval_seconds = "Enter a whole number from 2 to 2147483647.";
  }
  if (!(timeout >= 1 && timeout <= 2147483647)) {
    errors.timeout_seconds = "Enter a positive whole number of seconds within the interval.";
  } else if (timeout >= interval && !errors.interval_seconds) {
    errors.timeout_seconds = "Use a timeout shorter than the check interval.";
  }
  const config: CreateMonitor = { name, url, interval_seconds: interval, timeout_seconds: timeout };
  // Creation leaves these defaults to Go. Settings always includes both fields.
  if (form.has("expected_status")) {
    config.expected_status = integer("expected_status");
    if (!(config.expected_status >= 100 && config.expected_status <= 599)) {
      errors.expected_status = "Enter an HTTP status from 100 to 599.";
    }
  }
  if (form.has("failure_threshold")) {
    config.failure_threshold = integer("failure_threshold");
    if (!(config.failure_threshold >= 1 && config.failure_threshold <= 2147483647)) {
      errors.failure_threshold = "Enter a positive whole number up to 2147483647.";
    }
  }
  if (Object.keys(errors).length) return { errors };
  return { config };
}

// Only configuration fields participate in conflict detection. New readings
// and status transitions should never invalidate a draft.
export function changedSettings(saved: Monitor, next: CreateMonitor): UpdateMonitor {
  const fields = ["name", "url", "interval_seconds", "timeout_seconds", "expected_status", "failure_threshold"] as const;
  return Object.fromEntries(fields.filter((key) => next[key] !== undefined && saved[key] !== next[key])
    .map((key) => [key, next[key]]));
}
