package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/messages"
	"github.com/AhEhIOhYou/go-message/internal/realtime"
	"github.com/AhEhIOhYou/go-message/internal/realtime/outbox"
	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"
)

const exchange = "messenger.realtime"

type LoadMessage func(ctx context.Context, chatID, messageID string) (messages.Message, error)

type Relay struct {
	url    string
	pool   *pgxpool.Pool
	hub    *realtime.Hub
	load   LoadMessage
	logger *slog.Logger

	mu     sync.Mutex
	stream context.Context
}

func New(url string, pool *pgxpool.Pool, hub *realtime.Hub, load LoadMessage, logger *slog.Logger) *Relay {
	return &Relay{url: url, pool: pool, hub: hub, load: load, logger: logger}
}

func (r *Relay) StreamContext() context.Context {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stream
}

func (r *Relay) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := r.runConnection(ctx); err != nil && ctx.Err() == nil {
			r.logger.Warn("realtime broker disconnected", "error", err)
		}
		if !pause(ctx, time.Second) {
			return
		}
	}
}

func (r *Relay) runConnection(ctx context.Context) error {
	conn, socket, err := dialBroker(ctx, r.url)
	if err != nil {
		return fmt.Errorf("dial RabbitMQ: %w", err)
	}
	defer socket.Close()

	conn, err = amqp.DialConfig(r.url, amqp.Config{
		Heartbeat: 5 * time.Second,
		Dial: func(network, address string) (net.Conn, error) {
			dialer := net.Dialer{Timeout: 2 * time.Second}
			c, err := dialer.DialContext(ctx, network, address)
			if err != nil {
				return nil, err
			}
			_ = c.SetDeadline(time.Now().Add(3 * time.Second))
			socket = c
			return c, nil
		},
	})
	if err != nil {
		return fmt.Errorf("dial RabbitMQ: %w", err)
	}
	defer socket.Close()

	stop := context.AfterFunc(ctx, func() { _ = socket.Close() })
	defer stop()

	_ = socket.SetDeadline(time.Now().Add(3 * time.Second))
	in, err := conn.Channel()
	if err != nil {
		return err
	}
	if err := declarePushQueue(in); err != nil {
		return err
	}
	queue, err := in.QueueDeclare("", false, true, true, false, nil)
	if err != nil {
		return err
	}
	if err := in.QueueBind(queue.Name, "", exchange, false, nil); err != nil {
		return err
	}
	if err := in.Qos(32, 0, false); err != nil {
		return err
	}
	deliveries, err := in.Consume(queue.Name, "", false, false, false, false, nil)
	if err != nil {
		return err
	}

	publisher, err := conn.Channel()
	if err != nil {
		return err
	}
	if err := publisher.Confirm(false); err != nil {
		return err
	}
	_ = socket.SetDeadline(time.Time{})

	stream, cancel := context.WithCancel(ctx)
	r.mu.Lock()
	r.stream = stream
	r.mu.Unlock()

	published := make(chan error, 1)
	go func() {
		published <- r.publishLoop(stream, publisher, socket)
		close(published)
	}()
	defer func() {
		cancel()
		r.mu.Lock()
		r.stream = nil
		r.mu.Unlock()
		_ = socket.Close()
		<-published
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-published:
			return err
		case delivery, ok := <-deliveries:
			if !ok {
				return errors.New("RabbitMQ deliveries closed")
			}
			if err := r.consume(stream, delivery); err != nil {
				return err
			}
		}
	}
}

func (r *Relay) publishLoop(ctx context.Context, ch *amqp.Channel, socket net.Conn) error {
	for ctx.Err() == nil {
		attempt, cancel := context.WithTimeout(ctx, 3*time.Second)
		sent, err := outbox.PublishOne(attempt, r.pool, func(ctx context.Context, id string, payload []byte) error {
			stop := context.AfterFunc(ctx, func() { _ = socket.Close() })
			defer stop()

			confirm, err := ch.PublishWithDeferredConfirmWithContext(
				ctx, exchange, "", false, false, amqp.Publishing{
					ContentType:  "application/json",
					MessageId:    id,
					Body:         payload,
					DeliveryMode: amqp.Persistent,
					Timestamp:    time.Now(),
				},
			)
			if err != nil {
				return err
			}
			ok, err := confirm.WaitContext(ctx)
			if err != nil {
				return err
			}
			if !ok {
				return errors.New("RabbitMQ rejected publication")
			}
			return nil
		})
		cancel()

		if err != nil {
			return fmt.Errorf("publish outbox: %w", err)
		}
		if !sent && !pause(ctx, 250*time.Millisecond) {
			return ctx.Err()
		}
	}
	return ctx.Err()
}

func (r *Relay) consume(ctx context.Context, delivery amqp.Delivery) error {
	var event outbox.Event
	if err := json.Unmarshal(delivery.Body, &event); err != nil || event.Type != realtime.EventMessageCreated {
		r.logger.Warn("rejecting invalid realtime event")
		return delivery.Reject(false)
	}

	loadCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	message, err := r.load(loadCtx, event.ChatID, event.MessageID)
	if errors.Is(err, messages.ErrMessageUnavailable) {
		return delivery.Ack(false)
	}
	if err != nil {
		return fmt.Errorf("load realtime message: %w", err)
	}

	r.hub.MessageCreated(message)
	return delivery.Ack(false)
}

func pause(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func dialBroker(
	ctx context.Context,
	brokerURL string,
) (*amqp.Connection, net.Conn, error) {
	var socket net.Conn

	conn, err := amqp.DialConfig(brokerURL, amqp.Config{
		Heartbeat: 5 * time.Second,
		Dial: func(network, address string) (net.Conn, error) {
			dialer := net.Dialer{
				Timeout: 2 * time.Second,
			}

			c, err := dialer.DialContext(ctx, network, address)
			if err != nil {
				return nil, err
			}

			_ = c.SetDeadline(time.Now().Add(3 * time.Second))
			socket = c

			return c, nil
		},
	})

	if err != nil {
		if socket != nil {
			_ = socket.Close()
		}
		return nil, nil, err
	}

	return conn, socket, nil
}
