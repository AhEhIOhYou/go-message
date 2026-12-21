package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/realtime"
	"github.com/AhEhIOhYou/go-message/internal/realtime/outbox"
	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	pushQueue       = "messenger.push"
	pushGracePeriod = 3 * time.Second
)

func pushWait(publishedAt, now time.Time) time.Duration {
	if publishedAt.IsZero() {
		return pushGracePeriod
	}
	return min(max(publishedAt.Add(pushGracePeriod).Sub(now), 0), pushGracePeriod)
}

func declarePushQueue(ch *amqp.Channel) error {
	if err := ch.ExchangeDeclare(
		exchange, "fanout",
		true, false, false, false, nil,
	); err != nil {
		return err
	}

	if _, err := ch.QueueDeclare(
		pushQueue,
		true,
		false,
		false,
		false,
		amqp.Table{
			"x-queue-type":  "quorum",
			"x-message-ttl": int32(600000),
		},
	); err != nil {
		return err
	}

	return ch.QueueBind(
		pushQueue, "", exchange, false, nil,
	)
}

func RunPush(
	ctx context.Context,
	brokerURL string,
	dispatch func(context.Context, string, string) error,
	logger *slog.Logger,
) {
	for ctx.Err() == nil {
		err := runPushConnection(ctx, brokerURL, dispatch)

		if err != nil && ctx.Err() == nil {
			logger.Warn("push worker disconnected", "error", err)
		}

		if !pause(ctx, time.Second) {
			return
		}
	}
}

func runPushConnection(
	ctx context.Context,
	brokerURL string,
	dispatch func(context.Context, string, string) error,
) error {
	conn, socket, err := dialBroker(ctx, brokerURL)
	if err != nil {
		return err
	}

	defer socket.Close()

	stop := context.AfterFunc(ctx, func() {
		_ = socket.Close()
	})
	defer stop()

	ch, err := conn.Channel()
	if err != nil {
		return err
	}

	if err := declarePushQueue(ch); err != nil {
		return err
	}

	if err := ch.Qos(1, 0, false); err != nil {
		return err
	}

	deliveries, err := ch.Consume(
		pushQueue, "",
		false, false, false, false, nil,
	)
	if err != nil {
		return err
	}

	_ = socket.SetDeadline(time.Time{})

	stream, cancel := context.WithCancel(ctx)
	defer cancel()

	closed := ch.NotifyClose(make(chan *amqp.Error, 1))

	go func() {
		select {
		case <-closed:
			cancel()
		case <-stream.Done():
		}
	}()

	for {
		select {
		case <-stream.Done():
			return stream.Err()

		case delivery, ok := <-deliveries:
			if !ok {
				return errors.New("push deliveries closed")
			}

			var event outbox.Event

			err := json.Unmarshal(delivery.Body, &event)
			if err != nil || event.Type != realtime.EventMessageCreated {
				if err := delivery.Reject(false); err != nil {
					return err
				}
				continue
			}

			if delay := pushWait(delivery.Timestamp, time.Now()); delay > 0 && !pause(stream, delay) {
				return stream.Err()
			}

			err = dispatch(
				stream, event.ChatID, event.MessageID,
			)
			if err != nil {
				return err
			}

			if err := delivery.Ack(false); err != nil {
				return err
			}
		}
	}
}
