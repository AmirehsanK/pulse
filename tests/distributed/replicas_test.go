package distributed_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AmirehsanK/pulse/internal/api"
	"github.com/AmirehsanK/pulse/internal/broker"
	"github.com/AmirehsanK/pulse/internal/monitor"
	"github.com/AmirehsanK/pulse/internal/target"
)

func brokerURL(t *testing.T) string {
	t.Helper()
	url := os.Getenv("PULSE_TEST_AMQP_URL")
	if url == "" {
		t.Skip("set PULSE_TEST_AMQP_URL to a disposable RabbitMQ vhost")
	}
	return url
}

func buildWorker(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "worker")
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-race", "-o", bin, "../../cmd/worker").CombinedOutput(); err != nil {
		t.Fatalf("build worker: %s", out)
	}

	return bin
}

func startWorker(t *testing.T, ctx context.Context, bin, url, origin string) *exec.Cmd {
	t.Helper()
	cmd := exec.CommandContext(ctx, bin, "-concurrency=1")
	cmd.Env = []string{"PULSE_AMQP_URL=" + url, "PULSE_ALLOWED_ORIGINS=" + origin}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return cmd
}

func TestCompetingWorkers(t *testing.T) {
	url := brokerURL(t)
	s := database(t)
	bin := buildWorker(t)
	started := make(chan string, 2)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/changed" {
			w.WriteHeader(204)
			return
		}
		select {
		case <-release:
		case started <- r.URL.Path:
			<-release
		}
		w.WriteHeader(503)
	}))
	defer server.Close()
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	var sessions broker.Sessions
	handler := api.NewDistributedHandler(s.DB, target.Origins{server.URL: true}, sessions.Connected)
	claim := httptest.NewRecorder()
	handler.ServeHTTP(claim, httptest.NewRequest("POST", "/internal/v1/checks/claim", nil))
	if claim.Code != 404 {
		t.Fatal("HTTP poller can compete with scheduler")
	}
	update := func(method, path, body string) {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/monitors/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatalf("%s failed: %d %s", method, w.Code, w.Body)
		}
	}

	a := create(t, s, server.URL+"/first")
	b := create(t, s, server.URL+"/second")
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	var group sync.WaitGroup
	defer func() { cancel(); group.Wait() }()
	for range 2 {
		cmd := startWorker(t, ctx, bin, url, server.URL)
		group.Go(func() {
			if err := cmd.Wait(); ctx.Err() == nil {
				t.Errorf("worker exited early: %v", err)
			}
		})
	}
	// Leave an unpublished lease for the restarted scheduler to recover.
	if _, err := s.NextDispatch(ctx); err != nil {
		t.Fatal(err)
	}
	group.Go(func() { sessions.Collect(ctx, url, s) })
	group.Go(func() { sessions.Schedule(ctx, url, s) })

	// Neither one-slot worker can take the other's job before release.
	seen := map[string]bool{}
	deadline := time.After(12 * time.Second)
	for len(seen) < 2 {
		select {
		case path := <-started:
			seen[path] = true
		case <-deadline:
			t.Fatal("two concurrent probes did not arrive")
		}
	}
	if !seen["/first"] || !seen["/second"] {
		t.Fatal("unexpected probes")
	}
	update("POST", a+"/pause", "")
	update("PATCH", b, fmt.Sprintf(`{"url":"%s/changed","expected_status":204}`, server.URL))
	unblock()

	expect := func(id string, status monitor.Status, failures, count int) {
		t.Helper()
		end := time.Now().Add(10 * time.Second)
		for {
			m, err := s.Get(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			rows, err := s.History(ctx, id, nil, 10)
			if err != nil {
				t.Fatal(err)
			}
			if m.Status == status && m.ConsecutiveFailures == failures && len(rows) == count {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("wanted %s with %d failures and %d checks, got %s, %d, %d", status, failures, count, m.Status, m.ConsecutiveFailures, len(rows))
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	expect(b, monitor.Up, 0, 1)
	expect(a, monitor.Paused, 0, 0)
	update("POST", a+"/resume", "")
	expect(a, monitor.Degraded, 1, 1)
	update("PATCH", b, `{"expected_status":200}`)
	expect(b, monitor.Degraded, 1, 2)
}
