package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/AmirehsanK/pulse/internal/api"
	"github.com/AmirehsanK/pulse/internal/monitor"
	"github.com/AmirehsanK/pulse/internal/postgres"
	"github.com/AmirehsanK/pulse/internal/target"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const claimPath = "/internal/v1/checks/claim"

func TestClaimWithoutDatabase(t *testing.T) {
	w := httptest.NewRecorder()
	api.NewHandler(nil, nil).ServeHTTP(w, httptest.NewRequest(http.MethodPost, claimPath, nil))
	if w.Code != 503 {
		t.Fatalf("expected 503, got %d", w.Code)
	}
}

func TestClaimChecks(t *testing.T) {
	dsn := os.Getenv("PULSE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set PULSE_TEST_DATABASE_URL to an empty migrated test database")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("invalid test database configuration")
	}
	defer db.Close()
	var empty bool
	if err := db.QueryRow(ctx, "SELECT NOT EXISTS (SELECT FROM monitors)").Scan(&empty); err != nil || !empty {
		t.Fatalf("claim tests require an empty dedicated database: %v", err)
	}
	h := api.NewHandler(db, target.Origins{"https://api.example.com": true})
	store := postgres.Store{DB: db}
	config := monitor.Config{Name: "Probe", URL: "https://api.example.com/ready", IntervalSeconds: 90, TimeoutSeconds: 11, ExpectedStatus: 204, FailureThreshold: 2}
	var ids []string
	defer func() {
		for _, id := range ids {
			if _, err := db.Exec(context.Background(), "DELETE FROM monitors WHERE id=$1", id); err != nil {
				t.Error(err)
			}
		}
	}()
	create := func() string {
		t.Helper()
		m, err := store.Create(ctx, config)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, m.ID)
		return m.ID
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	claim := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequestWithContext(ctx, http.MethodPost, claimPath, nil))
		return w
	}
	assertEmpty := func() {
		t.Helper()
		if w := claim(); w.Code != 204 || w.Body.Len() != 0 {
			t.Fatalf("expected empty 204, got %d %s", w.Code, w.Body)
		}
	}
	// Release two callers together, then check the responses on the test goroutine.
	compete := func() monitor.Lease {
		t.Helper()
		start := make(chan struct{})
		out := make(chan *httptest.ResponseRecorder, 2)
		for range 2 {
			go func() { <-start; out <- claim() }()
		}
		close(start)
		a, b := <-out, <-out
		if a.Code == 204 {
			a, b = b, a
		}
		if a.Code != 200 || b.Code != 204 {
			t.Fatalf("expected one winner, got %d and %d", a.Code, b.Code)
		}
		var l monitor.Lease
		if err := json.Unmarshal(a.Body.Bytes(), &l); err != nil {
			t.Fatal(err)
		}
		if l.JobID <= 0 || l.LeaseToken == "" || l.Config != config || l.ScheduledAt.IsZero() || !l.LeaseExpiresAt.After(l.ScheduledAt) {
			t.Fatal("incomplete lease response")
		}
		return l
	}
	// Completion belongs to the result transaction. A rejected lease must change nothing.
	finish := func(l monitor.Lease) error {
		return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
			return postgres.CompleteLease(ctx, tx, l.JobID, l.LeaseToken)
		})
	}
	reject := func(l monitor.Lease) {
		t.Helper()
		if err := finish(l); !errors.Is(err, postgres.ErrStaleLease) {
			t.Fatalf("expected stale lease, got %v", err)
		}
	}

	assertEmpty()
	paused, future, deleted := create(), create(), create()
	if _, err := store.SetPaused(ctx, paused, true); err != nil {
		t.Fatal(err)
	}
	exec("UPDATE monitors SET next_check_at=now()+interval '1 hour' WHERE id=$1", future)
	if err := store.Delete(ctx, deleted); err != nil {
		t.Fatal(err)
	}
	assertEmpty()

	id := create()
	first := compete()
	if first.MonitorID != id {
		t.Fatal("claimed excluded monitor")
	}
	assertEmpty()
	exec("UPDATE check_jobs SET lease_expires_at=now()-interval '1 second' WHERE id=$1", first.JobID)
	reject(first)
	second := compete()
	if second.JobID != first.JobID || second.MonitorID != id || !second.ScheduledAt.Equal(first.ScheduledAt) || second.LeaseToken == first.LeaseToken {
		t.Fatal("reclaim must retain the job and rotate its token")
	}
	reject(first)
	assertEmpty()
	var count int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM check_jobs WHERE monitor_id=$1", id).Scan(&count); err != nil || count != 1 {
		t.Fatalf("reclaim left %d jobs: %v", count, err)
	}
	rollback := errors.New("simulated failure while storing observation")
	err = pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if err := postgres.CompleteLease(ctx, tx, second.JobID, second.LeaseToken); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("unexpected rollback: %v", err)
	}
	if err := finish(second); err != nil {
		t.Fatal(err)
	}
	reject(second)
	assertEmpty()
	var next time.Time
	err = db.QueryRow(ctx, "SELECT next_check_at FROM monitors WHERE id=$1", id).Scan(&next)
	if err != nil || !next.Equal(first.ScheduledAt.Add(time.Duration(config.IntervalSeconds)*time.Second)) {
		t.Fatalf("incorrect next check after completion: %v (%v)", next, err)
	}
	exec("UPDATE monitors SET next_check_at=now()-interval '1 hour' WHERE id=$1", id)
	late := compete()
	if late.JobID == first.JobID {
		t.Fatal("new schedule reused a finished job")
	}
	if err := finish(late); err != nil {
		t.Fatal(err)
	}
	assertEmpty() // Skip missed intervals instead of immediately replaying them.

	// A worker must skip a monitor already locked by another transaction.
	blocked, available := create(), create()
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(ctx, "SELECT id FROM monitors WHERE id=$1 FOR UPDATE", blocked); err != nil {
		t.Fatal(err)
	}
	l := compete()
	if l.MonitorID != available {
		t.Fatal("did not skip locked monitor")
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetPaused(ctx, available, true); err != nil {
		t.Fatal(err)
	}
	reject(l)
	last := compete()
	if last.MonitorID != blocked {
		t.Fatal("unlocked monitor was not claimed")
	}
	if err := store.Delete(ctx, blocked); err != nil {
		t.Fatal(err)
	}
	reject(last)
	assertEmpty()
}
