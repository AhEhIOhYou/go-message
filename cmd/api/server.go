package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

func serve(
	ctx context.Context,
	logger *slog.Logger,
	server *http.Server,
	shutdownWS func(context.Context) error,
) error {
	serverErr := make(chan error, 1)

	go func() {
		logger.Info("api starting", "addr", server.Addr)
		serverErr <- server.ListenAndServe()
	}()

	var listenErr error
	serverExited := false

	select {
	case listenErr = <-serverErr:
		serverExited = true

	case <-ctx.Done():
		logger.Info("shutdown requested")
	}

	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer cancel()

	wsErr := make(chan error, 1)

	go func() {
		wsErr <- shutdownWS(shutdownCtx)
	}()

	httpErr := server.Shutdown(shutdownCtx)
	if httpErr != nil {
		_ = server.Close()
	}

	socketErr := <-wsErr

	if !serverExited {
		listenErr = <-serverErr
	}

	var result error

	if listenErr != nil && !errors.Is(listenErr, http.ErrServerClosed) {
		result = errors.Join(
			result,
			fmt.Errorf("listen and serve: %w", listenErr),
		)
	}

	if httpErr != nil {
		result = errors.Join(
			result,
			fmt.Errorf("shutdown HTTP: %w", httpErr),
		)
	}

	if socketErr != nil {
		result = errors.Join(
			result,
			fmt.Errorf("shutdown WebSocket: %w", socketErr),
		)
	}

	if result != nil {
		return result
	}

	logger.Info("api stopped gracefully")
	return nil
}
