-- While sending, next_attempt_at is the deadline to report this attempt.
ALTER TABLE notifications ADD COLUMN lease_token uuid;
CREATE INDEX notifications_expiring ON notifications (next_attempt_at) WHERE status = 'sending';
