package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/config"
	"github.com/AhEhIOhYou/go-message/internal/httpapi"
	"github.com/AhEhIOhYou/go-message/internal/postgres"

	"github.com/AhEhIOhYou/go-message/internal/auth"
	authpostgres "github.com/AhEhIOhYou/go-message/internal/auth/postgres"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("api stoped unexpectedly", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	config, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	startupCtx, cancelStartup := context.WithTimeout(ctx, 5*time.Second)
	defer cancelStartup()

	pool, err := postgres.NewPool(startupCtx, config.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	defer pool.Close()

	users := authpostgres.NewUserRepository(pool)
	hasher := auth.Argon2idHasher{}
	authService := auth.NewService(users, hasher)
	loginService, err := auth.NewLoginService(users, hasher)
	if err != nil {
		return fmt.Errorf("create login service: %w", err)
	}

	tokens, err := auth.NewJWT(config.JWTSecret, 15*time.Minute)
	if err != nil {
		return fmt.Errorf("configure JWT: %w", err)
	}

	server := &http.Server{
		Addr:    config.HTTPAddr,
		Handler: httpapi.NewRouter(logger, pool, authService, loginService, tokens),
	}

	serverErr := make(chan error, 1)

	go func() {
		logger.Info("api start", "addr", server.Addr)
		serverErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}

		return fmt.Errorf("listen and serve: %w", err)

	case <-ctx.Done():
		logger.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	logger.Info("api stopped gracefully")

	return nil
}
