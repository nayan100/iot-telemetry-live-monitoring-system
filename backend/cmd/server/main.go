package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"iot-backend/internal/api"
	"iot-backend/internal/config"
	"iot-backend/internal/mqtt"
	"iot-backend/internal/storage"
	"iot-backend/internal/stream"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid backend configuration", "error", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: cfg.LogLevel,
	}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	store, err := storage.NewPostgresStore(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("database initialization failed", "error", err)
		os.Exit(1)
	}
	defer store.Close()

	migCtx, migCancel := context.WithTimeout(ctx, 15*time.Second)
	if err := store.RunMigrations(migCtx); err != nil {
		migCancel()
		logger.Error("database migration failed", "error", err)
		os.Exit(1)
	}
	migCancel()
	logger.Info("database ready and migrations applied")

	hub := stream.NewHub(logger)
	consumer, err := mqtt.NewConsumer(cfg, store, hub, logger)
	if err != nil {
		logger.Error("mqtt consumer initialization failed", "error", err)
		os.Exit(1)
	}
	apiServer := api.NewServer(store, hub, consumer, logger)
	apiServer.SetCORSOrigin(cfg.CORSAllowedOrigin)

	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           apiServer.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	var wg sync.WaitGroup

	// 1. HTTP + WebSocket Server
	wg.Add(1)
	go func() {
		defer wg.Done()
		logger.Info("starting HTTP/WS server", "addr", cfg.HTTPAddr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server error", "error", err)
			stop()
		}
	}()

	// 2. MQTT Ingestion Consumer
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := consumer.Run(ctx); err != nil {
			logger.Error("mqtt consumer exited with error", "error", err)
			stop()
		}
	}()

	// 3. Periodic Telemetry Retention Pruning
	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				pCtx, pCancel := context.WithTimeout(context.Background(), 15*time.Second)
				deleted, err := store.PruneOldTelemetry(pCtx, cfg.RetentionDuration())
				pCancel()
				if err != nil {
					logger.Warn("telemetry retention cleanup failed", "error", err)
				} else if deleted > 0 {
					logger.Info("pruned expired telemetry rows", "deleted", deleted)
				}
			}
		}
	}()

	<-ctx.Done()
	logger.Info("shutdown signal received, draining HTTP and MQTT")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Warn("http server graceful shutdown error", "error", err)
	}

	wg.Wait()
	logger.Info("backend stopped cleanly")
}
