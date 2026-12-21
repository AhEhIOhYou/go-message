package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/attachments"
	attachmentspostgres "github.com/AhEhIOhYou/go-message/internal/attachments/postgres"
	"github.com/AhEhIOhYou/go-message/internal/attachments/s3store"
	"github.com/AhEhIOhYou/go-message/internal/auth"
	authpostgres "github.com/AhEhIOhYou/go-message/internal/auth/postgres"
	"github.com/AhEhIOhYou/go-message/internal/chats"
	chatspostgres "github.com/AhEhIOhYou/go-message/internal/chats/postgres"
	"github.com/AhEhIOhYou/go-message/internal/config"
	"github.com/AhEhIOhYou/go-message/internal/httpapi"
	authhttp "github.com/AhEhIOhYou/go-message/internal/httpapi/auth"
	"github.com/AhEhIOhYou/go-message/internal/notifications"
	notificationspostgres "github.com/AhEhIOhYou/go-message/internal/notifications/postgres"
	"github.com/AhEhIOhYou/go-message/internal/postgres"
	"github.com/AhEhIOhYou/go-message/internal/realtime"
	"github.com/AhEhIOhYou/go-message/internal/realtime/rabbitmq"

	"github.com/AhEhIOhYou/go-message/internal/messages"
	messagespostgres "github.com/AhEhIOhYou/go-message/internal/messages/postgres"

	wshttp "github.com/AhEhIOhYou/go-message/internal/httpapi/ws"

	usersapp "github.com/AhEhIOhYou/go-message/internal/users"
	userspostgres "github.com/AhEhIOhYou/go-message/internal/users/postgres"
)

type localUpdates struct{ *realtime.Hub }

func (localUpdates) MessageCreated(messages.Message) {}

func run(ctx context.Context, logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	startupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	pool, err := postgres.NewPool(startupCtx, cfg.DatabaseURL)
	cancel()

	if err != nil {
		return fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	defer pool.Close()

	users := authpostgres.NewUserRepository(pool)
	passwords := auth.Argon2idHasher{}

	registration := auth.NewService(users, passwords)

	authentication, err := auth.NewLoginService(users, passwords)
	if err != nil {
		return fmt.Errorf("create login service: %w", err)
	}

	tokens, err := auth.NewJWT(cfg.JWTSecret, 15*time.Minute)
	if err != nil {
		return fmt.Errorf("configure JWT: %w", err)
	}
	sessionRepo := authpostgres.NewSessionRepository(pool)
	sessions := authhttp.NewSessions(auth.NewSessions(sessionRepo, 30*24*time.Hour), cfg.SecureSessionCookie)

	hub := realtime.NewHub()
	defer hub.Close()

	stopHubShutdown := context.AfterFunc(ctx, hub.Close)
	defer stopHubShutdown()

	distributed := cfg.AMQPURL != ""
	messageRepository := messagespostgres.NewRepository(pool, distributed)

	var publisher messages.Publisher = hub
	if distributed {
		publisher = localUpdates{hub}
	}
	messageService := messages.NewService(messageRepository, publisher)

	socketHandler := wshttp.NewHandler(
		ctx,
		logger,
		tokens,
		messageService,
		hub,
	)

	if distributed {
		relay := rabbitmq.New(
			cfg.AMQPURL, pool, hub, messageRepository.LoadRealtimeMessage, logger,
		)
		socketHandler.UseBroker(relay.StreamContext, messageRepository.CanRead)

		relayCtx, stopRelay := context.WithCancel(ctx)
		relayDone := make(chan struct{})
		go func() {
			defer close(relayDone)
			relay.Run(relayCtx)
		}()

		defer func() {
			stopRelay()
			<-relayDone
		}()
	}

	groupRepository := chatspostgres.NewRepository(pool)
	chatService := chats.NewService(groupRepository, hub)

	profileRepo := userspostgres.NewRepository(pool)
	profileService := usersapp.NewService(profileRepo)

	var remote attachments.Store
	if cfg.S3Bucket != "" {
		storageCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		remote, err = s3store.New(storageCtx, cfg.S3Endpoint, cfg.S3Bucket, cfg.S3PathStyle)
		cancel()
		if err != nil {
			return fmt.Errorf("configure S3 attachments: %w", err)
		}
	}
	attachmentService, err := attachments.NewService(
		attachmentspostgres.NewRepository(pool),
		cfg.AttachmentsDir,
		cfg.AttachmentsBackend,
		remote,
	)
	if err != nil {
		return fmt.Errorf("configure attachments: %w", err)
	}

	pruneCtx, cancelPrune := context.WithCancel(ctx)
	pruneDone := make(chan struct{})
	go func() {
		defer close(pruneDone)

		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()

		for {
			select {
			case <-pruneCtx.Done():
				return
			case <-ticker.C:
				batchCtx, cancel := context.WithTimeout(pruneCtx, 5*time.Second)
				if err := sessionRepo.Prune(batchCtx); err != nil && pruneCtx.Err() == nil {
					logger.Error("prune sessions", "error", err)
				}
				cancel()
				batchCtx, cancel = context.WithTimeout(pruneCtx, 5*time.Second)
				err := attachmentService.Prune(batchCtx)
				cancel()
				if err != nil && pruneCtx.Err() == nil {
					logger.Error("prune attachments", "error", err)
				}
			}
		}
	}()
	defer func() {
		cancelPrune()
		<-pruneDone
	}()

	var notificationService *notifications.Service

	if cfg.PushPublicKey != "" ||
		cfg.PushPrivateKey != "" ||
		cfg.PushSubscriber != "" {

		if !distributed {
			return errors.New("RabbitMQ is required for push delivery")
		}

		repo := notificationspostgres.NewRepository(pool)

		notificationService, err = notifications.NewService(
			repo, cfg.PushPublicKey,
		)
		if err != nil {
			return fmt.Errorf("configure notifications: %w", err)
		}

		dispatcher, err := notifications.NewDispatcher(
			repo,
			cfg.PushPublicKey,
			cfg.PushPrivateKey,
			cfg.PushSubscriber,
			logger,
		)
		if err != nil {
			return fmt.Errorf("configure push dispatcher: %w", err)
		}

		pushCtx, stopPush := context.WithCancel(ctx)
		pushDone := make(chan struct{})

		go func() {
			defer close(pushDone)

			rabbitmq.RunPush(
				pushCtx,
				cfg.AMQPURL,
				dispatcher.Deliver,
				logger,
			)
		}()

		defer func() {
			stopPush()
			<-pushDone
		}()
	}

	handler, err := httpapi.NewRouter(httpapi.Dependencies{
		Logger:        logger,
		Database:      pool,
		Registrar:     registration,
		Authenticator: authentication,
		Tokens:        tokens,
		Sessions:      sessions,
		Chats:         chatService,
		Messages:      messageService,
		WebSocket:     socketHandler,
		Users:         profileService,
		Attachments:   attachmentService,
		Notifications: notificationService,
	})
	if err != nil {
		return fmt.Errorf("create HTTP router: %w", err)
	}

	server := &http.Server{
		Addr:    cfg.HTTPAddr,
		Handler: handler,
	}

	return serve(ctx, logger, server, socketHandler.Shutdown)
}
