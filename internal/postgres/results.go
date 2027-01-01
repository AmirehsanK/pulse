package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/AmirehsanK/pulse/internal/monitor"
	"github.com/jackc/pgx/v5"
)

var ErrOutcomeMismatch = errors.New("outcome does not match the expected HTTP status")

// RecordResult commits all effects of a check together. CompleteLease obtains
// the monitor lock before validating ownership, serializing competing retries.
func (s Store) RecordResult(ctx context.Context, job int64, token string, r monitor.Result) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		err := CompleteLease(ctx, tx, job, token)
		if errors.Is(err, ErrStaleLease) {
			return verifyReplay(ctx, tx, job, token, r)
		}
		if err != nil {
			return err
		}

		var id string
		var status monitor.Status
		var threshold, failures, expected int
		var open bool
		var last int64
		var checked time.Time
		err = tx.QueryRow(ctx, `
			SELECT m.id::text, m.status, m.failure_threshold, m.consecutive_failures,
			       m.expected_status, m.last_job_id, j.completed_at,
			       EXISTS (SELECT FROM incidents WHERE monitor_id=m.id AND resolved_at IS NULL)
			FROM monitors m JOIN check_jobs j ON j.monitor_id=m.id WHERE j.id=$1`, job).
			Scan(&id, &status, &threshold, &failures, &expected, &last, &checked, &open)
		if err != nil {
			return err
		}
		if job <= last {
			return ErrStaleLease
		}
		if r.HTTPStatus != nil && (*r.HTTPStatus == expected) != (r.Observation() == monitor.Success) {
			return ErrOutcomeMismatch
		}
		state, err := monitor.Restore(threshold, status, failures, open, uint64(last))
		if err != nil {
			return err
		}
		event := state.Observe(uint64(job), r.Observation())

		_, err = tx.Exec(ctx, `
			INSERT INTO check_results(job_id,checked_at,outcome,http_status,latency_ms,error_message)
			VALUES ($1,$2,$3,$4,$5,$6)`, job, checked, r.Outcome, r.HTTPStatus, r.LatencyMS, r.ErrorMessage)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE monitors SET status=$2, consecutive_failures=$3, last_job_id=$4
			WHERE id=$1`, id, state.Status(), state.ConsecutiveFailures(), job)
		if err != nil || event == monitor.NoEvent {
			return err
		}
		return recordIncident(ctx, tx, id, event, state.ConsecutiveFailures(), checked, r.Reason())
	})
}

// A matching committed result is the receipt for a lost response. This also
// works after the lease expires or a newer job has already completed.
func verifyReplay(ctx context.Context, tx pgx.Tx, job int64, token string, r monitor.Result) error {
	var same bool
	err := tx.QueryRow(ctx, `
		SELECT r.outcome=$3 AND r.http_status IS NOT DISTINCT FROM $4
		      AND r.latency_ms IS NOT DISTINCT FROM $5
		      AND r.error_message IS NOT DISTINCT FROM $6
		FROM check_jobs j JOIN check_results r ON r.job_id=j.id
		WHERE j.id=$1 AND j.lease_token::text=$2`, job, token, r.Outcome, r.HTTPStatus, r.LatencyMS, r.ErrorMessage).Scan(&same)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrStaleLease
	}
	if err != nil {
		return err
	}
	if !same {
		return ErrWrongRequest
	}
	return nil
}

func recordIncident(ctx context.Context, tx pgx.Tx, id string, event monitor.Event, failures int, checked time.Time, reason string) error {
	var incident string
	var err error
	if event == monitor.IncidentOpened {
		// The counter covers only the current streak. Jobs retired on pause
		// have no result and must not affect its first observation.
		err = tx.QueryRow(ctx, `
			INSERT INTO incidents(monitor_id,first_failure_at,opened_at,reason)
			SELECT $1,r.checked_at,$2,$3
			FROM check_jobs j JOIN check_results r ON r.job_id=j.id
			WHERE j.monitor_id=$1 ORDER BY j.id DESC LIMIT 1 OFFSET $4
			RETURNING id::text`, id, checked, reason, failures-1).Scan(&incident)
	} else {
		err = tx.QueryRow(ctx, `
			UPDATE incidents SET resolved_at=$2
			WHERE monitor_id=$1 AND resolved_at IS NULL RETURNING id::text`, id, checked).Scan(&incident)
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO notifications(incident_id,event_type,channel)
		VALUES ($1,$2,'discord')`, incident, event)
	return err
}

func (s Store) Incidents(ctx context.Context, id string) ([]monitor.Incident, error) {
	var exists bool
	if err := s.DB.QueryRow(ctx, "SELECT true FROM monitors WHERE id=$1", id).Scan(&exists); err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(ctx, `
		SELECT id::text,monitor_id::text,first_failure_at,opened_at,resolved_at,reason
		FROM incidents WHERE monitor_id=$1 ORDER BY opened_at DESC,id DESC`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (monitor.Incident, error) {
		i, err := pgx.RowToStructByPos[monitor.Incident](row)
		i.FirstFailureAt = i.FirstFailureAt.UTC()
		i.OpenedAt = i.OpenedAt.UTC()
		if i.ResolvedAt != nil {
			*i.ResolvedAt = i.ResolvedAt.UTC()
		}
		return i, err
	})
}
