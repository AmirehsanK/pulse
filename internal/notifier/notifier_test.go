package notifier

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AmirehsanK/pulse/internal/notification"
)

func sample() notification.Claim {
	at := time.Date(2026, 1, 1, 15, 0, 0, 0, time.FixedZone("local", 3*3600))
	return notification.Claim{ID: "test", Token: "attempt", Monitor: "Checkout @everyone", Event: "incident.opened",
		OccurredAt: at, FirstFailureAt: at.Add(-70 * time.Second), Reason: "HTTP 503", ExpiresAt: time.Now().Add(30 * time.Second)}
}

func TestWebhook(t *testing.T) {
	for _, tc := range []struct {
		code                  int
		header, body, outcome string
		delay                 int32
	}{
		{200, "", "", "sent", 0}, {204, "", "", "sent", 0}, {503, "", "", "retry", 0},
		{429, "9", `{"retry_after":8.1}`, "retry", 9}, {429, "", `{"retry_after":2.1}`, "retry", 3},
		{400, "", "", "failed", 0}, {404, "", "", "failed", 0}, {307, "", "", "failed", 0},
	} {
		t.Run(fmt.Sprint(tc.code), func(t *testing.T) {
			hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "POST" || r.URL.Query().Get("wait") != "true" || r.URL.Path != "/hook" {
					t.Error("wrong request")
				}
				var msg struct {
					Content  string
					Mentions struct{ Parse []string } `json:"allowed_mentions"`
				}
				if json.NewDecoder(r.Body).Decode(&msg) != nil || msg.Content != "Down · Checkout @everyone · 2026-01-01T12:00:00Z · HTTP 503" ||
					msg.Mentions.Parse == nil || len(msg.Mentions.Parse) != 0 {
					t.Errorf("bad message %+v", msg)
				}
				w.Header().Set("Retry-After", tc.header)
				w.Header().Set("Location", "/redirect")
				w.WriteHeader(tc.code)
				fmt.Fprint(w, tc.body)
			}))
			defer hook.Close()
			n, err := New("", hook.URL+"/hook")
			if err != nil {
				t.Fatal(err)
			}
			got := n.deliver(t.Context(), sample())
			if got.Outcome != tc.outcome || got.Token != "attempt" || got.RetryAfter != tc.delay {
				t.Fatalf("got %+v", got)
			}
		})
	}
	c := sample()
	c.Event = "incident.resolved"
	if got := message(c); got != "Recovered · Checkout @everyone · 2026-01-01T12:00:00Z · Outage duration 1m10s" {
		t.Fatal(got)
	}
}

func TestConfigurationRedactsSecret(t *testing.T) {
	for _, raw := range []string{"", "http://example.org/secret", "https://%zz/secret", "https://user:secret@example.org"} {
		if _, err := New("", raw); err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatalf("unexpected error %v", err)
		}
	}
}

func TestRetryReportOnly(t *testing.T) {
	var sends, reports atomic.Int32
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sends.Add(1)
		w.WriteHeader(204)
	}))
	defer hook.Close()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/internal/v1/notifications/claim":
			json.NewEncoder(w).Encode(sample())
		case "/internal/v1/notifications/test/result":
			var report notification.Report
			if json.NewDecoder(r.Body).Decode(&report) != nil || report.Outcome != "sent" || report.Token != "attempt" {
				t.Error("unexpected report")
			}
			if reports.Add(1) == 1 {
				w.WriteHeader(503)
				return
			}
			w.WriteHeader(204)
		default:
			t.Error("wrong endpoint")
			w.WriteHeader(404)
		}
	}))
	defer api.Close()
	n, err := New(api.URL, hook.URL)
	if err != nil {
		t.Fatal(err)
	}
	_, err = n.process(t.Context())
	if err != nil || sends.Load() != 1 || reports.Load() != 2 {
		t.Fatalf("sends %d reports %d err %v", sends.Load(), reports.Load(), err)
	}
}
