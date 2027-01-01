\set ON_ERROR_STOP on
BEGIN;
-- Serialize migration runs, including the first creation of the version table.
SELECT pg_advisory_xact_lock(hashtext('pulse.schema_migrations'));

CREATE TABLE IF NOT EXISTS schema_migrations (
    version integer PRIMARY KEY,
    applied_at timestamptz NOT NULL DEFAULT now()
);

SELECT NOT EXISTS (SELECT FROM schema_migrations WHERE version = 1) AS pending \gset
\if :pending
    \ir 001_monitoring.sql
    INSERT INTO schema_migrations (version) VALUES (1);
\endif

SELECT NOT EXISTS (SELECT FROM schema_migrations WHERE version = 2) AS pending \gset
\if :pending
    \ir 002_history.sql
    INSERT INTO schema_migrations (version) VALUES (2);
\endif

SELECT NOT EXISTS (SELECT FROM schema_migrations WHERE version = 3) AS pending \gset
\if :pending
    \ir 003_delivery.sql
    INSERT INTO schema_migrations (version) VALUES (3);
\endif

SELECT NOT EXISTS (SELECT FROM schema_migrations WHERE version = 4) AS pending \gset
\if :pending
    \ir 004_dispatch.sql
    INSERT INTO schema_migrations (version) VALUES (4);
\endif

COMMIT;
