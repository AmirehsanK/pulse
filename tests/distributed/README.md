# Reproduce distributed check failures

Run from the repository root with Go, Docker Compose and OpenSSL. This subshell creates a fresh project with random credentials. It needs free loopback ports 55439 and 5679. It removes only its own containers and volumes on exit. Keep normal API, worker and notifier processes pointed at their existing services.

```sh
(
  set -eu
  export COMPOSE_PROJECT_NAME="pulse-faults-$(openssl rand -hex 6)"
  export POSTGRES_PASSWORD="$(openssl rand -hex 16)"
  export PULSE_RABBITMQ_PASSWORD="$(openssl rand -hex 16)"
  export PULSE_DB_PORT=55439 PULSE_AMQP_PORT=5679
  export COMPOSE_FILE=compose.yaml
  trap 'docker compose down --volumes' EXIT
  docker compose up -d --wait --wait-timeout 120 db rabbitmq
  docker compose cp migrations/. db:/migrations
  docker compose exec -T db psql -X -U pulse -d pulse -f /migrations/apply.sql
  export PULSE_TEST_DATABASE_URL="postgres://pulse:$POSTGRES_PASSWORD@127.0.0.1:55439/pulse?sslmode=disable"
  export PULSE_TEST_AMQP_URL="amqp://pulse:$PULSE_RABBITMQ_PASSWORD@127.0.0.1:5679/"
  go test -race -count=1 -timeout 120s -v -run '^TestDistributedOutage$' ./tests/distributed
)
```

Remove the `-run` filter for the full CI suite. Check that the output shows **PASS** for `TestDistributedOutage`. The broker tests skip when the test service variables are absent.

## What to look for

1. The first worker blocks inside a local HTTP probe. The test kills that process before it can publish or acknowledge. A replacement must return the same job and request IDs. Two probes produce one recorded check.
2. The test advances the next due time in PostgreSQL between checks. The scheduler and workers handle all six checks. Expect HTTP 200, four 503s and HTTP 200, with failure counts 0, 1, 2, 3, 4, 0.
3. An exclusive queue copies worker results. The test republishes the opening failure immediately and an earlier failure after recovery. Malformed JSON must reach `pulse.check.result.v1.dead` without a retry header.
4. Closing only the result consumer's database pool forces a persistent error on another replay. Expect `check.result.v1.1` and `check.result.v1.2` on `pulse.retry` followed by a dead letter with retry count 2. The message bytes and IDs must survive both delay queues.
5. The independent database connection must see six checks, one resolved incident and two pending notifications, one opening and one recovery. The notifier stays off so the test can inspect the queue before delivery.

If a step times out, check the last logged job and retry route. To inspect queues before cleanup, insert `docker compose exec -T rabbitmq rabbitmqctl list_queues name messages_ready messages_unacknowledged consumers` at the start of the exit trap. Avoid printing the environment, message bodies or lease tokens.
