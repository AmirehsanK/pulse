# Pulse

Pulse is a self-hosted uptime monitor for personal websites and APIs. When a service fails repeatedly, Pulse opens one incident, queues an alert and sends a recovery notice when the service comes back.

**Project status — Early development.** The Go worker checks trusted HTTP endpoints. The API records observations in PostgreSQL, tracks incidents and queues Discord notifications. A separate notifier delivers opening and recovery alerts to Discord. The [local dashboard](#run-the-web-app) lets you create, search, pause and resume monitors and inspect their latest readings.

![Pulse design guide showing a recovered checkout API, recent checks, and color tokens](docs/design-system.png)

## Try the dashboard in Docker Compose

Start Docker with a recent Compose plugin supporting `!reset`. From a clean checkout run the following command at the repository root. The first build downloads images and dependencies. You need no local Node or Go installation, environment file, database or Discord account.

```sh
docker compose -p pulse-browser -f compose.demo.yaml -f compose.browser.yaml up -d --build --wait --wait-timeout 120
```

Open [Monitors](http://127.0.0.1:3100/monitors). Choose **Add monitor**, enter a name and use `http://127.0.0.1:9000/health` with a 3 second interval and a 1 second timeout. This URL belongs to the worker's network namespace. The worker checks it even though your browser cannot reach the demo target directly. Open **History** to see the first HTTP 200.

The [browser overlay](compose.browser.yaml) publishes only `127.0.0.1:3100`. Next.js serves the page and its [same-origin proxy](web/lib/monitor-proxy.ts) forwards allowed monitor operations to Go on the shared container loopback. Private worker routes, fixture controls and the webhook have no browser proxy. Compose lists the published port on `db` because it owns that network namespace. PostgreSQL listens only on the internal loopback and uses temporary memory-backed storage. The API uses fixed demo settings and the notifier sends only to the bundled webhook stub. The development database and exported Discord settings are ignored.

Check health through the proxy (an empty list is healthy), inspect containers and check stub delivery counts.

```sh
curl -fsS http://127.0.0.1:3100/api/v1/monitors
docker compose -p pulse-browser -f compose.demo.yaml -f compose.browser.yaml ps -a
docker compose -p pulse-browser -f compose.demo.yaml -f compose.browser.yaml logs --tail=30 webhook
```

Run these commands **one at a time**. Wait for the corresponding new check in History before switching again. Use **Refresh** to see results sooner. The fixture affects every monitor using that target. Three consecutive failures with the default threshold open an incident. The next success resolves it.

```sh
# HTTP 503
docker compose -p pulse-browser -f compose.demo.yaml -f compose.browser.yaml exec -T web node target-mode.mjs fail
# Timeout
docker compose -p pulse-browser -f compose.demo.yaml -f compose.browser.yaml exec -T web node target-mode.mjs timeout
# HTTP 200
docker compose -p pulse-browser -f compose.demo.yaml -f compose.browser.yaml exec -T web node target-mode.mjs ok
```

Stop the browser project and discard its monitors and history. Repeat the startup command for a fresh session.

```sh
docker compose -p pulse-browser -f compose.demo.yaml -f compose.browser.yaml down
```

## Try an outage in Docker Compose

From a clean checkout, start Docker and run this command from the repository root. The first build downloads the base images and Go modules. You only need Docker with Compose.

```sh
docker compose -p pulse-demo -f compose.demo.yaml up -d --build --wait --wait-timeout 90
```

[The demo](compose.demo.yaml) starts PostgreSQL 17, the API, worker, notifier, a controllable endpoint and a Discord webhook stub. They share an isolated loopback network with no published ports. The database lives in memory and applies the migrations at startup. The demo has its own project name and test settings. It needs no `.env`, live webhook or external monitoring target.

Run the [outage test](tests/outage/outage_test.go) inside the API container.

```sh
docker compose -p pulse-demo -f compose.demo.yaml exec -T -e PULSE_DEMO=1 api outage.test -test.v -test.timeout=90s
```

The test runs the [six checks below](#what-counts-as-an-outage) at four-second intervals and replays the fourth result with its original job ID and lease token. Expect about 20 seconds of output ending with the following summary.

```text
6 unique checks, 1 resolved incident, 2 queued alerts, 2 confirmed stub deliveries
```

The test checks the incident timestamps and opening and recovery messages, then removes its monitor. You can run it again. To inspect the demo or troubleshoot a failure, use these commands.

```sh
docker compose -p pulse-demo -f compose.demo.yaml ps -a
docker compose -p pulse-demo -f compose.demo.yaml logs --tail=150
```

Stop the demo and discard its in-memory data when finished.

```sh
docker compose -p pulse-demo -f compose.demo.yaml down
```

## Verify the dashboard release

The [release test](web/release/outage.spec.ts) uses the real Go services and a fresh PostgreSQL database. From a clean checkout, install Docker Compose with `!override` support, Google Chrome and the Node version in `web/.nvmrc`. Run these commands from the repository root in a POSIX shell.

```sh
npm ci --prefix web
tests/outage/release.sh
```

The script uses its own Compose project on `127.0.0.1:3101`. You can leave the interactive demo on port 3100 running. Chrome creates Checkout API with a six-second interval. Each step waits for a new observation and checks the displayed status. Expect the following sequence.

```text
Check 1 — HTTP 200, Up
Check 2 — HTTP 503, Degraded
Check 3 — HTTP 503, Degraded
Check 4 — HTTP 503, Down
Check 5 — HTTP 503, Down
Check 6 — HTTP 200, Up
6 unique checks, 1 resolved incident, 2 queued alerts, 2 confirmed stub deliveries
```

At check four, the [Go test helper](tests/outage/outage_test.go) resubmits the opening result inside the API container. The original lease stays there. After recovery, Chrome pauses scheduling while the helper verifies the database and stub. The timeline must match checks two, four and six. The test interrupts one history refresh, checks that the previous readings survive, then resumes, renames and permanently deletes the monitor. Look for a passing Playwright result after the delivery summary.

The script tears down its project on success, failure or interruption. On failure, inspect the last completed check, service health, job IDs, HTTP codes and incident and delivery counts. Diagnostics omit raw service logs, webhook contents and lease tokens. The **Browser demo and isolation** CI job runs this test alongside the existing smoke checks. The isolated six-check backend test runs in its own job.

## Run the Go services locally

Use Go 1.26.0 or later and Docker Compose. From the repository root, run `go build ./...` and `go test ./...`. To try just the health probe, run `go run ./cmd/api` without `POSTGRES_PASSWORD` and request `curl -i http://127.0.0.1:8080/health`. The process returns HTTP 200 while monitor routes return 503 until configured.

### Start the development database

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

### Start the development broker

RabbitMQ enables distributed checks. HTTP remains the default. The isolated outage and dashboard demos remain independent of the broker.

Keep `POSTGRES_PASSWORD` in `.env` as described above. Set `PULSE_RABBITMQ_PASSWORD` to a separate local password before starting RabbitMQ. Database-only commands still work without it.

```sh
docker compose up -d --wait --wait-timeout 120 rabbitmq
docker compose ps rabbitmq
docker compose exec -T rabbitmq rabbitmq-diagnostics -q check_port_connectivity
```

The broker publishes AMQP on `127.0.0.1:5672` by default. Set `PULSE_AMQP_PORT` to change the host port. Compose waits for the RabbitMQ application and its listeners. The first boot creates user `pulse` in the default virtual host `/`. The named `rabbitdata` volume keeps broker state across restarts. Changing the password in `.env` does not rotate an existing user. Run `docker compose stop rabbitmq` to stop only the broker.

### Run distributed checks

Apply the migrations through version 4 using the database instructions above. Stop existing API and worker processes before switching transports. Start the local test target described below. In the API terminal and two separate worker terminals, set the same trusted origins and AMQP URL. Replace PASSWORD with the percent-encoded RabbitMQ password and adjust the port if needed. Keep credentials out of version control.

```sh
export PULSE_ALLOWED_ORIGINS=http://127.0.0.1:9000
export PULSE_AMQP_URL='amqp://pulse:PASSWORD@127.0.0.1:5672/'
```

Run `go run ./cmd/api` with the database environment loaded as below. Run `go run ./cmd/worker -concurrency 1` in each worker terminal. Each slot uses one connection and accepts one outstanding request. Workers need no database credentials. Use the same monitor API or dashboard as in HTTP mode. The private HTTP check routes are disabled while the broker is enabled.

PostgreSQL owns the schedule. The API stores the exact request with its lease before publishing. After a restart it resends unconfirmed requests until confirmed or expired. An expired job gets a fresh lease. Workers may probe more than once after an interrupted handoff. Only the API records results, and a job can affect history and incidents once. Pausing or changing the URL or expected status retires the active job. Resume schedules a fresh check.

For the integration test, point `PULSE_TEST_DATABASE_URL` at an empty migrated test database and `PULSE_TEST_AMQP_URL` at an isolated, empty RabbitMQ virtual host. Run `go test -race -count=1 -v -timeout 120s ./tests/distributed`. The suite starts real workers and leaves durable queues in the test vhost. [Reproduce worker crashes, result replays and exhausted retries](tests/distributed/README.md) with disposable services. Never share these services with a running preview.

See the [versioned request and result contracts](contracts/checks/README.md) for message examples, queue ownership, acknowledgment timing, retries and dead-letter routing. Run `go test -v ./contracts/checks/v1` to check the schemas without starting any services.

### Start the API

Export the values from your local, shell-compatible `.env` file and choose the exact web origins you want to monitor. Only source a file you have reviewed. The API listens on loopback and has no authentication. Keep it local.

```sh
set -a
. ./.env
set +a
export PULSE_ALLOWED_ORIGINS=http://127.0.0.1:9000
go run ./cmd/api
```

The example origin is the local test server below. For your own targets, set a comma-separated list such as `https://api.example.com,http://127.0.0.1:9000`. Scheme, hostname and explicit port must match. URLs may include paths and query strings. Credentials and fragments are rejected. An empty list permits no new targets. The API stores the URL without contacting it.

### Inspect monitoring health

With the API running, use `curl -sS http://127.0.0.1:8080/api/v1/system/status`. This read-only endpoint reports a UTC sample from the responding API process. It makes one aggregate PostgreSQL query and reads local session state. It never sends a probe. Use `GET /health` to check whether the process responds.

- **Database** is `available` when the query succeeds. If the database is unconfigured, the query fails or the one-second budget expires, the API returns HTTP 200 with `database: unavailable` and three null measurements. HTTP 200 only confirms that the API returned a sample.
- **Enabled and overdue** counts exclude paused monitors. The deadline is the next scheduled check plus one interval and the timeout, including for the first check. The oldest age counts whole seconds beyond that deadline. An empty or fully paused fleet reports three zeros. An age of zero can also mean less than one second overdue, so check the count.
- **Broker sessions** are `not_applicable` in HTTP mode. In RabbitMQ mode the scheduler publisher becomes connected after channel setup and the result consumer after subscription. Both can disconnect and recover independently. These are the last locally known session states. A network interruption may take time to detect. Neither session proves a worker is running, and overdue checks alone cannot diagnose a cause.

The [OpenAPI contract](contracts/openapi.yaml) includes complete and partial examples. No RabbitMQ management plugin is needed.

### Try the monitor API

In a second terminal, create a monitor and copy its returned UUID into `id`.

```sh
base=http://127.0.0.1:8080/api/v1/monitors
curl -i "$base" -H 'Content-Type: application/json' \
  -d '{"name":"Local demo","url":"http://127.0.0.1:9000/health","interval_seconds":3,"timeout_seconds":1,"failure_threshold":2}'

id=REPLACE_WITH_UUID
curl "$base"
curl "$base/$id"
curl -X PATCH "$base/$id" -H 'Content-Type: application/json' -d '{"name":"Local health check"}'
curl -X POST "$base/$id/pause"
curl -X POST "$base/$id/resume"
curl "$base/$id/checks?limit=10"
```

- **Create and edit.** Defaults are a 30-second interval, a 5-second timeout, HTTP 200 and a failure threshold of 3. Use positive integers and keep the timeout shorter than the interval. PATCH validates the merged configuration and preserves omitted fields.
- **Pause and resume.** Pausing retires an outstanding job. Resuming a paused monitor makes it due immediately. Both operations are safe to repeat and preserve an open incident.
- **History.** Results are newest job first. Use `limit` from 1 to 100 (default 50). Pass the returned `next_before` as `before` on the next request. A null cursor marks the final page. An empty history returns `{"checks":[],"next_before":null}`.
- **Delete.** `curl -i -X DELETE "$base/$id"` permanently removes the monitor, jobs, observations, incidents and alerts. Success returns HTTP 204.

See the [OpenAPI contract](contracts/openapi.yaml) for all request and response types, including timeout and stale examples. Invalid input returns 400. A well-formed UUID with no matching monitor returns 404.

### Run automated checks

Keep the API running and create the local demo monitor above. In a third terminal, start the loopback test server. It starts healthy.

```sh
go run ./cmd/testtarget
```

In a fourth terminal, start the worker. Use the same trusted origins as the API. The worker needs no database credentials.

```sh
PULSE_ALLOWED_ORIGINS=http://127.0.0.1:9000 go run ./cmd/worker -concurrency 4
```

Return to the terminal with `base` and `id`. Wait for a 200 in the history. Change one mode at a time and check the history after each change. The demo runs every three seconds.

```sh
target=http://127.0.0.1:9000
curl "$base/$id/checks"
curl -i -X PUT "$target/mode/fail"
# Wait for a 503 before switching to timeout.
curl "$base/$id/checks"
curl -i -X PUT "$target/mode/timeout"
# Wait for a timeout with http_status set to null.
curl "$base/$id/checks"
curl -i -X PUT "$target/mode/ok"
# After the next 200, inspect the resolved incident.
curl "$base/$id/incidents"
```

Two consecutive failures open one incident. The next success resolves it. In timeout mode the server waits for the caller to disconnect, with a 60-second fallback. Use a shorter monitor timeout.

- Each worker process handles up to four jobs by default, including claims and submissions. Idle slots wait one second before polling again. Ctrl+C cancels active work.
- The worker validates the origin on each lease, makes a direct GET without following redirects and measures time to response headers. A matching status counts as success. If an origin is missing from the worker list, the worker logs the rejection and leaves the lease to expire without recording downtime.
- The worker makes up to three submission attempts for network errors, HTTP 408, 429 or 5xx. Each attempt reuses the same job ID, token and observation. Lease expiry stops the work. A later claimant can probe again.

### Deliver alerts to Discord

Apply the migrations above, then run the notifier in its own terminal with `PULSE_DISCORD_WEBHOOK_URL` set through your environment or secret manager. Keep the URL private. Starting this process sends existing pending Discord alerts to the configured webhook. Leave it stopped to keep alerts queued locally.

```sh
go run ./cmd/notifier
```

The notifier requests [Discord delivery confirmation](https://docs.discord.com/developers/resources/webhook#execute-webhook) and disables mentions. Opening messages include the monitor name, UTC opening time and reason. Recovery messages show UTC resolution time and the duration since the first failed check. The webhook URL stays in the notifier process. Run `go test -race ./internal/notifier` to exercise a loopback webhook without Discord credentials.

The API leases one alert for 30 seconds. Recovery waits for an opening alert to finish. Network errors, HTTP 408, 429 and 5xx schedule another attempt after 1, 2, 4 or 8 seconds. The notifier also observes [Discord's retry delay](https://docs.discord.com/developers/topics/rate-limits#exceeding-a-rate-limit). Other rejections and a fifth unsuccessful attempt mark the alert failed. An abandoned lease counts as an attempt.

The notifier retries delivery reports separately. Confirmed rows stay sent. **External duplicates are possible** if Discord accepts a message but the acknowledgment is lost before Pulse records success. A later lease can send that message again.

### Claim a check manually

Stop the worker before trying the manual steps so it cannot claim the job first. With a due monitor and the local API running, request one job. This call reserves work in PostgreSQL. It does not probe the target.

```sh
curl -i -X POST http://127.0.0.1:8080/internal/v1/checks/claim
```

- **200** returns a job ID, monitor ID, configuration, original scheduled time, lease token and UTC expiry. The lease lasts for the probe timeout plus 10 seconds for delivery and submission. Keep the token private.
- **204** means no work is available right now. Wait before polling again. Claims skip paused, future, already leased and locked monitors.
- **503** means the API has no database configuration.

If the worker disappears, the next claimant after expiry gets the same job ID and scheduled time, the current configuration and a fresh token. Only that token can complete the job. A successful completion advances the schedule by one interval from the scheduled time, or from completion if the next slot has already passed. Pausing cancels the lease. A lease protects result ownership, but a delayed worker could still have made an HTTP request.

### Submit a result and inspect incidents

Use the job ID and lease token from the claim response. Submit before expiry. This example assumes the monitor expects HTTP 200.

```sh
job=REPLACE_WITH_JOB_ID
token=REPLACE_WITH_LEASE_TOKEN
curl -i "http://127.0.0.1:8080/internal/v1/checks/$job/result" \
  -H 'Content-Type: application/json' \
  -d "{\"lease_token\":\"$token\",\"outcome\":\"failure\",\"http_status\":503,\"latency_ms\":40}"
curl "$base/$id/incidents"
```

- **success** requires the expected HTTP status. **failure** takes a different HTTP status or an error message for a transport failure. **timeout** has no HTTP status. Use `latency_ms` for elapsed milliseconds and omit unavailable measurements. Keep credentials out of error messages.
- **204** acknowledges a committed result. If the response is lost, retry the same job, token and observation. An identical retry is safe even after a restart. **409** indicates a conflicting result, invalid job or inactive lease. **400** indicates malformed or inconsistent input.
- The API timestamps observations when PostgreSQL accepts them. It commits the check, next schedule, monitor state, incident and pending alert together. Changing the URL or expected status retires any outstanding lease. An open incident remains until a successful observation.
- `GET /api/v1/monitors/{id}/incidents` lists incidents newest first. `first_failure_at` marks the first failure in the streak. `opened_at` marks threshold detection. `resolved_at` stays null until recovery. Times are UTC.

### Scheduling and incident storage

- `due_monitors` selects enabled monitors due now with no unfinished job. An expired lease should be reclaimed on the existing job so retries keep the original ID.
- `check_results` accepts one observation per job. A never-checked monitor has no result row. A timeout has no HTTP status.
- `incidents` allows one unresolved incident per monitor. `notifications` allows one row per incident, event type and channel, so a recovery can follow an opening alert.

## Run the web app

For live data, [start the development database and API](#run-the-go-services-locally), [create a local monitor](#try-the-monitor-api) and [run the target and worker](#run-automated-checks). The isolated Compose outage demo has no published API port. The [sample snapshots](http://127.0.0.1:3000/) and design guide work without Go.

Use Node.js 26.x with npm. [web/.nvmrc](web/.nvmrc) pins the version used in CI. From the repository root, run the following commands. With nvm, run `nvm install` after entering `web/`.

```sh
cd web
npm ci
npm run dev
```

Open [Monitors](http://127.0.0.1:3000/monitors) and choose **Add monitor**. With the local stack above, use `http://127.0.0.1:9000/health`. Enter a name and a check interval of at least two seconds. The timeout must be positive and shorter than the interval. Press Enter to create or Escape to cancel. Go enforces the trusted origins. A rejected request keeps your entries.

Search by name or URL. Each status count reflects the search before the status filter is applied. **Pause** stops scheduling checks. **Resume** makes the monitor due immediately. New and resumed monitors are **Unknown** until Go records a check. The page refreshes ten seconds after each request finishes. **Last successful refresh** records when the browser received the list. **Last check** and **Check overdue** come from Go.

An enabled monitor is overdue once the scheduled time plus one interval and the timeout has passed. For example, a first check due at 12:00:00 UTC with a 30-second interval and a 5-second timeout is overdue only after 12:00:35 UTC. Until a result arrives, the monitor stays **Unknown** with no reading and zero failures. A later missed check preserves the last recorded state.

A failed refresh keeps the previous results and retries automatically. Going offline stops polling until the browser reconnects. To check this, switch the browser offline and back online while the page is open.

Choose **Settings** to change a monitor’s name, endpoint, timing, expected HTTP status (100–599) or failure threshold. Changing the URL or expected status retires the pending check. Enabled monitors are due immediately and return to Unknown unless an incident is open. Paused monitors stay paused. Only a successful check resolves an open incident.

The dashboard checks for configuration changes before saving or deleting. If another client changed the settings, copy any draft you want to keep, close the dialog, refresh and reopen it. Only edited fields are sent. The API has no version precondition, so a concurrent write between the check and save can still win.

**Delete monitor** opens a second dialog naming the saved monitor. Escape or **Cancel** returns to the draft. **Permanently delete** removes the monitor, checks, incidents and alerts. This cannot be undone.

Open **History** on a monitor to see the last ten checks and its incident timeline in UTC. **Load older checks** follows the API cursor and keeps the displayed checks fixed while the timeline refreshes. **Back to latest** restores the live list. A dash means missing latency. A timeout reached the deadline, while a transport error occurred without an HTTP response.

**Confirmed duration** starts at incident opening and ends at recovery. For open incidents it uses the browser time at the last successful refresh. In the [six-check example](#what-counts-as-an-outage), the first failure occurs at 12:00:30 UTC, the incident opens at 12:01:30 and recovery occurs at 12:02:30. The confirmed duration is one minute. Compare the [light and dark timelines](http://127.0.0.1:3000/design-system#timeline) without running an outage.

The [typed client](web/lib/monitor-client.ts) calls same-origin `/api/v1/monitors` routes. The [Next.js handler](web/lib/monitor-proxy.ts) sends only documented monitor operations to `http://127.0.0.1:8080`. It accepts only `limit` and `before` on check history, requires a matching local Origin on writes, and blocks redirects. Keep database and webhook settings in the Go processes. Run the web server on loopback only. The development API has no authentication.

Open the [design system](http://127.0.0.1:3000/design-system) to compare the light and dark samples. Use the header to choose **System**, **Light** or **Dark** on any page. The default follows your device. Only explicit light and dark choices are saved. Selecting System clears the override.

In [Fields & buttons](http://127.0.0.1:3000/design-system#controls), Tab to the sample URL button and press Space. Each theme has an independent example. No request is sent. Compare the six [monitor snapshots](http://127.0.0.1:3000/design-system#rows) with the live list. Tab to any read-only endpoint URL to select and copy it.

Use Tab and Enter to jump to **Persian RTL**. Open both detail rows and compare the mirrored controls, hostnames, measurements and UTC timestamps. The chart always reads from oldest to newest, left to right.

Stop the dev server with Ctrl+C. From `web/`, run the checks below. The browser suite starts and stops its own production server on loopback port 3130. Install the matching Chromium shell once after installing or updating Playwright.

```sh
npm run api:check
npm run typecheck
npm test
npm run build
npx playwright install chromium --only-shell
npm run test:browser
```

With Google Chrome installed, run `PULSE_ZOOM_TEST=1 npm run test:browser` to include native 200% zoom as CI does. See the [dashboard verification guide](docs/design-system.md#dashboard-verification) for screenshot review and manual accessibility checks.

To exercise creation, pause, resume, editing and permanent deletion, run `PULSE_LIVE_TEST=1 npm run test:browser -- live.spec.ts` after building, with the API, database, worker and healthy local target running as described above. Each live test creates and removes its own uniquely named monitor. The default browser suite uses intercepted API responses and skips these live tests.

Use `npm start` to serve the production build on port 3000.

### Update the TypeScript contract

Edit `contracts/openapi.yaml` and run `npm run api:generate` in `web/`. Commit the schema and example changes with the generated [types](web/lib/schema.d.ts) and [fixtures](web/lib/fixtures.ts). The generator uses the locked dependencies and the local YAML file. `npm run api:check` compares both outputs without writing files and fails if either is missing or different.

Use the [monitor types](web/lib/api.ts) for API data. Type checking verifies the sample requests and responses, including optional settings, nullable fields and history cursors. The tests use the Node test runner to check how the examples describe monitor states and incidents.

## Continuous integration

[GitHub Actions](https://github.com/AmirehsanK/pulse/actions/workflows/ci.yml) checks every pull request and push to `main` using the Go version in `go.mod`. To reproduce the Go checks locally, run the following from the repository root. The formatting check should print no filenames.

```sh
gofmt -l .
go vet ./...
go build ./...
go test -race ./...
```

The web job checks generated files, TypeScript, fixtures and the production build, then runs browser interactions, axe accessibility scans, contrast checks, Chrome zoom and screenshot comparisons. The browser demo job checks the published port, private settings and real worker results in Chrome, then tears down the project and repeats from an empty database. To run those checks locally with Chrome and web dependencies installed, start an empty browser demo and run `npx playwright test -c demo` from `web`.

The isolated Compose job runs the same outage test as the quickstart, prints service status and logs on failure, and tears down the demo. A separate job checks RabbitMQ readiness and PostgreSQL integration. It starts Compose on a fresh runner, applies migrations, recreates the container with its original volume, reapplies migrations and runs the SQL and API integration tests. To include the PostgreSQL tests locally, set `PULSE_TEST_DATABASE_URL` to a separate, empty migrated test database and run `go test -count=1 -v ./internal/api`. Integration tests skip when the variable is unset. The claim and result tests require an empty monitor list because they claim any available job.

## Try the offline design guide

1. Download the repository as a ZIP and extract it, or clone it with the GitHub CLI.

   ```sh
   gh repo clone AmirehsanK/pulse
   ```

2. Open [docs/pulse.html](docs/pulse.html) from your local copy in a browser. No build step or server is required.
3. Under **Organisms**, filter the monitor list to **Down**. Under **Patterns**, switch between **Open incident**, **Recovery**, and **Stale data** to compare the messages.

The [design system plan](docs/design-system.md) covers component states, light and dark themes, accessibility, and a Persian right-to-left example.

## What counts as an outage?

Suppose Pulse checks a checkout API every 30 seconds with a threshold of three consecutive failures. The integration tests use this sequence.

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

Run `go test -v ./internal/monitor` to exercise these rules without a network or database. The [state machine](internal/monitor/state.go) expects increasing job numbers per monitor, starting at 1. Retries reuse their original number. It ignores repeated and older results in memory. PostgreSQL retains completed results and lease tokens so retries remain safe across restarts.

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
- [x] Add monitor management and paginated check history endpoints.
- [x] Lease due checks and reclaim expired jobs without duplicating them.
- [x] Record results, expose incident history and queue opening and recovery alerts atomically.
- [x] Run a bounded HTTP worker against a local endpoint that can return 200, 503 or time out.
- [x] Deliver opening and recovery alerts to Discord.
- [x] Run Go formatting, vet, build and tests in GitHub Actions.
- [x] Package the local stack with Docker Compose and test the full outage scenario in CI.

The Compose test verifies that replaying a check still leaves six unique results, one resolved incident and two delivered notifications.
