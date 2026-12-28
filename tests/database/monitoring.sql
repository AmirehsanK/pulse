\set ON_ERROR_STOP on
BEGIN;

DO $$
DECLARE
    due_id uuid;
    future_id uuid;
    paused_id uuid;
    job bigint;
    incident uuid;
BEGIN
    IF NOT EXISTS (SELECT FROM schema_migrations WHERE version = 1) THEN
        RAISE EXCEPTION 'monitoring migration missing';
    END IF;

    INSERT INTO monitors (name, url, next_check_at)
        VALUES ('due', 'https://due.example', now()) RETURNING id INTO due_id;
    INSERT INTO monitors (name, url, next_check_at)
        VALUES ('future', 'https://future.example', now() + interval '1 minute') RETURNING id INTO future_id;
    INSERT INTO monitors (name, url, status)
        VALUES ('paused', 'https://paused.example', 'paused') RETURNING id INTO paused_id;

    IF NOT EXISTS (SELECT FROM due_monitors WHERE id = due_id)
       OR EXISTS (SELECT FROM due_monitors WHERE id IN (future_id, paused_id)) THEN
        RAISE EXCEPTION 'only the enabled monitor due now should be scheduled';
    END IF;

    IF NOT EXISTS (
        SELECT FROM monitors m
        LEFT JOIN check_jobs j ON j.monitor_id = m.id
        LEFT JOIN check_results r ON r.job_id = j.id
        WHERE m.id = due_id AND m.status = 'unknown' AND r.checked_at IS NULL
          AND r.http_status IS NULL AND r.latency_ms IS NULL
    ) THEN
        RAISE EXCEPTION 'a new monitor should have no observation';
    END IF;

    BEGIN
        UPDATE monitors SET timeout_seconds = interval_seconds WHERE id = due_id;
        RAISE EXCEPTION 'timeout equal to interval accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    INSERT INTO check_jobs (monitor_id, scheduled_at, lease_expires_at)
        VALUES (due_id, now(), now() + interval '10 seconds') RETURNING id INTO job;
    IF EXISTS (SELECT FROM due_monitors WHERE id = due_id) THEN
        RAISE EXCEPTION 'pending job should prevent new scheduling';
    END IF;

    BEGIN
        INSERT INTO check_jobs (monitor_id, scheduled_at, lease_expires_at)
            VALUES (due_id, now() + interval '1 minute', now() + interval '2 minutes');
        RAISE EXCEPTION 'two pending jobs accepted';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;

    INSERT INTO check_results (job_id, outcome) VALUES (job, 'timeout');
    IF NOT EXISTS (SELECT FROM check_results WHERE job_id = job AND http_status IS NULL AND latency_ms IS NULL) THEN
        RAISE EXCEPTION 'timeout should preserve missing HTTP status and latency';
    END IF;

    BEGIN
        UPDATE check_results SET http_status = 200 WHERE job_id = job;
        RAISE EXCEPTION 'timeout accepted an HTTP status';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    BEGIN
        INSERT INTO check_results (job_id, outcome) VALUES (job, 'timeout');
        RAISE EXCEPTION 'duplicate result accepted';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;

    UPDATE check_jobs SET completed_at = now() WHERE id = job;
    UPDATE monitors SET next_check_at = now() + interval '30 seconds' WHERE id = due_id;
    IF EXISTS (SELECT FROM due_monitors WHERE id = due_id) THEN
        RAISE EXCEPTION 'rescheduled monitor became due too early';
    END IF;

    INSERT INTO incidents (monitor_id, first_failure_at, reason)
        VALUES (due_id, now(), 'timeout') RETURNING id INTO incident;
    BEGIN
        INSERT INTO incidents (monitor_id, first_failure_at, reason) VALUES (due_id, now(), 'timeout');
        RAISE EXCEPTION 'second open incident accepted';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;

    INSERT INTO notifications (incident_id, event_type, channel)
        VALUES (incident, 'incident.opened', 'discord'), (incident, 'incident.opened', 'email');
    BEGIN
        INSERT INTO notifications (incident_id, event_type, channel)
            VALUES (incident, 'incident.opened', 'discord');
        RAISE EXCEPTION 'duplicate alert accepted';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;

    UPDATE incidents SET resolved_at = now() WHERE id = incident;
    INSERT INTO notifications (incident_id, event_type, channel)
        VALUES (incident, 'incident.resolved', 'discord');
    INSERT INTO incidents (monitor_id, first_failure_at, reason) VALUES (due_id, now(), 'new outage');
END
$$;

ROLLBACK;
