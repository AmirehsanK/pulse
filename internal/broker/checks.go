package broker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	checks "github.com/AmirehsanK/pulse/contracts/checks/v1"
	"github.com/AmirehsanK/pulse/internal/monitor"
	"github.com/AmirehsanK/pulse/internal/postgres"
	"github.com/jackc/pgx/v5"
	amqp "github.com/rabbitmq/amqp091-go"
)

// Sessions tracks the API's two independent AMQP channels. The zero value
// reports both disconnected until each session has finished its setup.
type Sessions struct {
	publisher, consumer atomic.Pointer[amqp.Channel]
}

func (b *Sessions) Connected() (publisher, consumer bool) {
	p, c := b.publisher.Load(), b.consumer.Load()
	return p != nil && !p.IsClosed(), c != nil && !c.IsClosed()
}

// Schedule and Collect run independently so that backpressure on requests
// never prevents the API from committing incoming results.
func (b *Sessions) Schedule(ctx context.Context, url string, store postgres.Store) {
	run(ctx, url, "scheduler", func(ctx context.Context, s *session) error {
		b.publisher.Store(s.ch)
		defer b.publisher.Store(nil)
		// A closed idle channel must reconnect even when no publish is due.
		for ctx.Err() == nil {
			if s.ch.IsClosed() {
				return amqp.ErrClosed
			}
			d, err := store.NextDispatch(ctx)
			if errors.Is(err, pgx.ErrNoRows) {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(250 * time.Millisecond):
				}
				continue
			}
			if err != nil {
				return err
			}
			if err = s.publish(ctx, exchange, checks.RequestKey, message(d.ID, "", d.Body)); err != nil {
				return err
			}
			if err = store.ConfirmDispatch(ctx, d); err != nil {
				return err
			}
		}
		return ctx.Err()
	})
}

func (b *Sessions) Collect(ctx context.Context, url string, store postgres.Store) {
	run(ctx, url, "result consumer", func(ctx context.Context, s *session) error {
		return s.consume(ctx, checks.ResultKey, &b.consumer, func(d amqp.Delivery) error {
			r, err := checks.DecodeResult(d.Body)
			if err != nil || d.MessageId != r.ID || d.CorrelationId != r.RequestID {
				return d.Reject(false)
			}
			txctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			err = store.RecordObservation(txctx, r)
			switch {
			case err == nil, errors.Is(err, postgres.ErrStaleLease):
				return d.Ack(false)
			case errors.Is(err, postgres.ErrWrongRequest), errors.Is(err, postgres.ErrOutcomeMismatch):
				return d.Reject(false)
			default:
				return s.retry(ctx, d)
			}
		})
	})
}

func (s *session) retry(ctx context.Context, d amqp.Delivery) error {
	var attempt int32
	if raw, ok := d.Headers["pulse-retry"]; ok {
		n, ok := raw.(int32)
		if !ok || n < 0 || n >= 2 {
			return d.Reject(false)
		}
		attempt = n
	}
	msg := message(d.MessageId, d.CorrelationId, d.Body)
	msg.Headers = amqp.Table{"pulse-retry": attempt + 1}
	key := fmt.Sprintf("%s.%d", d.RoutingKey, attempt+1)
	if err := s.publish(ctx, "pulse.retry", key, msg); err != nil {
		return err
	}
	return d.Ack(false)
}

type Probe func(context.Context, monitor.Config) (monitor.Result, error)

func Work(ctx context.Context, url string, concurrency int, probe Probe) {
	var slots sync.WaitGroup
	for range concurrency {
		slots.Go(func() {
			run(ctx, url, "worker", func(ctx context.Context, s *session) error {
				return s.consume(ctx, checks.RequestKey, nil, func(d amqp.Delivery) error {
					req, err := checks.DecodeRequest(d.Body)
					if err != nil || req.ID != d.MessageId {
						return d.Reject(false)
					}
					lease, cancel := context.WithDeadline(ctx, req.LeaseExpiresAt)
					defer cancel()
					if lease.Err() != nil {
						return d.Ack(false)
					}
					value, err := probe(lease, req.Config)
					if ctx.Err() != nil {
						return ctx.Err()
					}
					if lease.Err() != nil {
						return d.Ack(false)
					}
					if err != nil {
						return d.Reject(false)
					}
					result := req.Observation(value)
					body, err := json.Marshal(result)
					if err != nil {
						return err
					}
					if err = s.publishResult(lease, message(result.ID, req.ID, body)); err != nil {
						return err
					}
					log.Printf("published result for job %d", req.JobID)
					return d.Ack(false)
				})
			})
		})
	}
	slots.Wait()
}

// Retry a refused publication with the exact observation. A broken channel
// instead leaves the request unacknowledged for broker redelivery.
func (s *session) publishResult(ctx context.Context, msg amqp.Publishing) error {
	for attempt := 1; ; attempt++ {
		err := s.publish(ctx, exchange, checks.ResultKey, msg)
		if !errors.Is(err, errUndelivered) || attempt == 3 {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt) * time.Second):
		}
	}
}
