// Package broker transports v1 check messages. Each session has one consumer
// or scheduler and at most one outstanding publication.
package broker

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync/atomic"
	"time"

	checks "github.com/AmirehsanK/pulse/contracts/checks/v1"
	amqp "github.com/rabbitmq/amqp091-go"
)

const exchange = "pulse.checks"

type session struct {
	ch      *amqp.Channel
	returns <-chan amqp.Return
}

func run(ctx context.Context, url, role string, work func(context.Context, *session) error) {
	for ctx.Err() == nil {
		stage := "connect"
		conn, err := amqp.DialConfig(url, amqp.Config{Dial: amqp.DefaultDial(5 * time.Second), Heartbeat: 10 * time.Second})
		if err == nil {
			stop := context.AfterFunc(ctx, func() { conn.CloseDeadline(time.Now().Add(time.Second)) })
			stage = "declare topology"
			ch, err := conn.Channel()
			if err == nil && topology(ch) == nil && ch.Confirm(false) == nil {
				s := session{ch, ch.NotifyReturn(make(chan amqp.Return, 1))}
				stage = "process checks"
				work(ctx, &s)
			}
			stop()
			conn.CloseDeadline(time.Now().Add(time.Second))
		}
		if ctx.Err() == nil {
			// AMQP errors may contain connection details or message bodies.
			log.Printf("%s: failed to %s, reconnecting", role, stage)
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
		}
	}
}

func topology(ch *amqp.Channel) error {
	for _, ex := range []string{exchange, "pulse.retry", "pulse.dead"} {
		if err := ch.ExchangeDeclare(ex, "direct", true, false, false, false, nil); err != nil {
			return err
		}
	}
	bind := func(name, key, ex string, args amqp.Table) error {
		args["x-queue-type"] = "quorum"
		if _, err := ch.QueueDeclare(name, true, false, false, false, args); err != nil {
			return err
		}
		return ch.QueueBind(name, key, ex, false, nil)
	}
	for _, key := range []string{checks.RequestKey, checks.ResultKey} {
		name := "pulse." + key
		if err := bind(name+".dead", key, "pulse.dead", amqp.Table{}); err != nil {
			return err
		}
		args := amqp.Table{"x-dead-letter-exchange": "pulse.dead", "x-dead-letter-routing-key": key,
			"x-dead-letter-strategy": "at-least-once", "x-overflow": "reject-publish", "x-delivery-limit": int32(3)}
		if err := bind(name, key, exchange, args); err != nil {
			return err
		}
		for i := 1; i <= 2; i++ {
			suffix := fmt.Sprintf(".%d", i)
			args := amqp.Table{"x-message-ttl": int32(i * 1000), "x-dead-letter-exchange": exchange, "x-dead-letter-routing-key": key,
				"x-dead-letter-strategy": "at-least-once", "x-overflow": "reject-publish"}
			if err := bind(name+".retry"+suffix, key+suffix, "pulse.retry", args); err != nil {
				return err
			}
		}
	}
	return nil
}

func message(id, correlation string, body []byte) amqp.Publishing {
	return amqp.Publishing{ContentType: "application/json", DeliveryMode: amqp.Persistent, MessageId: id, CorrelationId: correlation, Body: body}
}

var errUndelivered = errors.New("negative confirm or mandatory return")

func (s *session) publish(ctx context.Context, ex, key string, msg amqp.Publishing) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	confirm, err := s.ch.PublishWithDeferredConfirmWithContext(ctx, ex, key, true, false, msg)
	if err != nil {
		return err
	}
	ok, err := confirm.WaitContext(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return errUndelivered
	}
	// RabbitMQ sends basic.return before basic.ack for an unroutable publish.
	select {
	case <-s.returns:
		return errUndelivered
	default:
		return nil
	}
}

func (s *session) consume(ctx context.Context, key string, active *atomic.Pointer[amqp.Channel], handle func(amqp.Delivery) error) error {
	if err := s.ch.Qos(1, 0, false); err != nil {
		return err
	}
	deliveries, err := s.ch.ConsumeWithContext(ctx, "pulse."+key, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	if active != nil {
		active.Store(s.ch)
		defer active.Store(nil)
	}
	log.Printf("consuming %s", key)
	for d := range deliveries {
		if d.ContentType != "application/json" || d.RoutingKey != key {
			err = d.Reject(false)
		} else {
			err = handle(d)
		}
		// Closing the connection requeues any delivery without a confirmed handoff.
		if err != nil {
			return err
		}
	}
	return errors.New("consumer closed")
}
