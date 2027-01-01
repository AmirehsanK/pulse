// Generated from contracts/openapi.yaml by npm run api:generate. Do not edit.

import type { CheckPage, CreateMonitor, IncidentHistory, Monitor, UpdateMonitor } from "./api";

export const createMonitor = {
  "name": "Checkout API",
  "url": "https://checkout.example.com/health"
} satisfies CreateMonitor;

export const updateMonitor = {
  "interval_seconds": 45
} satisfies UpdateMonitor;

export const monitors = {
  "neverChecked": {
    "id": "a171cd2b-f496-4901-afcc-7573a21c5b40",
    "name": "Checkout API",
    "url": "https://checkout.example.com/health",
    "interval_seconds": 30,
    "timeout_seconds": 5,
    "expected_status": 200,
    "failure_threshold": 3,
    "status": "unknown",
    "consecutive_failures": 0,
    "last_checked_at": null,
    "last_http_status": null,
    "latency_ms": null,
    "active_incident_id": null,
    "stale": false
  },
  "overdueFirstCheck": {
    "id": "a171cd2b-f496-4901-afcc-7573a21c5b40",
    "name": "Checkout API",
    "url": "https://checkout.example.com/health",
    "interval_seconds": 30,
    "timeout_seconds": 5,
    "expected_status": 200,
    "failure_threshold": 3,
    "status": "unknown",
    "consecutive_failures": 0,
    "last_checked_at": null,
    "last_http_status": null,
    "latency_ms": null,
    "active_incident_id": null,
    "stale": true
  },
  "healthy": {
    "id": "a171cd2b-f496-4901-afcc-7573a21c5b40",
    "name": "Checkout API",
    "url": "https://checkout.example.com/health",
    "interval_seconds": 30,
    "timeout_seconds": 5,
    "expected_status": 200,
    "failure_threshold": 3,
    "status": "up",
    "consecutive_failures": 0,
    "last_checked_at": "2026-01-01T12:01:30Z",
    "last_http_status": 200,
    "latency_ms": 42,
    "active_incident_id": null,
    "stale": false
  },
  "staleSuccess": {
    "id": "a171cd2b-f496-4901-afcc-7573a21c5b40",
    "name": "Checkout API",
    "url": "https://checkout.example.com/health",
    "interval_seconds": 30,
    "timeout_seconds": 5,
    "expected_status": 200,
    "failure_threshold": 3,
    "status": "up",
    "consecutive_failures": 0,
    "last_checked_at": "2026-01-01T12:01:30Z",
    "last_http_status": 200,
    "latency_ms": 42,
    "active_incident_id": null,
    "stale": true
  },
  "timeout": {
    "id": "a171cd2b-f496-4901-afcc-7573a21c5b40",
    "name": "Checkout API",
    "url": "https://checkout.example.com/health",
    "interval_seconds": 30,
    "timeout_seconds": 5,
    "expected_status": 200,
    "failure_threshold": 3,
    "status": "degraded",
    "consecutive_failures": 1,
    "last_checked_at": "2026-01-01T12:01:30Z",
    "last_http_status": null,
    "latency_ms": null,
    "active_incident_id": null,
    "stale": false
  },
  "outage": {
    "id": "a171cd2b-f496-4901-afcc-7573a21c5b40",
    "name": "Checkout API",
    "url": "https://checkout.example.com/health",
    "interval_seconds": 30,
    "timeout_seconds": 5,
    "expected_status": 200,
    "failure_threshold": 3,
    "status": "down",
    "consecutive_failures": 3,
    "last_checked_at": "2026-01-01T12:01:30Z",
    "last_http_status": 503,
    "latency_ms": 86,
    "active_incident_id": "3594d957-e3b4-4a05-acf3-1ad9c4a99fd7",
    "stale": false
  },
  "paused": {
    "id": "a171cd2b-f496-4901-afcc-7573a21c5b40",
    "name": "Checkout API",
    "url": "https://checkout.example.com/health",
    "interval_seconds": 30,
    "timeout_seconds": 5,
    "expected_status": 200,
    "failure_threshold": 3,
    "status": "paused",
    "consecutive_failures": 0,
    "last_checked_at": "2026-01-01T12:01:30Z",
    "last_http_status": 200,
    "latency_ms": 42,
    "active_incident_id": null,
    "stale": false
  }
} satisfies Record<string, Monitor>;

export const incidents = [
  {
    "id": "3594d957-e3b4-4a05-acf3-1ad9c4a99fd7",
    "monitor_id": "a171cd2b-f496-4901-afcc-7573a21c5b40",
    "first_failure_at": "2026-01-01T12:00:30Z",
    "opened_at": "2026-01-01T12:01:30Z",
    "resolved_at": "2026-01-01T12:02:30Z",
    "reason": "HTTP 503"
  }
] satisfies IncidentHistory;

export const checks = {
  "checks": [
    {
      "job_id": 48,
      "checked_at": "2026-01-01T12:01:30Z",
      "outcome": "timeout",
      "http_status": null,
      "latency_ms": null,
      "error_message": "Request deadline exceeded"
    }
  ],
  "next_before": null
} satisfies CheckPage;
