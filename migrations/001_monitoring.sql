CREATE TABLE monitors (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL CHECK (btrim(name) <> ''),
    url text NOT NULL CHECK (btrim(url) <> ''),
    interval_seconds integer NOT NULL DEFAULT 30 CHECK (interval_seconds > 0),
    timeout_seconds integer NOT NULL DEFAULT 5 CHECK (timeout_seconds > 0 AND timeout_seconds < interval_seconds),
    expected_status integer NOT NULL DEFAULT 200 CHECK (expected_status BETWEEN 100 AND 599),
    failure_threshold integer NOT NULL DEFAULT 3 CHECK (failure_threshold > 0),
    status text NOT NULL DEFAULT 'unknown' CHECK (status IN ('unknown', 'up', 'degraded', 'down', 'paused')),
    consecutive_failures integer NOT NULL DEFAULT 0 CHECK (consecutive_failures >= 0),
    last_job_id bigint NOT NULL DEFAULT 0 CHECK (last_job_id >= 0),
    next_check_at timestamptz NOT NULL DEFAULT now(),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX monitors_due ON monitors (next_check_at, id) WHERE status <> 'paused';

-- A new scheduled check gets a new sequence. Reassigning a lease keeps the ID.
CREATE TABLE check_jobs (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    monitor_id uuid NOT NULL REFERENCES monitors (id) ON DELETE CASCADE,
    scheduled_at timestamptz NOT NULL,
    lease_token uuid NOT NULL DEFAULT gen_random_uuid(),
    lease_expires_at timestamptz NOT NULL,
    completed_at timestamptz,
    UNIQUE (monitor_id, scheduled_at)
);

CREATE UNIQUE INDEX one_pending_job ON check_jobs (monitor_id) WHERE completed_at IS NULL;

CREATE VIEW due_monitors AS
SELECT m.id, m.next_check_at
FROM monitors AS m
WHERE m.status <> 'paused' AND m.next_check_at <= now()
  AND NOT EXISTS (
      SELECT FROM check_jobs AS j WHERE j.monitor_id = m.id AND j.completed_at IS NULL
  );

CREATE TABLE check_results (
    job_id bigint PRIMARY KEY REFERENCES check_jobs (id) ON DELETE CASCADE,
    checked_at timestamptz NOT NULL DEFAULT now(),
    outcome text NOT NULL CHECK (outcome IN ('success', 'failure', 'timeout')),
    http_status integer CHECK (http_status BETWEEN 100 AND 599),
    latency_ms integer CHECK (latency_ms >= 0),
    error_message text,
    CHECK (outcome <> 'timeout' OR http_status IS NULL),
    CHECK (outcome <> 'success' OR http_status IS NOT NULL)
);

CREATE TABLE incidents (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    monitor_id uuid NOT NULL REFERENCES monitors (id) ON DELETE CASCADE,
    first_failure_at timestamptz NOT NULL,
    opened_at timestamptz NOT NULL DEFAULT now(),
    resolved_at timestamptz,
    reason text NOT NULL,
    CHECK (first_failure_at <= opened_at),
    CHECK (resolved_at >= opened_at)
);

CREATE UNIQUE INDEX one_open_incident ON incidents (monitor_id) WHERE resolved_at IS NULL;

CREATE TABLE notifications (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    incident_id uuid NOT NULL REFERENCES incidents (id) ON DELETE CASCADE,
    event_type text NOT NULL CHECK (event_type IN ('incident.opened', 'incident.resolved')),
    channel text NOT NULL CHECK (btrim(channel) <> ''),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sending', 'sent', 'failed')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    sent_at timestamptz,
    UNIQUE (incident_id, event_type, channel)
);

CREATE INDEX notifications_due ON notifications (next_attempt_at, id) WHERE status = 'pending';
