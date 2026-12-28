package api_test

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/AmirehsanK/pulse/internal/notification"
)

func (f *resultFixture) alert(want int) notification.Claim {
	f.t.Helper()
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, httptest.NewRequest("POST", "/internal/v1/notifications/claim", nil))
	var c notification.Claim
	if w.Code != want || (want == 200 && json.Unmarshal(w.Body.Bytes(), &c) != nil) {
		f.t.Fatalf("claim got %d %s, want %d", w.Code, w.Body, want)
	}
	return c
}

func (f *resultFixture) report(c notification.Claim, outcome string, delay int32, want int) {
	f.t.Helper()
	body, _ := json.Marshal(notification.Report{Token: c.Token, Outcome: outcome, RetryAfter: delay})
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, httptest.NewRequest("POST", "/internal/v1/notifications/"+c.ID+"/result", bytes.NewReader(body)))
	if w.Code != want {
		f.t.Fatalf("report got %d %s, want %d", w.Code, w.Body, want)
	}
}

func (f *resultFixture) due(id string) {
	f.t.Helper()
	if _, err := f.db.Exec(f.ctx, "UPDATE notifications SET next_attempt_at=now() WHERE id=$1", id); err != nil {
		f.t.Fatal(err)
	}
}

func TestOrderedNotificationDelivery(t *testing.T) {
	f := setupResults(t, 1)
	f.send(f.claim(), failedResult, 204)
	f.send(f.claim(), okResult, 204)
	c := f.alert(200)
	if c.Monitor != "Results" || c.Event != "incident.opened" || c.Reason != "HTTP 503" || c.OccurredAt.IsZero() {
		t.Fatal("missing opening details")
	}
	f.alert(204)
	f.report(c, "bad", 0, 400)
	f.report(c, "retry", 60, 204)
	f.alert(204)
	var delayed bool
	if err := f.db.QueryRow(f.ctx, "SELECT next_attempt_at>now()+interval '50 seconds' FROM notifications WHERE id=$1", c.ID).Scan(&delayed); err != nil || !delayed {
		t.Fatalf("delay %t, %v", delayed, err)
	}
	f.due(c.ID)
	retry := f.alert(200)
	if retry.ID != c.ID || retry.Token == c.Token {
		t.Fatal("wrong retry ownership")
	}
	f.report(c, "sent", 0, 409)
	f.report(retry, "sent", 0, 204)
	var sent time.Time
	if err := f.db.QueryRow(f.ctx, "SELECT sent_at FROM notifications WHERE id=$1", c.ID).Scan(&sent); err != nil {
		t.Fatal(err)
	}
	f.report(retry, "sent", 0, 204)
	f.report(retry, "retry", 0, 409)
	recovery := f.alert(200)
	if recovery.Event != "incident.resolved" || recovery.OccurredAt.Before(c.OccurredAt) {
		t.Fatal("wrong recovery")
	}
	f.report(recovery, "sent", 0, 204)
	f.alert(204)
	var count int
	if err := f.db.QueryRow(f.ctx, "SELECT count(*) FROM notifications WHERE status='sent' AND (id<>$1 OR sent_at=$2)", c.ID, sent).Scan(&count); err != nil || count != 2 {
		t.Fatalf("sent %d, %v", count, err)
	}
}

func TestNotificationAttemptLimit(t *testing.T) {
	for _, mode := range []string{"retry", "expired", "failed"} {
		t.Run(mode, func(t *testing.T) {
			f := setupResults(t, 1)
			f.send(f.claim(), failedResult, 204)
			limit := 5
			if mode == "failed" {
				limit = 1
			}
			for i := range limit {
				c := f.alert(200)
				if mode != "expired" {
					f.report(c, mode, 0, 204)
				}
				if i < limit-1 || mode == "expired" {
					f.due(c.ID)
				}
			}
			f.alert(204)
			var attempts int
			if err := f.db.QueryRow(f.ctx, "SELECT attempts FROM notifications WHERE status='failed' AND sent_at IS NULL").Scan(&attempts); err != nil || attempts != limit {
				t.Fatalf("attempts %d, %v", attempts, err)
			}
		})
	}
}

func TestConcurrentNotificationClaims(t *testing.T) {
	f := setupResults(t, 1)
	f.send(f.claim(), failedResult, 204)
	codes := make(chan int, 8)
	for range cap(codes) {
		go func() {
			w := httptest.NewRecorder()
			f.handler.ServeHTTP(w, httptest.NewRequest("POST", "/internal/v1/notifications/claim", nil))
			codes <- w.Code
		}()
	}
	owners := 0
	for range cap(codes) {
		switch code := <-codes; code {
		case 200:
			owners++
		case 204:
		default:
			t.Errorf("unexpected status %d", code)
		}
	}
	if owners != 1 {
		t.Errorf("got %d simultaneous owners", owners)
	}
}
