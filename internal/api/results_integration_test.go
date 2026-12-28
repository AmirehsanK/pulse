package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/AmirehsanK/pulse/internal/api"
	"github.com/AmirehsanK/pulse/internal/monitor"
	"github.com/AmirehsanK/pulse/internal/postgres"
	"github.com/AmirehsanK/pulse/internal/target"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type resultFixture struct {
	t       *testing.T
	ctx     context.Context
	db      *pgxpool.Pool
	store   postgres.Store
	handler http.Handler
	id      string
}

func setupResults(t *testing.T, threshold int32) *resultFixture {
	t.Helper()
	dsn := os.Getenv("PULSE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set PULSE_TEST_DATABASE_URL to an empty migrated test database")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("invalid test database configuration")
	}
	t.Cleanup(db.Close)
	var empty bool
	if err := db.QueryRow(ctx, "SELECT NOT EXISTS(SELECT FROM monitors)").Scan(&empty); err != nil || !empty {
		t.Fatalf("result tests require an empty dedicated database: %v", err)
	}
	s := postgres.Store{DB: db}
	c := monitor.DefaultConfig()
	c.Name, c.URL, c.FailureThreshold = "Results", "https://api.example.com/ready", threshold
	m, err := s.Create(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Delete(context.Background(), m.ID); err != nil {
			t.Error(err)
		}
	})
	return &resultFixture{t, ctx, db, s, api.NewHandler(db, target.Origins{"https://api.example.com": true}), m.ID}
}

func (f *resultFixture) claim() monitor.Lease {
	f.t.Helper()
	if _, err := f.db.Exec(f.ctx, "UPDATE monitors SET next_check_at=clock_timestamp() WHERE id=$1", f.id); err != nil {
		f.t.Fatal(err)
	}
	l, err := f.store.ClaimCheck(f.ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	return l
}

func submit(h http.Handler, l monitor.Lease, observation string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	path := fmt.Sprintf("/internal/v1/checks/%d/result", l.JobID)
	body := fmt.Sprintf(`{"lease_token":%q,%s}`, l.LeaseToken, observation)
	h.ServeHTTP(w, httptest.NewRequest("POST", path, strings.NewReader(body)))
	return w
}

func (f *resultFixture) send(l monitor.Lease, observation string, want int) {
	f.t.Helper()
	if w := submit(f.handler, l, observation); w.Code != want {
		f.t.Fatalf("job %d: got %d %s, want %d", l.JobID, w.Code, w.Body, want)
	}
}

func (f *resultFixture) history() []monitor.Incident {
	f.t.Helper()
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/monitors/"+f.id+"/incidents", nil))
	var incidents []monitor.Incident
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &incidents) != nil || incidents == nil {
		f.t.Fatalf("invalid history: %d %s", w.Code, w.Body)
	}
	return incidents
}

func (f *resultFixture) assertState(status monitor.Status, streak, checks, incidents, alerts int) {
	f.t.Helper()
	m, err := f.store.Get(f.ctx, f.id)
	if err != nil {
		f.t.Fatal(err)
	}
	var results, events, pending int
	err = f.db.QueryRow(f.ctx, `
		SELECT (SELECT count(*) FROM check_results),
		       (SELECT count(*) FROM incidents),
		       (SELECT count(*) FROM notifications WHERE status='pending' AND channel='discord')`).Scan(&results, &events, &pending)
	if err != nil {
		f.t.Fatal(err)
	}
	if m.Status != status || m.ConsecutiveFailures != streak || results != checks || events != incidents || pending != alerts {
		f.t.Fatalf("got %s streak=%d checks=%d incidents=%d alerts=%d; want %s %d %d %d %d",
			m.Status, m.ConsecutiveFailures, results, events, pending, status, streak, checks, incidents, alerts)
	}
}

const (
	okResult      = `"outcome":"success","http_status":200,"latency_ms":17`
	failedResult  = `"outcome":"failure","http_status":503,"latency_ms":40`
	timeoutResult = `"outcome":"timeout","error_message":"deadline exceeded"`
)

func TestResultOutage(t *testing.T) {
	f := setupResults(t, 3)
	if len(f.history()) != 0 {
		t.Fatal("unexpected initial incident")
	}
	var opening monitor.Lease
	for i, step := range []struct {
		result                    string
		status                    monitor.Status
		streak, incidents, alerts int
	}{
		{okResult, monitor.Up, 0, 0, 0},
		{failedResult, monitor.Degraded, 1, 0, 0},
		{failedResult, monitor.Degraded, 2, 0, 0},
		{failedResult, monitor.Down, 3, 1, 1},
		{failedResult, monitor.Down, 4, 1, 1},
		{okResult, monitor.Up, 0, 1, 2},
	} {
		l := f.claim()
		f.send(l, step.result, 204)
		// Simulate a lost acknowledgment for every transition.
		f.send(l, step.result, 204)
		f.assertState(step.status, step.streak, i+1, step.incidents, step.alerts)
		if i == 3 {
			opening = l
			h := f.history()
			if len(h) != 1 || h[0].ResolvedAt != nil || h[0].Reason != "HTTP 503" {
				t.Fatalf("bad opening: %+v", h)
			}
		}
	}
	f.send(opening, failedResult, 204)
	f.send(opening, okResult, 409)
	opening.LeaseToken = "00000000-0000-0000-0000-000000000000"
	f.send(opening, failedResult, 409)
	f.assertState(monitor.Up, 0, 6, 1, 2)
	h := f.history()
	checks, err := f.store.History(f.ctx, f.id, nil, 10)
	if err != nil || len(checks) != 6 || len(h) != 1 {
		t.Fatalf("history mismatch: %v", err)
	}
	// History is newest first. The first failure is check 2 and detection is check 4.
	i := h[0]
	if i.MonitorID != f.id || !i.FirstFailureAt.Equal(checks[4].CheckedAt) || !i.OpenedAt.Equal(checks[2].CheckedAt) ||
		i.ResolvedAt == nil || !i.ResolvedAt.Equal(checks[0].CheckedAt) {
		t.Fatalf("incorrect timeline: %+v", i)
	}
}

