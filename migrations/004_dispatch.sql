-- A leased job doubles as its own outbox entry. Keep the request identity
-- after confirmation for correlation, but discard the configuration snapshot.
ALTER TABLE check_jobs
    ADD COLUMN request_id uuid,
    ADD COLUMN pending_request bytea,
    ADD CONSTRAINT pending_request_has_id CHECK (pending_request IS NULL OR request_id IS NOT NULL);

CREATE INDEX pending_requests ON check_jobs (id)
    WHERE pending_request IS NOT NULL AND completed_at IS NULL;
