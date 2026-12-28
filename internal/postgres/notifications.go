package postgres

import (
	"context"

	"github.com/AmirehsanK/pulse/internal/notification"
)

const maxAttempts = 5

// ClaimNotification leases one alert without holding a lock during webhook I/O.
// A recovery waits for its opening alert to reach a terminal state.
func (s Store) ClaimNotification(ctx context.Context) (notification.Claim, error) {
	var c notification.Claim
	err := s.DB.QueryRow(ctx, `
        WITH exhausted AS (
            UPDATE notifications SET status='failed'
            WHERE channel='discord' AND status='sending' AND attempts >= $1
              AND next_attempt_at <= statement_timestamp()
        ), candidate AS (
            SELECT n.id FROM notifications n
            WHERE n.channel='discord' AND n.status IN ('pending','sending')
              AND n.attempts < $1 AND n.next_attempt_at <= statement_timestamp()
              AND (n.event_type='incident.opened' OR NOT EXISTS (
                  SELECT FROM notifications o WHERE o.incident_id=n.incident_id
                    AND o.channel=n.channel AND o.event_type='incident.opened'
                    AND o.status IN ('pending','sending')))
            ORDER BY n.next_attempt_at,n.id LIMIT 1 FOR UPDATE OF n SKIP LOCKED
        )
        UPDATE notifications n SET status='sending', attempts=n.attempts+1,
            lease_token=gen_random_uuid(),next_attempt_at=clock_timestamp()+interval '30 seconds'
        FROM candidate c, incidents i, monitors m
        WHERE n.id=c.id AND i.id=n.incident_id AND m.id=i.monitor_id
        RETURNING n.id::text,n.lease_token::text,n.next_attempt_at,m.name,n.event_type,
            CASE WHEN n.event_type='incident.opened' THEN i.opened_at ELSE i.resolved_at END,
            i.first_failure_at,i.reason`, maxAttempts).Scan(&c.ID, &c.Token, &c.ExpiresAt, &c.Monitor, &c.Event, &c.OccurredAt, &c.FirstFailureAt, &c.Reason)
	c.ExpiresAt = c.ExpiresAt.UTC()
	c.OccurredAt = c.OccurredAt.UTC()
	c.FirstFailureAt = c.FirstFailureAt.UTC()
	return c, err
}

// ReportNotification accepts only the current attempt. Repeating a successful
// acknowledgment preserves the original sent_at timestamp.
func (s Store) ReportNotification(ctx context.Context, id string, r notification.Report) error {
	tag, err := s.DB.Exec(ctx, `
        UPDATE notifications SET
          status=CASE WHEN $3='sent' THEN 'sent'
                      WHEN $3='retry' AND attempts < $5 THEN 'pending' ELSE 'failed' END,
          sent_at=CASE WHEN $3='sent' THEN coalesce(sent_at,clock_timestamp()) END,
          next_attempt_at=CASE WHEN $3='retry' THEN clock_timestamp() +
              greatest($4::integer, 1 << (attempts-1)) * interval '1 second' ELSE next_attempt_at END
        WHERE id=$1 AND channel='discord' AND lease_token=$2
          AND ((status='sending' AND next_attempt_at>statement_timestamp())
            OR (status='sent' AND $3='sent'))`, id, r.Token, r.Outcome, r.RetryAfter, maxAttempts)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrStaleLease
	}
	return nil
}
