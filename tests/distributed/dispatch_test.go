// Package distributed checks the broker path on disposable services.
package distributed_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"testing"
	"time"

	checks "github.com/AmirehsanK/pulse/contracts/checks/v1"
	"github.com/AmirehsanK/pulse/internal/monitor"
	"github.com/AmirehsanK/pulse/internal/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func database(t *testing.T) postgres.Store {
	t.Helper()
	dsn := os.Getenv("PULSE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set PULSE_TEST_DATABASE_URL to a disposable migrated database")
	}
	db, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal("invalid test database configuration")
	}
	t.Cleanup(db.Close)
	store := postgres.Store{DB: db}
	if m, err := store.List(t.Context()); err != nil || len(m) != 0 {
		t.Fatal("expected empty migrated database")
	}
	return store
}

func create(t *testing.T, s postgres.Store, url string) string {
	t.Helper()
	cfg := monitor.DefaultConfig()
	cfg.URL = url
	cfg.Name = "Distributed check"
	cfg.IntervalSeconds = 120
	cfg.TimeoutSeconds = 15
	m, err := s.Create(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := s.Delete(ctx, m.ID); err != nil {
			t.Error(err)
		}
	})
	return m.ID
}

func TestPendingRestartAndLeaseFencing(t *testing.T) {
	s := database(t)
	ctx := t.Context()
	id := create(t, s, "https://example.com")
	next := func() (postgres.Dispatch, checks.Request) {
		t.Helper()
		d, err := s.NextDispatch(ctx)
		if err != nil {
			t.Fatal(err)
		}
		req, err := checks.DecodeRequest(d.Body)
		if err != nil || req.ID != d.ID || req.MonitorID != id {
			t.Fatal("invalid pending request")
		}
		return d, req
	}
	original, old := next()
	// Drop all connections before confirmation, then read the same durable event.
	s.DB.Reset()
	again, _ := next()
	if !bytes.Equal(original.Body, again.Body) {
		t.Fatal("restart changed unconfirmed message")
	}
	if _, err := s.DB.Exec(ctx, "UPDATE check_jobs SET lease_expires_at=now() WHERE id=$1", old.JobID); err != nil {
		t.Fatal(err)
	}
	current, req := next()
	if req.ID == old.ID || req.LeaseToken == old.LeaseToken || req.JobID != old.JobID || !req.ScheduledAt.Equal(old.ScheduledAt) {
		t.Fatal("incorrect lease rotation")
	}
	if err := s.ConfirmDispatch(ctx, original); err != nil {
		t.Fatal(err)
	}
	if pending, _ := next(); pending.ID != current.ID {
		t.Fatal("late confirmation erased a replacement")
	}
	if err := s.ConfirmDispatch(ctx, current); err != nil {
		t.Fatal(err)
	}
	if _, err := s.NextDispatch(ctx); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("confirmed job scheduled twice: %v", err)
	}
	failure := monitor.Result{Outcome: "failure", HTTPStatus: new(503)}
	if err := s.RecordObservation(ctx, old.Observation(failure)); !errors.Is(err, postgres.ErrStaleLease) {
		t.Fatalf("stale result: %v", err)
	}
	for _, mutate := range []func(*checks.Result){
		func(r *checks.Result) { r.RequestID = old.ID },
		func(r *checks.Result) { r.MonitorID = old.ID },
		func(r *checks.Result) { r.ScheduledAt = r.ScheduledAt.Add(time.Second) },
	} {
		r := req.Observation(failure)
		mutate(&r)
		if err := s.RecordObservation(ctx, r); !errors.Is(err, postgres.ErrWrongRequest) {
			t.Fatalf("bad correlation: %v", err)
		}
	}
	for range 2 {
		if err := s.RecordObservation(ctx, req.Observation(failure)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.RecordObservation(ctx, req.Observation(monitor.Result{Outcome: "success", HTTPStatus: new(200)})); !errors.Is(err, postgres.ErrWrongRequest) {
		t.Fatal("accepted conflicting replay")
	}
	got, err := s.Get(ctx, id)
	if err != nil || got.ConsecutiveFailures != 1 || got.Status != monitor.Degraded {
		t.Fatal("replay changed failure streak")
	}
	rows, err := s.History(ctx, id, nil, 10)
	if err != nil || len(rows) != 1 {
		t.Fatal("expected one observation")
	}
}
