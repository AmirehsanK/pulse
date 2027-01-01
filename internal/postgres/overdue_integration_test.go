package postgres

import (
	"errors"
	"os"
	"testing"

	checks "github.com/AmirehsanK/pulse/contracts/checks/v1"
	"github.com/AmirehsanK/pulse/internal/monitor"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestOverdueFirstCheck(t *testing.T) {
	dsn := os.Getenv("PULSE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set PULSE_TEST_DATABASE_URL to an empty migrated database")
	}
	ctx := t.Context()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("invalid test database configuration")
	}
	defer db.Close()
	s := Store{DB: db}
	if rows, err := s.List(ctx); err != nil || len(rows) != 0 {
		t.Fatal("expected empty migrated database")
	}

	for _, transport := range []string{"HTTP", "RabbitMQ"} {
		t.Run(transport, func(t *testing.T) {
			cfg := monitor.DefaultConfig()
			cfg.Name = "First check"
			cfg.URL = "https://example.com/first"
			m, err := s.Create(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := s.Delete(ctx, m.ID); err != nil {
					t.Error(err)
				}
			}()

			checkFirstDeadline(t, db, m.ID)

			checkMissing := func(want bool) {
				t.Helper()
				rows, err := s.List(ctx)
				if err != nil || len(rows) != 1 {
					t.Fatalf("list: %v", err)
				}
				got := rows[0]
				if got.Stale != want || got.Status != monitor.Unknown ||
					got.LastCheckedAt != nil || got.LastHTTPStatus != nil || got.LatencyMS != nil ||
					got.ConsecutiveFailures != 0 || got.ActiveIncidentID != nil {
					t.Fatalf("expected missing first observation with stale=%v, got %+v", want, got)
				}
			}
			overdue := func() {
				t.Helper()
				if _, err := db.Exec(ctx, "UPDATE monitors SET next_check_at=now()-interval '1 hour' WHERE id=$1", m.ID); err != nil {
					t.Fatal(err)
				}
			}
			checkMissing(true)
			paused, err := s.SetPaused(ctx, m.ID, true)
			if err != nil || paused.Stale || paused.Status != monitor.Paused {
				t.Fatalf("pause: %+v %v", paused, err)
			}
			if _, err = s.SetPaused(ctx, m.ID, false); err != nil {
				t.Fatal(err)
			}
			checkMissing(false)

			overdue()
			_, submitOld := claimSuccess(t, s, transport)
			if _, err := s.Edit(ctx, m.ID, func(c *monitor.Config) error {
				c.URL = "https://example.com/changed"
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if err := submitOld(); !errors.Is(err, ErrStaleLease) {
				t.Fatalf("retired target: %v", err)
			}
			checkMissing(false)
			overdue()
			job, submitExpired := claimSuccess(t, s, transport)
			if _, err := db.Exec(ctx, "UPDATE check_jobs SET lease_expires_at=now() WHERE id=$1", job); err != nil {
				t.Fatal(err)
			}
			if err := submitExpired(); !errors.Is(err, ErrStaleLease) {
				t.Fatalf("expired lease: %v", err)
			}
			_, submitFresh := claimSuccess(t, s, transport)
			checkMissing(true)
			var effects bool
			err = db.QueryRow(ctx, `SELECT EXISTS(SELECT FROM check_results)
                OR EXISTS(SELECT FROM incidents) OR EXISTS(SELECT FROM notifications)`).Scan(&effects)
			if err != nil || effects {
				t.Fatalf("unexpected observation or incident effects: %v", err)
			}
			if err := submitFresh(); err != nil {
				t.Fatal(err)
			}
			for _, want := range []bool{false, true} {
				if want {
					overdue()
				}
				got, err := s.Get(ctx, m.ID)
				if err != nil || got.Stale != want || got.Status != monitor.Up ||
					got.LastCheckedAt == nil || got.LastHTTPStatus == nil || *got.LastHTTPStatus != 200 {
					t.Fatalf("expected accepted success with stale=%v, got %+v %v", want, got, err)
				}
			}
		})
	}
}

// Leave the check one microsecond overdue for the first list read.
func checkFirstDeadline(t *testing.T, db *pgxpool.Pool, id string) {
	t.Helper()
	ctx := t.Context()
	// now() is fixed inside the transaction, so equality is exact even on slow runners.
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	for _, offset := range []int{1, 0, -1} {
		_, err := tx.Exec(ctx, `UPDATE monitors SET next_check_at=now()
        - (interval_seconds+timeout_seconds)*interval '1 second'
        + $2::int*interval '1 microsecond' WHERE id=$1`, id, offset)
		if err != nil {
			t.Fatal(err)
		}
		got, err := scanMonitor(tx.QueryRow(ctx, selectMonitor+" WHERE m.id=$1", id))
		if err != nil || got.Stale != (offset < 0) {
			t.Fatalf("deadline offset %d us: stale=%v, err=%v", offset, got.Stale, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

// Return a deferred submission so the test can change the target or expire
// the lease between a claim and its result, without running a network probe.
func claimSuccess(t *testing.T, s Store, transport string) (int64, func() error) {
	t.Helper()
	ctx := t.Context()
	result := monitor.Result{Outcome: "success", HTTPStatus: new(200)}
	if transport == "HTTP" {
		l, err := s.ClaimCheck(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return l.JobID, func() error { return s.RecordResult(ctx, l.JobID, l.LeaseToken, result) }
	}
	d, err := s.NextDispatch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	req, err := checks.DecodeRequest(d.Body)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ConfirmDispatch(ctx, d); err != nil {
		t.Fatal(err)
	}
	return req.JobID, func() error { return s.RecordObservation(ctx, req.Observation(result)) }
}
