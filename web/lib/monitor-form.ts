import type { CreateMonitor } from "./api";

export type Errors = Partial<Record<"name" | "url" | "interval_seconds" | "timeout_seconds", string>>;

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
  const seconds = (key: string) => /^\d+$/.test(text(key)) ? Number(text(key)) : NaN;
  const interval = seconds("interval_seconds");
  const timeout = seconds("timeout_seconds");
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
  if (Object.keys(errors).length) return { errors };
  return { config: { name, url, interval_seconds: interval, timeout_seconds: timeout } };
}
