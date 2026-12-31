#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
root=$PWD
export COMPOSE_FILE="$root/compose.demo.yaml:$root/compose.browser.yaml:$root/tests/outage/compose.release.yaml"
export COMPOSE_PROJECT_NAME="pulse-release-$$"

# Never take down an existing project, even after a previous interrupted run.
if [ -n "$(docker compose ps -aq)" ]; then
  echo "Release project already exists" >&2
  exit 1
fi
cleanup() {
  result=$?
  if [ "$result" -ne 0 ]; then
    # Allowlist diagnostics. Raw service logs may contain credentials or webhook URLs.
    docker compose ps -a --format 'table {{.Service}}\t{{.Status}}' || true
    docker compose exec -T db psql -U pulse -c '
      SELECT status, consecutive_failures, last_job_id FROM monitors;
      SELECT job_id, http_status FROM check_results ORDER BY job_id;
      SELECT count(*) AS incidents FROM incidents;
      SELECT status, count(*) FROM notifications GROUP BY status;' || true
  fi
  docker compose down --volumes --rmi local
  exit "$result"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

docker compose up -d --build --wait --wait-timeout 120
(cd web && npx playwright test -c release)
