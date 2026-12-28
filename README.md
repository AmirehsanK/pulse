# Pulse

Pulse is a self-hosted uptime monitor for personal websites and APIs. When a service fails repeatedly, Pulse will open one incident, send one alert, and let you know when it recovers.

**Project status — Early development.** The local Go API serves a health check. The monitor state machine runs in memory and the offline design guide uses sample data. PostgreSQL migrations are ready. Connecting the API to storage, running live probes and delivering alerts are upcoming work.

![Pulse design guide showing a recovered checkout API, recent checks, and color tokens](docs/design-system.png)

## Run the Go API

Use Go 1.26.0 or later. From the repository root, build all three commands, run the tests and start the API.

```sh
go build ./...
go test ./...
go run ./cmd/api
```

In another terminal, check that the API responds.

```sh
curl -i http://127.0.0.1:8080/health
```

Expect HTTP 200 and `{"status":"ok"}`. This checks only the API process. No database or credentials are required. Press Ctrl+C in the first terminal to stop it.

The other two commands, `go run ./cmd/worker` and `go run ./cmd/notifier`, each print a placeholder message and exit.

## Start the development database

Use Docker Compose with a running Docker engine. On a fresh checkout, copy [`.env.example`](.env.example) to `.env` and set `POSTGRES_PASSWORD` to a new local password. Git ignores `.env`. Keep your existing file if you have one.

```sh
docker compose up -d --wait db
docker compose cp migrations/. db:/migrations
docker compose exec -T db psql -X -U pulse -d pulse -f /migrations/apply.sql
docker compose exec -T db psql -X -U pulse -d pulse < tests/database/monitoring.sql
```

PostgreSQL 17 listens on `127.0.0.1:5433` by default. Change `PULSE_DB_PORT` in `.env` if that port is in use. The database and user are both named `pulse`. The password initializes the volume on first startup. Editing `.env` later does not rotate it.

Copy the migration files again before running new migrations or after recreating the container. This keeps local setup independent of Docker Desktop folder sharing.

The [migration runner](migrations/apply.sql) records applied versions and skips them on subsequent runs. Add each new numbered SQL file to the runner in order, leaving released migrations unchanged. The SQL tests use a transaction and roll back their fixtures. Run `docker compose down` to stop the service and keep the named volume.

### Scheduling and incident storage

- `due_monitors` selects enabled monitors due now with no unfinished job. An expired lease should be reclaimed on the existing job so retries keep the original ID.
- `check_results` accepts one observation per job. A never-checked monitor has no result row. A timeout has no HTTP status.
- `incidents` allows one unresolved incident per monitor. `notifications` allows one row per incident, event type and channel, so a recovery can follow an opening alert.

## Continuous integration

[GitHub Actions](https://github.com/AmirehsanK/pulse/actions/workflows/ci.yml) checks every pull request and push to `main` using the Go version in `go.mod`. To reproduce the Go checks locally, run the following from the repository root. The formatting check should print no filenames.

```sh
gofmt -l .
go vet ./...
go build ./...
go test ./...
```

A separate PostgreSQL job starts Compose on a fresh runner, applies migrations, recreates the container with its original volume, reapplies migrations and runs the SQL tests.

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

A timeout counts as a failure because a probe ran and reached its deadline. A missing result says nothing about the endpoint. It leaves the last known state and failure count unchanged. The dashboard should flag overdue data as stale.

Pausing preserves an open incident. Resuming returns the monitor to Unknown and clears any failure streak that had not reached the threshold. Only a successful check resolves an open incident.

Run `go test -v ./internal/monitor` to exercise these rules without a network or database. The [state machine](internal/monitor/state.go) expects increasing job numbers per monitor, starting at 1. Retries reuse their original number. It ignores repeated and older results in memory. Persisting that protection across restarts is part of [issue #7](https://github.com/AmirehsanK/pulse/issues/7).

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
- [x] Set up the Go module, three service entry points and a tested local health endpoint.
- [x] Write Go tests for the outage sequence above, including duplicate check results.
- [x] Add versioned PostgreSQL migrations and test scheduling and data constraints.
- [ ] Add API endpoints for monitor creation and check history.
- [ ] Run an HTTP worker against a local test endpoint that can switch between 200 and 503.
- [ ] Deliver opening and recovery alerts to Discord.
- [x] Run Go formatting, vet, build and tests in GitHub Actions.
- [ ] Package the local stack with Docker Compose and test the full outage scenario in CI.

The milestone is complete when the six checks above produce one resolved incident and two queued notifications, even if a worker resubmits a result.
