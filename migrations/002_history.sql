-- Seek directly to a monitor's newest job or a history cursor.
CREATE INDEX check_jobs_history ON check_jobs (monitor_id, id DESC);
