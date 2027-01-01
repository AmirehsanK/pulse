package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AmirehsanK/pulse/internal/monitor"
	"github.com/AmirehsanK/pulse/internal/target"
)

func serve(t *testing.T, h http.HandlerFunc) string {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	return s.URL
}

func lease(url string) monitor.Lease {
	return monitor.Lease{
		JobID: 42, LeaseToken: "11ed12df-f28d-41d3-83ae-28b028556001",
		LeaseExpiresAt: time.Now().Add(time.Minute),
		Config:         monitor.Config{URL: url + "/health", ExpectedStatus: 200, TimeoutSeconds: 1},
	}
}

func TestProbe(t *testing.T) {
	for _, tc := range []struct {
		name     string
		code     int
		expected int32
		outcome  string
	}{
		{"ok", 200, 200, "success"},
		{"unavailable", 503, 200, "failure"},
		{"custom", 503, 503, "success"},
		{"unexpected OK", 200, 204, "failure"},
		{"timeout", 0, 200, "timeout"},
		{"connection closed", -1, 200, "failure"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			url := serve(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.Path != "/health" {
					t.Error("wrong request")
				}
				switch tc.code {
				case 0:
					<-r.Context().Done()
				case -1:
					panic(http.ErrAbortHandler)
				default:
					w.WriteHeader(tc.code)
				}
			})
			c := lease(url).Config
			c.ExpectedStatus = tc.expected
			got, err := New("", target.Origins{url: true}).Probe(t.Context(), c)
			if err != nil || got.Validate() != nil || got.Outcome != tc.outcome || got.LatencyMS == nil {
				t.Fatalf("got %+v, %v", got, err)
			}
			if tc.code > 0 && (got.HTTPStatus == nil || *got.HTTPStatus != tc.code) ||
				tc.code <= 0 && got.HTTPStatus != nil {
				t.Fatalf("incorrect status for %d", tc.code)
			}
			if tc.code == 0 && *got.LatencyMS < 950 {
				t.Errorf("timeout after %dms", *got.LatencyMS)
			}
		})
	}
}

func TestRejectUntrustedAndNeverFollowRedirect(t *testing.T) {
	var hits atomic.Int32
	forbidden := serve(t, func(http.ResponseWriter, *http.Request) { hits.Add(1) })
	trusted := serve(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, forbidden, http.StatusFound)
	})
	w := New(forbidden, target.Origins{trusted: true})
	if err := w.check(t.Context(), lease(forbidden)); err == nil {
		t.Fatal("accepted untrusted job")
	}
	got, err := w.Probe(t.Context(), lease(trusted).Config)
	if err != nil || got.Outcome != "failure" || got.HTTPStatus == nil || *got.HTTPStatus != 302 || hits.Load() != 0 {
		t.Fatalf("redirect result %+v, %v, forbidden hits %d", got, err, hits.Load())
	}
}

func TestClaimAndSubmit(t *testing.T) {
	for _, tc := range []struct {
		name      string
		responses []int
		success   bool
	}{
		{"retry", []int{503, 429, 204}, true},
		{"expired", []int{409}, false},
		{"invalid", []int{400}, false},
		{"limit", []int{503, 503, 503}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var probes, attempts atomic.Int32
			url := serve(t, func(http.ResponseWriter, *http.Request) { probes.Add(1) })
			job := lease(url)
			bodies := make(chan []byte, len(tc.responses))
			api := serve(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "POST" {
					t.Error("expected POST")
				}
				switch r.URL.Path {
				case "/internal/v1/checks/claim":
					json.NewEncoder(w).Encode(job)
				case "/internal/v1/checks/42/result":
					i := int(attempts.Add(1)) - 1
					if i >= len(tc.responses) {
						t.Error("extra submission")
						w.WriteHeader(400)
						return
					}
					payload, _ := io.ReadAll(r.Body)
					bodies <- payload
					w.WriteHeader(tc.responses[i])
				default:
					t.Errorf("wrong endpoint %s", r.URL.Path)
					w.WriteHeader(404)
				}
			})
			w := New(api, target.Origins{url: true})
			claimed, err := w.claim(t.Context())
			if err != nil || claimed == nil {
				t.Fatalf("claim: %v", err)
			}
			err = w.check(t.Context(), *claimed)
			if (err == nil) != tc.success || probes.Load() != 1 || len(bodies) != len(tc.responses) {
				t.Fatalf("probes %d, attempts %d, err %v", probes.Load(), len(bodies), err)
			}
			first := <-bodies
			var got monitor.Submission
			if json.Unmarshal(first, &got) != nil || got.LeaseToken != job.LeaseToken || got.Outcome != "success" || got.Validate() != nil {
				t.Fatalf("unexpected submission %s", first)
			}
			for len(bodies) > 0 {
				if !bytes.Equal(first, <-bodies) {
					t.Error("changed result on retry")
				}
			}
		})
	}
}

func TestRunBoundsClaimsAndCancelsProbes(t *testing.T) {
	started := make(chan struct{}, 3)
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		<-r.Context().Done()
	})
	var claims, submissions atomic.Int64
	api := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/checks/claim" {
			submissions.Add(1)
			w.WriteHeader(204)
			return
		}
		job := lease(url)
		job.JobID = claims.Add(1)
		job.Config.TimeoutSeconds = 30
		json.NewEncoder(w).Encode(job)
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() {
		New(api, target.Origins{url: true}).Run(ctx, 2)
		close(done)
	}()
	for range 2 {
		select {
		case <-started:
		case <-time.After(3 * time.Second):
			t.Fatal("two probes did not start")
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("worker ignored cancellation")
	}
	if claims.Load() != 2 || submissions.Load() != 0 {
		t.Fatalf("claims %d, submissions %d", claims.Load(), submissions.Load())
	}
}

func TestExpiredLeaseAndIdleQueue(t *testing.T) {
	var requests atomic.Int32
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusNoContent)
	})
	w := New(url, target.Origins{url: true})
	job := lease(url)
	job.LeaseExpiresAt = time.Now().Add(-time.Second)
	if err := w.check(t.Context(), job); err == nil || requests.Load() != 0 {
		t.Fatalf("expired lease made %d requests, err %v", requests.Load(), err)
	}
	if got, err := w.claim(t.Context()); err != nil || got != nil || requests.Load() != 1 {
		t.Fatalf("idle claim got %+v, %v", got, err)
	}
}
