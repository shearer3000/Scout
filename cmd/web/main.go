package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"scout/web"
	"scout/web/job"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	jobs := job.NewStore()
	go jobs.RunCleanup(ctx)
	runner := web.NewRunner(ctx, jobs, 2, 30*time.Minute)
	server := &http.Server{
		Addr:              listenAddress(),
		Handler:           web.NewServer(jobs, runner, logger, web.ServerOptions{SecureCookies: os.Getenv("SCOUT_SECURE_COOKIES") == "true"}),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("shutdown server", "error", err)
		}
	}()

	logger.Info("Scout web server listening", "address", server.Addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("serve Scout", "error", err)
		os.Exit(1)
	}
}

func listenAddress() string {
	if address := os.Getenv("SCOUT_ADDR"); address != "" {
		return address
	}
	return ":8080"
}
