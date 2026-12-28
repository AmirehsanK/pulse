# Pulse

Pulse is a self-hosted uptime monitor for personal websites and APIs. When a service fails repeatedly, Pulse will open one incident, send one alert, and let you know when it recovers.

**Project status — Design prototype.** You can explore the interface offline using sample data. The Go services, persistent storage, and live notifications are planned.

![Pulse design guide showing a recovered checkout API, recent checks, and color tokens](docs/design-system.png)

## Try the preview

1. Download the repository as a ZIP and extract it, or clone it with the GitHub CLI.

   ```sh
   gh repo clone AmirehsanK/pulse
   ```

2. Open [docs/pulse.html](docs/pulse.html) from your local copy in a browser. No build step or server is required.
3. Under **Organisms**, filter the monitor list to **Down**. Under **Patterns**, switch between **Open incident**, **Recovery**, and **Stale data** to compare the messages.

The [design system plan](docs/design-system.md) covers component states, light and dark themes, accessibility, and a Persian right-to-left example.

## What counts as an outage?

Suppose Pulse checks a checkout API every 30 seconds with a threshold of three consecutive failures. Here’s the behavior planned for the first release.

| Time (UTC) | HTTP result | Monitor state | Incident activity |
| --- | --- | --- | --- |
| 12:00:00 | 200 | Up | — |
| 12:00:30 | 503 | Degraded | First failure |
| 12:01:00 | 503 | Degraded | Second failure |
| 12:01:30 | 503 | Down | Open incident and queue an alert |
| 12:02:00 | 503 | Down | Keep the same incident open |
| 12:02:30 | 200 | Up | Resolve incident and queue a recovery notice |

A missing check doesn’t count as a failed request. If updates stop, the dashboard should flag stale data and preserve the last known state.

## Planned architecture

The first version uses three Go processes and PostgreSQL, running locally with Docker Compose.

```mermaid
flowchart LR
    Client["Dashboard or CLI"] -->|Manage monitors| API["Go API"]
    Worker["Go worker"] -->|Claim checks and submit results| API
    Worker -->|HTTP probes| Target["Monitored endpoint"]
    API -->|Store checks, incidents and alerts| DB[(PostgreSQL)]
    Notifier["Go notifier"] -->|Claim alerts and report delivery| API
    Notifier -->|Send notifications| Discord["Discord"]
```

The API owns monitor state. It records each check, updates the incident, and queues any alert in a single transaction. Workers can retry submissions using the same job ID. The notifier can retry delivery independently of the check schedule.

## First milestone

- [x] Build an offline design guide and define monitor states.
- [ ] Write Go tests for the outage sequence above, including duplicate check results.
- [ ] Add PostgreSQL migrations and API endpoints for monitor creation and check history.
- [ ] Run an HTTP worker against a local test endpoint that can switch between 200 and 503.
- [ ] Deliver opening and recovery alerts to Discord.
- [ ] Package the local stack with Docker Compose and run the tests in GitHub Actions.

The milestone is complete when the six checks above produce one resolved incident and two queued notifications, even if a worker resubmits a result.