func TestResultLeaseAndValidation(t *testing.T) {
	f := setupResults(t, 1)
	l := f.claim()
	unknown := l
	unknown.JobID += 100000
	f.send(unknown, okResult, 409)
	badToken := l
	badToken.LeaseToken = "00000000-0000-0000-0000-000000000000"
	f.send(badToken, okResult, 409)
	for _, bad := range []string{`"outcome":"missing"`, `"outcome":"timeout","http_status":500`, `"outcome":"success"`,
		`"outcome":"success","http_status":503`, `"outcome":"failure","http_status":200`, `"outcome":"failure"`,
		`"outcome":"success","http_status":200,"latency_ms":-1`, `"outcome":"failure","http_status":999`, okResult + `,"extra":1`} {
		f.send(l, bad, 400)
	}
	if _, err := f.db.Exec(f.ctx, "UPDATE check_jobs SET lease_expires_at=now() WHERE id=$1", l.JobID); err != nil {
		t.Fatal(err)
	}
	f.send(l, okResult, 409)
	retry, err := f.store.ClaimCheck(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	f.send(l, okResult, 409)
	if _, err := f.store.SetPaused(f.ctx, f.id, true); err != nil {
		t.Fatal(err)
	}
	f.send(retry, failedResult, 409)
	f.assertState(monitor.Paused, 0, 0, 0, 0)
	if _, err := f.store.SetPaused(f.ctx, f.id, false); err != nil {
		t.Fatal(err)
	}
	f.send(retry, failedResult, 409)
	old := f.claim()
	if _, err := f.store.Edit(f.ctx, f.id, func(c *monitor.Config) error { c.URL += "2"; return nil }); err != nil {
		t.Fatal(err)
	}
	f.send(old, okResult, 409)
	f.assertState(monitor.Unknown, 0, 0, 0, 0)
}

func TestResultRollback(t *testing.T) {
	f := setupResults(t, 1)
	l := f.claim()
	// Shadow the queue only on the failing connection. This forces the final
	// INSERT to fail without modifying the real table or other sessions.
	cfg := f.db.Config()
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
		_, err := c.Exec(ctx, `CREATE TEMP TABLE notifications
			(LIKE public.notifications INCLUDING ALL, CHECK (false))`)
		return err
	}
	broken, err := pgxpool.NewWithConfig(f.ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer broken.Close()
	if err := broken.Ping(f.ctx); err != nil {
		t.Fatal(err)
	}
	if w := submit(api.NewHandler(broken, nil), l, timeoutResult); w.Code != 500 {
		t.Fatalf("expected queue failure, got %d", w.Code)
	}
	f.assertState(monitor.Unknown, 0, 0, 0, 0)
	var intact bool
	err = f.db.QueryRow(f.ctx, `SELECT j.completed_at IS NULL AND m.next_check_at=j.scheduled_at AND m.last_job_id=0
		FROM check_jobs j JOIN monitors m ON m.id=j.monitor_id WHERE j.id=$1`, l.JobID).Scan(&intact)
	if err != nil || !intact {
		t.Fatalf("lease or schedule changed on rollback: %v", err)
	}
	f.send(l, timeoutResult, 204)
	f.assertState(monitor.Down, 1, 1, 1, 1)
}

func TestConcurrentResultReplay(t *testing.T) {
	f := setupResults(t, 1)
	l := f.claim()
	start := make(chan struct{})
	done := make(chan int, 8)
	for range 8 {
		go func() { <-start; done <- submit(f.handler, l, failedResult).Code }()
	}
	close(start)
	for range 8 {
		if code := <-done; code != 204 {
			t.Errorf("concurrent retry returned %d", code)
		}
	}
	f.assertState(monitor.Down, 1, 1, 1, 1)
}

func TestResultPauseAndRecovery(t *testing.T) {
	f := setupResults(t, 1)
	f.send(f.claim(), failedResult, 204)
	for _, paused := range []bool{true, false} {
		if _, err := f.store.SetPaused(f.ctx, f.id, paused); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.store.Edit(f.ctx, f.id, func(c *monitor.Config) error { c.FailureThreshold = 5; return nil }); err != nil {
		t.Fatal(err)
	}
	f.send(f.claim(), timeoutResult, 204)
	f.assertState(monitor.Down, 2, 2, 1, 1)
	f.send(f.claim(), okResult, 204)
	f.assertState(monitor.Up, 0, 3, 1, 2)
	if _, err := f.store.Edit(f.ctx, f.id, func(c *monitor.Config) error { c.FailureThreshold = 1; return nil }); err != nil {
		t.Fatal(err)
	}
	f.send(f.claim(), `"outcome":"failure","error_message":"connection refused"`, 204)
	f.assertState(monitor.Down, 1, 4, 2, 3)
	h := f.history()
	if len(h) != 2 || h[0].ResolvedAt != nil || h[1].ResolvedAt == nil || !h[0].FirstFailureAt.Equal(h[0].OpenedAt) {
		t.Fatalf("unexpected incident history: %+v", h)
	}
}

func TestResultRoutesUnavailable(t *testing.T) {
	h := api.NewHandler(nil, nil)
	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/v1/monitors/abc/incidents"},
		{"POST", "/internal/v1/checks/1/result"},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != 503 {
			t.Fatalf("%s: expected 503, got %d", tc.path, w.Code)
		}
	}
}
