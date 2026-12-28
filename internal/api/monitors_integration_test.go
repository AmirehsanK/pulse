package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/AmirehsanK/pulse/internal/api"
	"github.com/AmirehsanK/pulse/internal/monitor"
	"github.com/AmirehsanK/pulse/internal/target"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestMonitorAPI(t *testing.T) {
	dsn := os.Getenv("PULSE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set PULSE_TEST_DATABASE_URL to a migrated test database")
	}
	ctx := t.Context()
	allowed, err := target.ParseOrigins("https://api.example.com")
	if err != nil {
		t.Fatal(err)
	}
	connect := func() *pgxpool.Pool {
		pool, err := pgxpool.New(ctx, dsn)
		if err != nil {
			t.Fatal("invalid test database configuration")
		}
		return pool
	}
	db := connect()
	defer func() { db.Close() }()
	handler := api.NewHandler(db, allowed)
	call := func(method, path, body string, want int, out any) {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/api/v1/monitors"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		handler.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, want, w.Body)
		}
		if out != nil {
			if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
		if want == 201 && w.Header().Get("Location") != "/api/v1/monitors/"+out.(*monitor.Record).ID {
			t.Fatal("missing or incorrect Location")
		}
		if want == 204 && w.Body.Len() != 0 {
			t.Fatal("expected empty delete response")
		}
	}

	for _, body := range []string{
		`{`,
		`{}`,
		`null`,
		`{"name":"only"}`,
		`{"name":" ","url":"https://api.example.com"}`,
		`{"name":"x","url":"http://localhost"}`,
		`{"name":"x","url":"https://api.example.com"}{}`,
	} {
		call("POST", "", body, 400, nil)
	}
	var m monitor.Record
	call("POST", "", `{"name":"Example","url":"https://api.example.com/health"}`, 201, &m)
	id := m.ID
	defer func() {
		if _, err := db.Exec(context.Background(), "DELETE FROM monitors WHERE id=$1", id); err != nil {
			t.Error(err)
		}
	}()
	path := "/" + id
	if id == "" || m.Status != monitor.Unknown || m.LastCheckedAt != nil || m.Stale || m.IntervalSeconds != 30 || m.TimeoutSeconds != 5 || m.FailureThreshold != 3 || m.ExpectedStatus != 200 {
		t.Fatalf("unexpected defaults: %+v", m)
	}
	var list []monitor.Record
	call("GET", "", "", 200, &list)
	found := false
	for _, item := range list {
		if item.ID == id {
			found = true
		}
	}
	if !found {
		t.Fatal("created monitor missing from list")
	}
	for _, patch := range []string{
		`{"url":"https://unapproved.example"}`,
		`{"interval_seconds":0}`,
		`{"interval_seconds":4}`,
		`{"timeout_seconds":30}`,
		`{"timeout_seconds":-1}`,
		`{"failure_threshold":0}`,
		`{"expected_status":600}`,
		`{"status":"down"}`,
		`{"name":null}`,
		`{"expected_status":"200"}`,
		`{}`,
	} {
		call("PATCH", path, patch, 400, nil)
	}
	call("PATCH", path, `{"name":"Updated","interval_seconds":60,"expected_status":204,"failure_threshold":2}`, 200, &m)
	if m.IntervalSeconds != 60 || m.TimeoutSeconds != 5 || m.FailureThreshold != 2 || m.URL != "https://api.example.com/health" {
		t.Fatalf("bad partial update: %+v", m)
	}

	// Discard the entire application handler and pool. Only PostgreSQL survives.
	db.Close()
	db = connect()
	handler = api.NewHandler(db, allowed)
	m = monitor.Record{}
	call("GET", path, "", 200, &m)
	if m.Name != "Updated" || m.ID != id || m.ExpectedStatus != 204 {
		t.Fatalf("lost changes after restart: %+v", m)
	}

	type page struct {
		Checks []monitor.Check `json:"checks"`
		Next   *int64          `json:"next_before"`
	}
	var empty page
	call("GET", path+"/checks", "", 200, &empty)
	if empty.Checks == nil || len(empty.Checks) != 0 || empty.Next != nil {
		t.Fatal("expected empty history array")
	}
	for _, q := range []string{"limit=0", "limit=101", "limit=bad", "before=-1", "before="} {
		call("GET", path+"/checks?"+q, "", 400, nil)
	}
	seed := func(offset int, outcome string, code any) int64 {
		t.Helper()
		var job int64
		err := db.QueryRow(ctx, `WITH job AS (
		    INSERT INTO check_jobs (monitor_id,scheduled_at,lease_expires_at,completed_at)
		    VALUES ($1,now()-$2::int*interval '1 minute',now(),now()) RETURNING id
		) INSERT INTO check_results(job_id,checked_at,outcome,http_status)
		  SELECT id,now()-$2::int*interval '1 minute',$3,$4 FROM job RETURNING job_id`, id, offset, outcome, code).Scan(&job)
		if err != nil {
			t.Fatal(err)
		}
		return job
	}
	first := seed(5, "success", 204)
	if _, err := db.Exec(ctx, `UPDATE monitors SET status='up',next_check_at=now()-interval '4 minutes' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	call("GET", path, "", 200, &m)
	if !m.Stale || m.Status != monitor.Up || m.LastHTTPStatus == nil || *m.LastHTTPStatus != 204 {
		t.Fatalf("bad stale success: %+v", m)
	}
	call("PATCH", path, `{"interval_seconds":600}`, 200, &m)
	if m.Stale {
		t.Fatal("patch returned stale flag from the previous interval")
	}
	second := seed(4, "failure", 503)
	third := seed(3, "timeout", nil)
	var p page
	call("GET", path+"/checks?limit=2", "", 200, &p)
	if len(p.Checks) != 2 || p.Checks[0].JobID != third || p.Checks[0].HTTPStatus != nil || p.Checks[1].JobID != second || p.Next == nil || *p.Next != second {
		t.Fatalf("bad first page: %+v", p)
	}
	seed(2, "failure", 503)
	call("GET", fmt.Sprintf("%s/checks?limit=2&before=%d", path, *p.Next), "", 200, &p)
	if len(p.Checks) != 1 || p.Checks[0].JobID != first || p.Next != nil {
		t.Fatalf("bad last page: %+v", p)
	}

	if _, err := db.Exec(ctx, `UPDATE monitors SET status='degraded',consecutive_failures=1 WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO check_jobs (monitor_id,scheduled_at,lease_expires_at)
		VALUES ($1,now(),now()+interval '10 seconds')`, id); err != nil {
		t.Fatal(err)
	}
	call("POST", path+"/pause", "", 200, &m)
	if m.Status != monitor.Paused || m.Stale {
		t.Fatalf("bad paused monitor: %+v", m)
	}
	call("POST", path+"/resume", "", 200, &m)
	if m.Status != monitor.Unknown || m.ConsecutiveFailures != 0 {
		t.Fatalf("bad resume: %+v", m)
	}
	var due bool
	if err := db.QueryRow(ctx, "SELECT EXISTS(SELECT FROM due_monitors WHERE id=$1)", id).Scan(&due); err != nil || !due {
		t.Fatalf("resume did not make monitor due: %v", err)
	}
	if _, err := db.Exec(ctx, `UPDATE monitors SET status='down',consecutive_failures=3 WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO incidents(monitor_id,first_failure_at,reason) VALUES ($1,now(),'unavailable')`, id); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"pause", "pause", "resume", "resume"} {
		call("POST", path+"/"+action, "", 200, &m)
		if m.ActiveIncidentID == nil || m.ConsecutiveFailures != 3 {
			t.Fatalf("%s lost incident: %+v", action, m)
		}
	}

	call("DELETE", path, "", 204, nil)
	call("GET", "/not-a-uuid", "", 400, nil)
	for _, tc := range []struct{ method, suffix, body string }{
		{"GET", "", ""}, {"PATCH", "", `{"name":"missing"}`}, {"DELETE", "", ""}, {"POST", "/pause", ""}, {"POST", "/resume", ""}, {"GET", "/checks", ""},
	} {
		call(tc.method, path+tc.suffix, tc.body, 404, nil)
	}
}
