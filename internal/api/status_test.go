package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/AmirehsanK/pulse/internal/api"
	"github.com/AmirehsanK/pulse/internal/monitor"
	"github.com/AmirehsanK/pulse/internal/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

const statusPath = "/api/v1/system/status"

func readStatus(t *testing.T, h http.Handler) map[string]any {
	t.Helper()
	w := httptest.NewRecorder()
	start := time.Now()
	h.ServeHTTP(w, httptest.NewRequest("GET", statusPath, nil))
	if time.Since(start) >= 2*time.Second || w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected status response: HTTP %d after %v", w.Code, time.Since(start))
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	// Keep this endpoint aggregate-only, including on dependency failures.
	fields := []string{
		"sampled_at", "transport", "database", "scheduler_publisher", "result_consumer",
		"enabled_monitors", "overdue_monitors", "oldest_overdue_seconds",
	}
	if len(body) != len(fields) {
		t.Fatal("unexpected status fields")
	}
	for _, key := range fields {
		if _, ok := body[key]; !ok {
			t.Fatalf("missing %s", key)
		}
	}
	stamp, _ := body["sampled_at"].(string)
	if when, err := time.Parse(time.RFC3339Nano, stamp); err != nil || when.Location() != time.UTC || when.Before(start) || when.After(time.Now()) {
		t.Fatal("invalid UTC sample time")
	}
	return body
}

func expectUnavailable(t *testing.T, body map[string]any) {
	t.Helper()
	if body["database"] != "unavailable" || body["enabled_monitors"] != nil ||
		body["overdue_monitors"] != nil || body["oldest_overdue_seconds"] != nil {
		t.Fatal("unavailable metrics must be null")
	}
}

func TestPartialSystemStatus(t *testing.T) {
	h := api.NewHandler(nil, nil)
	body := readStatus(t, h)
	expectUnavailable(t, body)
	if body["transport"] != "http" || body["scheduler_publisher"] != "not_applicable" || body["result_consumer"] != "not_applicable" {
		t.Fatal("HTTP mode reported broker sessions")
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", statusPath, nil))
	if w.Code != 405 {
		t.Fatal("status must be read-only")
	}
	var publisher, consumer bool
	h = api.NewDistributedHandler(nil, nil, func() (bool, bool) { return publisher, consumer })
	for _, states := range []struct {
		p, c         bool
		wantP, wantC string
	}{
		{false, false, "disconnected", "disconnected"},
		{true, false, "connected", "disconnected"},
		{false, true, "disconnected", "connected"},
		{true, true, "connected", "connected"},
	} {
		publisher, consumer = states.p, states.c
		body = readStatus(t, h)
		expectUnavailable(t, body)
		if body["transport"] != "rabbitmq" || body["scheduler_publisher"] != states.wantP || body["result_consumer"] != states.wantC {
			t.Fatal("incorrect session state")
		}
	}
}

func TestSystemStatusDatabase(t *testing.T) {
	dsn := os.Getenv("PULSE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	ctx := t.Context()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid test database configuration")
	}
	cfg.MaxConns = 1
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("cannot create test pool")
	}
	defer db.Close()
	store := postgres.Store{DB: db}
	h := api.NewHandler(db, nil)
	assertFleet := func(enabled, overdue float64) float64 {
		t.Helper()
		body := readStatus(t, h)
		age, ok := body["oldest_overdue_seconds"].(float64)
		if body["database"] != "available" || body["enabled_monitors"] != enabled ||
			body["overdue_monitors"] != overdue || !ok || (overdue == 0 && age != 0) {
			t.Fatalf("unexpected fleet summary: %v", body)
		}
		return age
	}
	assertFleet(0, 0)
	// Exhaust the pool to exercise the acquisition deadline, then recover
	// through the same handler without restarting the process.
	func() {
		conn, err := db.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Release()
		expectUnavailable(t, readStatus(t, h))
	}()
	assertFleet(0, 0)

	var ids []string
	defer func() {
		for _, id := range ids {
			if err := store.Delete(ctx, id); err != nil {
				t.Error(err)
			}
		}
	}()
	add := func() string {
		t.Helper()
		cfg := monitor.DefaultConfig()
		cfg.Name = "Status fixture"
		cfg.URL = "https://example.com/private"
		m, err := store.Create(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, m.ID)
		return m.ID
	}
	ageCheck := func(id string, seconds int) {
		t.Helper()
		if _, err := db.Exec(ctx, `UPDATE monitors
            SET next_check_at=now()-($2::int+interval_seconds+timeout_seconds)*interval '1 second' WHERE id=$1`, id, seconds); err != nil {
			t.Fatal(err)
		}
	}
	paused := add()
	ageCheck(paused, 300)
	if _, err := store.SetPaused(ctx, paused, true); err != nil {
		t.Fatal(err)
	}
	assertFleet(0, 0)
	add()
	assertFleet(1, 0)
	h = api.NewDistributedHandler(db, nil, func() (bool, bool) { return true, false })
	ageCheck(add(), 20)
	ageCheck(add(), 60)
	if age := assertFleet(3, 2); age < 60 || age >= 65 {
		t.Fatalf("oldest age %v", age)
	}
}
