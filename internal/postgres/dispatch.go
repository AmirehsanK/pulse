package postgres

import (
	"context"
	"encoding/json"
	"errors"

	checks "github.com/AmirehsanK/pulse/contracts/checks/v1"
	"github.com/AmirehsanK/pulse/internal/monitor"
	"github.com/jackc/pgx/v5"
)

type Dispatch struct {
	ID    string
	JobID int64
	Body  []byte
}

// NextDispatch returns the original bytes on restart, including after a lost
// broker confirm. No database transaction spans a network publish. Concurrent
// publishers may send the same event, but cannot create a second live lease.
func (s Store) NextDispatch(ctx context.Context) (Dispatch, error) {
	var d Dispatch
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT request_id::text,id,pending_request FROM check_jobs
   WHERE pending_request IS NOT NULL AND completed_at IS NULL AND lease_expires_at>clock_timestamp()
   ORDER BY id LIMIT 1`).Scan(&d.ID, &d.JobID, &d.Body)
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		var lease monitor.Lease
		if err := claim(ctx, tx, &lease); err != nil {
			return err
		}
		req := checks.NewRequest(lease)
		d.ID, d.JobID = req.ID, req.JobID
		d.Body, err = json.Marshal(req)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE check_jobs SET request_id=$2,pending_request=$3 WHERE id=$1`, d.JobID, d.ID, d.Body)
		return err
	})
	return d, err
}

// A late confirm for an expired claim must not clear a replacement request.
func (s Store) ConfirmDispatch(ctx context.Context, d Dispatch) error {
	_, err := s.DB.Exec(ctx, `UPDATE check_jobs SET pending_request=NULL WHERE id=$1 AND request_id=$2`, d.JobID, d.ID)
	return err
}

var ErrWrongRequest = errors.New("result does not match dispatched request")

// RecordObservation checks broker correlation before entering the same
// transaction as HTTP submissions. A reclaim always rotates the token, so
// CompleteLease also fences a reclaim between these two operations.
func (s Store) RecordObservation(ctx context.Context, r checks.Result) error {
	var matches bool
	err := s.DB.QueryRow(ctx, `SELECT monitor_id=$3 AND scheduled_at=$4 AND request_id=$5
  FROM check_jobs WHERE id=$1 AND lease_token=$2 AND request_id IS NOT NULL`,
		r.JobID, r.LeaseToken, r.MonitorID, r.ScheduledAt, r.RequestID).Scan(&matches)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrStaleLease
	}
	if err != nil {
		return err
	}
	if !matches {
		return ErrWrongRequest
	}
	return s.RecordResult(ctx, r.JobID, r.LeaseToken, r.Result)
}
