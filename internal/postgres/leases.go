package postgres

import (
	"context"
	"errors"

	"github.com/AmirehsanK/pulse/internal/monitor"
	"github.com/jackc/pgx/v5"
)

const submissionGraceSeconds = 10

var ErrStaleLease = errors.New("lease is no longer active")

// Lock the monitor first, as in SetPaused and CompleteLease. A pending job
// remains the only candidate for its monitor until it is completed or retired.
const pickCheck = `
SELECT m.id::text, m.name, m.url, m.interval_seconds, m.timeout_seconds,
       m.expected_status, m.failure_threshold, j.id
FROM monitors m
LEFT JOIN check_jobs j ON j.monitor_id=m.id AND j.completed_at IS NULL
WHERE m.status <> 'paused'
  AND m.next_check_at <= statement_timestamp()
  AND (j.id IS NULL OR j.lease_expires_at <= statement_timestamp())
ORDER BY m.next_check_at, m.id
LIMIT 1 FOR UPDATE OF m SKIP LOCKED`

// ClaimCheck returns pgx.ErrNoRows when there is no available work. The probe
// timeout plus ten seconds allows time to receive the job and submit a result.
func (s Store) ClaimCheck(ctx context.Context) (monitor.Lease, error) {
	var l monitor.Lease
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		return claim(ctx, tx, &l)
	})
	return l, err
}

func claim(ctx context.Context, tx pgx.Tx, l *monitor.Lease) error {
	var pending *int64
	c := &l.Config
	err := tx.QueryRow(ctx, pickCheck).Scan(&l.MonitorID, &c.Name, &c.URL, &c.IntervalSeconds,
		&c.TimeoutSeconds, &c.ExpectedStatus, &c.FailureThreshold, &pending)
	if err != nil {
		return err
	}

	// Recheck ownership in the write statement: another transaction may
	// have committed between the candidate snapshot and the row lock.
	leaseSeconds := int64(c.TimeoutSeconds) + submissionGraceSeconds
	var row pgx.Row
	if pending == nil {
		row = tx.QueryRow(ctx, `
				INSERT INTO check_jobs (monitor_id,scheduled_at,lease_expires_at)
				SELECT id,next_check_at,clock_timestamp() + $2::bigint * interval '1 second'
				FROM monitors WHERE id=$1 AND status <> 'paused' AND next_check_at <= statement_timestamp()
				ON CONFLICT DO NOTHING
				RETURNING id,scheduled_at,lease_token::text,lease_expires_at`, l.MonitorID, leaseSeconds)
	} else {
		row = tx.QueryRow(ctx, `
				UPDATE check_jobs SET lease_token=gen_random_uuid(), request_id=NULL, pending_request=NULL,
				    lease_expires_at=clock_timestamp() + $2::bigint * interval '1 second'
				WHERE id=$1 AND completed_at IS NULL AND lease_expires_at <= clock_timestamp()
				RETURNING id,scheduled_at,lease_token::text,lease_expires_at`, *pending, leaseSeconds)
	}
	if err := row.Scan(&l.JobID, &l.ScheduledAt, &l.LeaseToken, &l.LeaseExpiresAt); err != nil {
		return err
	}
	l.ScheduledAt = l.ScheduledAt.UTC()
	l.LeaseExpiresAt = l.LeaseExpiresAt.UTC()
	return nil
}

// CompleteLease verifies ownership and advances the schedule. The caller
// must use the same transaction for the observation and incident changes.
func CompleteLease(ctx context.Context, tx pgx.Tx, jobID int64, token string) error {
	var id string
	err := tx.QueryRow(ctx, `
		SELECT id::text FROM monitors
		WHERE id=(SELECT monitor_id FROM check_jobs WHERE id=$1)
		  AND status <> 'paused' FOR UPDATE`, jobID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrStaleLease
	}
	if err != nil {
		return err
	}

	// Check the database clock after acquiring the lock, not the transaction's
	// start time. A late completion skips missed intervals instead of backfilling.
	tag, err := tx.Exec(ctx, `
		WITH finished AS (
			UPDATE check_jobs SET completed_at=clock_timestamp(), pending_request=NULL
			WHERE id=$1 AND lease_token::text=$2 AND completed_at IS NULL
			  AND lease_expires_at > clock_timestamp()
			RETURNING monitor_id,scheduled_at,completed_at
		)
		UPDATE monitors m SET next_check_at =
			CASE WHEN f.scheduled_at + m.interval_seconds*interval '1 second' > f.completed_at
			     THEN f.scheduled_at ELSE f.completed_at END + m.interval_seconds*interval '1 second'
		FROM finished f WHERE m.id=f.monitor_id AND m.id=$3`, jobID, token, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrStaleLease
	}
	return nil
}
