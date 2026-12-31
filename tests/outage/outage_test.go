// Package outage verifies the packaged services in compose.demo.yaml.
package outage

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/AmirehsanK/pulse/internal/monitor"
	"github.com/jackc/pgx/v5"
)

const (
	api      = "http://127.0.0.1:8080"
	monitors = api + "/api/v1/monitors"
	target   = "http://127.0.0.1:9000"
	webhook  = "http://127.0.0.1:9100/messages"
)

func request(t *testing.T, method, url string, body any, status int, out any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, url, &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != status {
		t.Fatalf("%s %s returned %d, want %d", method, url, resp.StatusCode, status)
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatal(err)
		}
	}
}

func await(t *testing.T, what string, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(12 * time.Second)
	for !ready() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(150 * time.Millisecond)
	}
}

func demoDB(t *testing.T, ctx context.Context) *pgx.Conn {
	t.Helper()
	db, err := pgx.Connect(ctx, "host=127.0.0.1 port=5432 dbname=pulse user=pulse password=pulse-demo-only sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close(context.Background()) })
	return db
}

func TestOutage(t *testing.T) {
	if os.Getenv("PULSE_DEMO") != "1" {
		t.Skip("run inside the isolated Compose demo")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 70*time.Second)
	defer cancel()
	db := demoDB(t, ctx)
	var previous []string
	request(t, "GET", webhook, nil, 200, &previous)
	request(t, "PUT", target+"/mode/ok", nil, 204, nil)
	defer request(t, "PUT", target+"/mode/ok", nil, 204, nil)

	cfg := monitor.DefaultConfig()
	cfg.Name = "Checkout API"
	cfg.URL = target + "/health"
	cfg.IntervalSeconds = 4
	cfg.TimeoutSeconds = 2
	var m monitor.Record
	request(t, "POST", monitors, cfg, 201, &m)
	path := monitors + "/" + m.ID
	defer request(t, "DELETE", path, nil, 204, nil)
	var page struct {
		Checks []monitor.Check `json:"checks"`
	}
	for i, step := range []struct {
		code  int
		state monitor.Status
	}{{200, monitor.Up}, {503, monitor.Degraded}, {503, monitor.Degraded}, {503, monitor.Down}, {503, monitor.Down}, {200, monitor.Up}} {
		await(t, fmt.Sprintf("check %d", i+1), func() bool {
			request(t, "GET", path+"/checks", nil, 200, &page)
			return len(page.Checks) > i
		})
		c := page.Checks[0]
		request(t, "GET", path, nil, 200, &m)
		if len(page.Checks) != i+1 || c.HTTPStatus == nil || *c.HTTPStatus != step.code || m.Status != step.state {
			t.Fatalf("step %d: %d results, latest %+v, status %s", i+1, len(page.Checks), c, m.Status)
		}
		t.Logf("check %d, job %d, HTTP %d, %s", i+1, c.JobID, *c.HTTPStatus, m.Status)
		switch i {
		case 0:
			request(t, "PUT", target+"/mode/fail", nil, 204, nil)
		case 3:
			replay(t, ctx, db, c)
		case 4:
			request(t, "PUT", target+"/mode/ok", nil, 204, nil)
		}
	}
	request(t, "POST", path+"/pause", nil, 200, nil)
	verifyOutage(t, ctx, db, m.ID, page.Checks, len(previous))
}

// TestBrowserOutage is invoked only by compose exec in a fresh release project.
// Keep the lease and the internal submission inside the API container.
func TestBrowserOutage(t *testing.T) {
	action := os.Getenv("PULSE_BROWSER_OUTAGE")
	if action == "" {
		t.Skip("requires the browser release project")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	db := demoDB(t, ctx)
	var records []monitor.Record
	request(t, "GET", monitors, nil, 200, &records)
	if len(records) != 1 || records[0].Name != "Checkout API" || records[0].URL != target+"/health" {
		t.Fatal("expected only the browser fixture")
	}
	m := records[0]
	var page struct {
		Checks []monitor.Check `json:"checks"`
	}
	request(t, "GET", monitors+"/"+m.ID+"/checks", nil, 200, &page)
	switch action {
	case "replay":
		if len(page.Checks) != 4 || m.Status != monitor.Down {
			t.Fatal("expected the fourth check to open an incident")
		}
		replay(t, ctx, db, page.Checks[0])
	case "verify":
		if m.Status != monitor.Paused {
			t.Fatal("pause the monitor after recovery")
		}
		verifyOutage(t, ctx, db, m.ID, page.Checks, 0)
	default:
		t.Fatal("invalid browser outage action")
	}
}

func verifyOutage(t *testing.T, ctx context.Context, db *pgx.Conn, id string, history []monitor.Check, previous int) {
	t.Helper()
	if len(history) != 6 {
		t.Fatalf("expected six checks, got %d", len(history))
	}
	var incidents []monitor.Incident
	request(t, "GET", monitors+"/"+id+"/incidents", nil, 200, &incidents)
	if len(incidents) != 1 || incidents[0].ResolvedAt == nil {
		t.Fatalf("expected one resolved incident, got %+v", incidents)
	}
	incident := incidents[0]
	if !incident.FirstFailureAt.Equal(history[4].CheckedAt) || !incident.OpenedAt.Equal(history[2].CheckedAt) || !incident.ResolvedAt.Equal(history[0].CheckedAt) {
		t.Fatal("incident timestamps do not match checks 2, 4 and 6")
	}
	var checks, unique int
	err := db.QueryRow(ctx, `SELECT count(*),count(DISTINCT r.job_id) FROM check_results r
        JOIN check_jobs j ON j.id=r.job_id WHERE j.monitor_id=$1`, id).Scan(&checks, &unique)
	if err != nil || checks != 6 || unique != 6 {
		t.Fatalf("results %d, unique jobs %d, error %v", checks, unique, err)
	}
	await(t, "both delivery confirmations", func() bool {
		var queued, sent int
		err := db.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE status='sent' AND sent_at IS NOT NULL AND attempts=1)
            FROM notifications WHERE incident_id=$1 AND channel='discord'`, incident.ID).Scan(&queued, &sent)
		if err != nil || queued != 2 {
			t.Fatalf("queued %d notifications, error %v", queued, err)
		}
		return sent == 2
	})
	var messages []string
	request(t, "GET", webhook, nil, 200, &messages)
	if len(messages) != previous+2 {
		t.Fatalf("received %d new webhook calls, want 2", len(messages)-previous)
	}
	got := messages[previous:]
	if !strings.HasPrefix(got[0], "Down · Checkout API · ") || !strings.HasSuffix(got[0], "HTTP 503") ||
		!strings.HasPrefix(got[1], "Recovered · Checkout API · ") || !strings.Contains(got[1], "Outage duration") {
		t.Fatal("unexpected opening or recovery message")
	}
	t.Log("6 unique checks, 1 resolved incident, 2 queued alerts, 2 confirmed stub deliveries")
}

// Read back the original lease only in this isolated test. Repeat the exact
// worker observation through the API, including its measured latency.
func replay(t *testing.T, ctx context.Context, db *pgx.Conn, c monitor.Check) {
	t.Helper()
	var submission monitor.Submission
	err := db.QueryRow(ctx, `SELECT j.lease_token::text,r.outcome,r.http_status,r.latency_ms,r.error_message
        FROM check_jobs j JOIN check_results r ON r.job_id=j.id WHERE j.id=$1`, c.JobID).
		Scan(&submission.LeaseToken, &submission.Outcome, &submission.HTTPStatus, &submission.LatencyMS, &submission.ErrorMessage)
	if err != nil {
		t.Fatal(err)
	}
	request(t, "POST", fmt.Sprintf("%s/internal/v1/checks/%d/result", api, c.JobID), submission, 204, nil)
	t.Logf("replayed job %d", c.JobID)
}
