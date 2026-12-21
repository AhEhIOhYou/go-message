package notifications

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
)

type Dispatcher struct {
	repo    DeliveryRepository
	options webpush.Options
	logger  *slog.Logger
}

func NewDispatcher(
	repo DeliveryRepository,
	publicKey string,
	privateKey string,
	subscriber string,
	logger *slog.Logger,
) (*Dispatcher, error) {
	public, err := base64.RawURLEncoding.DecodeString(publicKey)
	if err != nil {
		return nil, errors.New("invalid VAPID public key")
	}

	private, err := base64.RawURLEncoding.DecodeString(privateKey)
	if err != nil || len(private) == 0 || len(private) > 32 {
		return nil, errors.New("invalid VAPID private key")
	}

	padded := make([]byte, 32)
	copy(padded[32-len(private):], private)

	key, err := ecdh.P256().NewPrivateKey(padded)
	if err != nil {
		return nil, errors.New("invalid VAPID private key")
	}

	if !bytes.Equal(key.PublicKey().Bytes(), public) {
		return nil, errors.New("VAPID keys do not match")
	}

	if subscriber == "" {
		return nil, errors.New("push subscriber is required")
	}

	return &Dispatcher{
		repo: repo,
		options: webpush.Options{
			VAPIDPublicKey:  publicKey,
			VAPIDPrivateKey: privateKey,
			Subscriber:      subscriber,
			TTL:             300,
			Urgency:         webpush.UrgencyHigh,
			HTTPClient: &http.Client{
				Timeout: 8 * time.Second,
				CheckRedirect: func(
					req *http.Request,
					via []*http.Request,
				) error {
					return http.ErrUseLastResponse
				},
			},
		},
		logger: logger,
	}, nil
}

func (d *Dispatcher) Deliver(
	ctx context.Context,
	chatID string,
	messageID string,
) error {
	targets, err := d.targets(ctx, chatID, messageID, "")
	if err != nil {
		return err
	}

	for _, target := range targets {
		if err := d.deliverOne(ctx, chatID, messageID, target); err != nil {
			return err
		}
	}

	return nil
}

func messagePayload(chatID, messageID, body string) ([]byte, error) {
	const previewLimit = 240
	if body == "" {
		body = "Вложение"
	} else if characters := []rune(body); len(characters) > previewLimit {
		body = string(characters[:previewLimit]) + "…"
	}

	return json.Marshal(map[string]any{
		"title": "Go Мессенджер",
		"body":  body,
		"tag":   "message:" + messageID,
		"data": map[string]string{
			"chat_id":    chatID,
			"message_id": messageID,
		},
	})
}

func (d *Dispatcher) targets(
	ctx context.Context,
	chatID string,
	messageID string,
	endpoint string,
) ([]Target, error) {
	queryCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	return d.repo.Targets(queryCtx, chatID, messageID, endpoint)
}

func (d *Dispatcher) send(
	ctx context.Context,
	target Target,
	messageID string,
	payload []byte,
) (int, time.Duration, error) {
	if !validEndpoint(target.Endpoint) {
		return http.StatusBadRequest, 0,
			errors.New("invalid stored push endpoint")
	}

	options := d.options
	options.Topic = strings.ReplaceAll(messageID, "-", "")

	response, err := webpush.SendNotificationWithContext(
		ctx,
		payload,
		&webpush.Subscription{
			Endpoint: target.Endpoint,
			Keys: webpush.Keys{
				P256dh: target.P256DH,
				Auth:   target.Auth,
			},
		},
		&options,
	)
	if err != nil {
		return 0, 0, err
	}
	defer response.Body.Close()

	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))

	return response.StatusCode,
		parseRetryAfter(response.Header.Get("Retry-After")),
		nil
}

func (d *Dispatcher) deliverOne(
	ctx context.Context,
	chatID string,
	messageID string,
	original Target,
) error {
	for attempt := 1; attempt <= 3; attempt++ {
		targets, err := d.targets(
			ctx, chatID, messageID, original.Endpoint,
		)
		if err != nil {
			return err
		}

		if len(targets) == 0 ||
			targets[0].SessionID != original.SessionID {
			return nil
		}

		target := targets[0]

		payload, err := messagePayload(chatID, messageID, target.Body)
		if err != nil {
			return err
		}

		status, retryAfter, err := d.send(
			ctx, target, messageID, payload,
		)

		if ctx.Err() != nil {
			return ctx.Err()
		}

		switch {
		case status >= 200 && status < 300:
			d.logger.Info("push accepted",
				"message_id", messageID,
				"status", status,
			)
			return nil

		case status == http.StatusNotFound ||
			status == http.StatusGone:
			removeCtx, cancel := context.WithTimeout(
				ctx, 3*time.Second,
			)
			err := d.repo.RemoveExpired(removeCtx, target)
			cancel()

			return err

		case status != 0 &&
			status != http.StatusRequestTimeout &&
			status != http.StatusTooManyRequests &&
			status < 500:
			d.logger.Warn("push rejected",
				"message_id", messageID,
				"status", status,
			)
			return nil
		}

		d.logger.Warn("push attempt failed",
			"message_id", messageID,
			"attempt", attempt,
			"status", status,
			"request_error", err != nil,
		)

		if attempt == 3 || retryAfter > time.Minute {
			return nil
		}

		delay := max(
			time.Duration(1<<attempt)*time.Second,
			retryAfter,
		)

		timer := time.NewTimer(delay)

		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()

		case <-timer.C:
		}
	}

	return nil
}

func parseRetryAfter(value string) time.Duration {
	if seconds, err := strconv.Atoi(value); err == nil && seconds >= 0 {
		return time.Duration(seconds) * time.Second
	}

	if date, err := http.ParseTime(value); err == nil {
		return max(time.Until(date), 0)
	}

	return 0
}
