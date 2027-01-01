// Package postgres stores Pulse monitor configuration and reads observations.
package postgres

import (
	"context"

	"github.com/AmirehsanK/pulse/internal/monitor"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ DB *pgxpool.Pool }

// Shared by individual readings and the fleet summary. Keep both intervals
// separate to avoid overflowing int32 when adding large settings.
const checkDeadline = `m.next_check_at + m.interval_seconds * interval '1 second'
                     + m.timeout_seconds * interval '1 second'`

type Fleet struct {
	Enabled, Overdue, OldestOverdueSeconds int64
}

// FleetStatus samples the enabled schedule in one snapshot, including
// monitors without observations. An empty fleet has three measured zeros.
func (s Store) FleetStatus(ctx context.Context) (Fleet, error) {
	var f Fleet
	err := s.DB.QueryRow(ctx, `
        WITH enabled AS (
            SELECT `+checkDeadline+` AS deadline FROM monitors m WHERE m.status <> 'paused'
        )
        SELECT count(*), count(*) FILTER (WHERE deadline < now()),
               greatest(0, floor(extract(epoch FROM now() - min(deadline))))::bigint
        FROM enabled`).
		Scan(&f.Enabled, &f.Overdue, &f.OldestOverdueSeconds)
	return f, err
}

// Only completed observations appear here. A missing result never changes
// the last known status. Staleness is independent of the incident lifecycle.
const selectMonitor = `
SELECT m.id::text, m.name, m.url, m.interval_seconds, m.timeout_seconds,
       m.expected_status, m.failure_threshold, m.status, m.consecutive_failures,
       r.checked_at, r.http_status, r.latency_ms, i.id::text,
       m.status <> 'paused' AND now() > ` + checkDeadline + `
FROM monitors m
LEFT JOIN incidents i ON i.monitor_id = m.id AND i.resolved_at IS NULL
LEFT JOIN LATERAL (
    SELECT cr.checked_at, cr.http_status, cr.latency_ms
    FROM check_jobs j JOIN check_results cr ON cr.job_id = j.id
    WHERE j.monitor_id = m.id ORDER BY j.id DESC LIMIT 1
) r ON true`

func scanMonitor(row pgx.Row) (monitor.Record, error) {
	var m monitor.Record
	err := row.Scan(&m.ID, &m.Name, &m.URL, &m.IntervalSeconds, &m.TimeoutSeconds,
		&m.ExpectedStatus, &m.FailureThreshold, &m.Status, &m.ConsecutiveFailures,
		&m.LastCheckedAt, &m.LastHTTPStatus, &m.LatencyMS, &m.ActiveIncidentID, &m.Stale)
	if m.LastCheckedAt != nil {
		*m.LastCheckedAt = m.LastCheckedAt.UTC()
	}
	return m, err
}

func (s Store) Get(ctx context.Context, id string) (monitor.Record, error) {
	return scanMonitor(s.DB.QueryRow(ctx, selectMonitor+" WHERE m.id=$1", id))
}

func (s Store) List(ctx context.Context) ([]monitor.Record, error) {
	rows, err := s.DB.Query(ctx, selectMonitor+" ORDER BY m.created_at, m.id")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (monitor.Record, error) { return scanMonitor(row) })
}

func (s Store) Create(ctx context.Context, c monitor.Config) (monitor.Record, error) {
	var m monitor.Record
	err := s.DB.QueryRow(ctx, `INSERT INTO monitors
		(name,url,interval_seconds,timeout_seconds,expected_status,failure_threshold)
		VALUES ($1,$2,$3,$4,$5,$6) RETURNING id::text,status`,
		c.Name, c.URL, c.IntervalSeconds, c.TimeoutSeconds, c.ExpectedStatus, c.FailureThreshold).Scan(&m.ID, &m.Status)
	m.Config = c
	return m, err
}

