package distributed_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	checks "github.com/AmirehsanK/pulse/contracts/checks/v1"
	"github.com/AmirehsanK/pulse/internal/broker"
	"github.com/AmirehsanK/pulse/internal/monitor"
	"github.com/AmirehsanK/pulse/internal/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"
)

const deadResults = "pulse." + checks.ResultKey + ".dead"

// Observe copies on an exclusive queue without competing with the API.
func observe(t *testing.T, ch *amqp.Channel, exchange string, keys ...string) string {
	t.Helper()
	q, err := ch.QueueDeclare("", false, false, true, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range keys {
		if err := ch.QueueBind(q.Name, key, exchange, false, nil); err != nil {
			t.Fatal(err)
		}
	}
	return q.Name
}

func receive(t *testing.T, ch *amqp.Channel, queue string) amqp.Delivery {
	t.Helper()
	end := time.Now().Add(12 * time.Second)
	for {
		d, ok, err := ch.Get(queue, true)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			return d
		}
		if time.Now().After(end) {
			t.Fatalf("timeout waiting for %s", queue)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func inject(t *testing.T, ch *amqp.Channel, d amqp.Delivery) {
	t.Helper()
	msg := amqp.Publishing{ContentType: "application/json", DeliveryMode: amqp.Persistent, MessageId: d.MessageId, CorrelationId: d.CorrelationId, Body: d.Body}
	if err := ch.Publish("pulse.checks", checks.ResultKey, true, false, msg); err != nil {
		t.Fatal(err)
	}
}

func TestDistributedOutage(t *testing.T) {
	url := brokerURL(t)
	s := database(t)
	bin := buildWorker(t)
	var probes, code atomic.Int32
	blocked := make(chan struct{})
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if probes.Add(1) == 1 {
			close(blocked)
			<-r.Context().Done()
			return
		}
		w.WriteHeader(int(code.Load()))
	}))
	defer target.Close()
	id := create(t, s, target.URL)
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	// Closing only this pool later simulates a persistent storage failure
	// without interrupting the scheduler or the independent assertions.
	pool, err := pgxpool.NewWithConfig(ctx, s.DB.Config())
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	defer pool.Close()
	var group sync.WaitGroup
	defer func() { cancel(); group.Wait() }()
	var sessions broker.Sessions
	group.Go(func() { sessions.Schedule(ctx, url, s) })
	group.Go(func() { sessions.Collect(ctx, url, postgres.Store{DB: pool}) })

	victim := startWorker(t, ctx, bin, url, target.URL)
	defer func() {
		if victim.ProcessState == nil {
			victim.Process.Kill()
			victim.Wait()
		}
	}()
	select {
	case <-blocked:
	case <-time.After(15 * time.Second):
		t.Fatal("first worker did not start its probe")
	}
	var job int64
	var request string
	if err := s.DB.QueryRow(ctx, "SELECT id,request_id::text FROM check_jobs WHERE monitor_id=$1 AND completed_at IS NULL", id).Scan(&job, &request); err != nil {
		t.Fatal(err)
	}
	if err := victim.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if victim.Wait() == nil {
		t.Fatal("expected worker to be killed")
	}

	conn, err := amqp.Dial(url)
	if err != nil {
		t.Fatal("cannot connect to test broker")
	}
	defer conn.Close()
	ch, err := conn.Channel()
	if err != nil {
		t.Fatal(err)
	}
	results := observe(t, ch, "pulse.checks", checks.ResultKey)
	code.Store(200)
	replacement := startWorker(t, ctx, bin, url, target.URL)
	group.Go(func() {
		if err := replacement.Wait(); ctx.Err() == nil {
			t.Errorf("replacement exited: %v", err)
		}
	})

	var delayed, duplicate amqp.Delivery
	for i, step := range []struct {
		code     int32
		status   monitor.Status
		failures int
	}{
		{200, monitor.Up, 0}, {503, monitor.Degraded, 1}, {503, monitor.Degraded, 2},
		{503, monitor.Down, 3}, {503, monitor.Down, 4}, {200, monitor.Up, 0},
	} {
		if i > 0 {
			// Advance only the due time. The real scheduler still leases and publishes.
			code.Store(step.code)
			if _, err := s.DB.Exec(ctx, "UPDATE monitors SET next_check_at=clock_timestamp() WHERE id=$1", id); err != nil {
				t.Fatal(err)
			}
		}
		d := receive(t, ch, results)
		r, err := checks.DecodeResult(d.Body)
		if err != nil || r.MonitorID != id || r.HTTPStatus == nil || *r.HTTPStatus != int(step.code) {
			t.Fatalf("unexpected observation at step %d", i+1)
		}
		if i == 0 && (r.JobID != job || r.RequestID != request || probes.Load() != 2) {
			t.Fatal("replacement did not complete the original delivery")
		}
		if i == 0 {
			t.Logf("replacement completed original job %d after worker kill", job)
		}
		end := time.Now().Add(8 * time.Second)
		for {
			m, err := s.Get(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if m.Status == step.status && m.ConsecutiveFailures == step.failures {
				break
			}
			if time.Now().After(end) {
				t.Fatalf("step %d: expected %s/%d, got %s/%d", i+1, step.status, step.failures, m.Status, m.ConsecutiveFailures)
			}
			time.Sleep(40 * time.Millisecond)
		}
		t.Logf("step %d: job %d HTTP %d %s, streak %d", i+1, r.JobID, step.code, step.status, step.failures)
		switch i {
		case 1:
			delayed = d
		case 3:
			duplicate = d
			inject(t, ch, duplicate)
			// Consume our own copy before awaiting the next worker publication.
			if receive(t, ch, results).MessageId != duplicate.MessageId {
				t.Fatal("missing duplicate")
			}
		}
	}

	inject(t, ch, delayed)
	// With one prefetch-one result consumer, the next rejected message is
	// a barrier proving the delayed failure was handled after recovery.
	bad := amqp.Delivery{MessageId: uuid.NewString(), Body: []byte("{")}
	inject(t, ch, bad)
	rejected := receive(t, ch, deadResults)
	if rejected.MessageId != bad.MessageId || rejected.Headers["pulse-retry"] != nil {
		t.Fatal("malformed result was not immediately quarantined")
	}

	t.Log("malformed result dead-lettered without retry")
	pool.Close()
	verifyRetries(t, ch, duplicate)
	verifyRecovery(t, ctx, s, id)
}

func verifyRetries(t *testing.T, ch *amqp.Channel, d amqp.Delivery) {
	t.Helper()
	retries := observe(t, ch, "pulse.retry", checks.ResultKey+".1", checks.ResultKey+".2")
	inject(t, ch, d)
	for _, step := range []struct {
		queue, key string
		attempt    int32
	}{
		{retries, checks.ResultKey + ".1", 1},
		{retries, checks.ResultKey + ".2", 2},
		{deadResults, checks.ResultKey, 2},
	} {
		got := receive(t, ch, step.queue)
		if got.RoutingKey != step.key || got.Headers["pulse-retry"] != step.attempt {
			t.Fatalf("expected %s retry %d, got %s retry %v", step.key, step.attempt, got.RoutingKey, got.Headers["pulse-retry"])
		}
		if got.MessageId != d.MessageId || got.CorrelationId != d.CorrelationId || !bytes.Equal(got.Body, d.Body) {
			t.Fatalf("observation changed at %s", step.key)
		}
		t.Logf("observed %s, retry %v", got.RoutingKey, got.Headers["pulse-retry"])
	}
}

func verifyRecovery(t *testing.T, ctx context.Context, s postgres.Store, id string) {
	t.Helper()
	m, err := s.Get(ctx, id)
	if err != nil || m.Status != monitor.Up || m.ConsecutiveFailures != 0 || m.ActiveIncidentID != nil {
		t.Fatal("late delivery changed recovery")
	}
	rows, err := s.History(ctx, id, nil, 10)
	if err != nil || len(rows) != 6 {
		t.Fatal("expected six checks")
	}
	incidents, err := s.Incidents(ctx, id)
	if err != nil || len(incidents) != 1 || incidents[0].ResolvedAt == nil {
		t.Fatal("expected one resolved incident")
	}
	var total, opened, resolved int
	err = s.DB.QueryRow(ctx, `SELECT count(*),
 count(*) FILTER (WHERE event_type='incident.opened' AND status='pending'),
 count(*) FILTER (WHERE event_type='incident.resolved' AND status='pending')
 FROM notifications WHERE incident_id=$1`, incidents[0].ID).Scan(&total, &opened, &resolved)
	if err != nil || total != 2 || opened != 1 || resolved != 1 {
		t.Fatal("expected one queued opening and one queued recovery")
	}
	t.Log("6 checks, 1 resolved incident, 2 queued notifications")
}