// Edit locks the row before applying a partial update so two clients editing
// different fields cannot overwrite each other's changes.
func (s Store) Edit(ctx context.Context, id string, edit func(*monitor.Config) error) (monitor.Record, error) {
	var result monitor.Record
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		m, err := scanMonitor(tx.QueryRow(ctx, selectMonitor+" WHERE m.id=$1 FOR UPDATE OF m", id))
		if err != nil {
			return err
		}
		previous := m.Config
		if err := edit(&m.Config); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE monitors SET name=$2,url=$3,interval_seconds=$4,
			timeout_seconds=$5,expected_status=$6,failure_threshold=$7 WHERE id=$1`,
			id, m.Name, m.URL, m.IntervalSeconds, m.TimeoutSeconds, m.ExpectedStatus, m.FailureThreshold)
		if err != nil {
			return err
		}
		// An observation for an old target or status rule must not affect
		// the new one. Preserve open incidents until an actual recovery.
		if previous.URL != m.URL || previous.ExpectedStatus != m.ExpectedStatus {
			if err := retireJob(ctx, tx, id); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `
				WITH current_state AS (
					SELECT EXISTS(SELECT FROM incidents WHERE monitor_id=$1 AND resolved_at IS NULL) AS has_incident
				)
				UPDATE monitors SET next_check_at=clock_timestamp(),
					status=CASE WHEN status='paused' OR has_incident THEN status ELSE 'unknown' END,
					consecutive_failures=CASE WHEN has_incident THEN consecutive_failures ELSE 0 END
				FROM current_state WHERE id=$1`, id)
			if err != nil {
				return err
			}
		}
		// Changing the interval or timeout can change the stale flag.
		result, err = scanMonitor(tx.QueryRow(ctx, selectMonitor+" WHERE m.id=$1", id))
		return err
	})
	return result, err
}

func retireJob(ctx context.Context, tx pgx.Tx, id string) error {
	_, err := tx.Exec(ctx, `UPDATE check_jobs SET completed_at=clock_timestamp(), pending_request=NULL
		WHERE monitor_id=$1 AND completed_at IS NULL`, id)
	return err
}

func (s Store) SetPaused(ctx context.Context, id string, paused bool) (monitor.Record, error) {
	var m monitor.Record
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if paused {
			if _, err := tx.Exec(ctx, `UPDATE monitors SET status='paused' WHERE id=$1`, id); err != nil {
				return err
			}
			// Retire any outstanding lease. A resumed monitor needs a new check.
			if err := retireJob(ctx, tx, id); err != nil {
				return err
			}
		} else {
			_, err := tx.Exec(ctx, `UPDATE monitors SET status='unknown',next_check_at=now(),
				consecutive_failures=CASE WHEN EXISTS (
					SELECT FROM incidents WHERE monitor_id=$1 AND resolved_at IS NULL
				) THEN consecutive_failures ELSE 0 END
				WHERE id=$1 AND status='paused'`, id)
			if err != nil {
				return err
			}
		}
		var err error
		m, err = scanMonitor(tx.QueryRow(ctx, selectMonitor+" WHERE m.id=$1", id))
		return err
	})
	return m, err
}

func (s Store) Delete(ctx context.Context, id string) error {
	tag, err := s.DB.Exec(ctx, "DELETE FROM monitors WHERE id=$1", id)
	if err == nil && tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return err
}

func (s Store) History(ctx context.Context, id string, before *int64, limit int) ([]monitor.Check, error) {
	var exists bool
	if err := s.DB.QueryRow(ctx, "SELECT true FROM monitors WHERE id=$1", id).Scan(&exists); err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(ctx, `SELECT j.id,r.checked_at,r.outcome,r.http_status,r.latency_ms,r.error_message
		FROM check_jobs j JOIN check_results r ON r.job_id=j.id
		WHERE j.monitor_id=$1 AND ($2::bigint IS NULL OR j.id < $2)
		ORDER BY j.id DESC LIMIT $3`, id, before, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (monitor.Check, error) {
		check, err := pgx.RowToStructByPos[monitor.Check](row)
		check.CheckedAt = check.CheckedAt.UTC()
		return check, err
	})
}
