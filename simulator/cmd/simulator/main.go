package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"iot-simulator/internal/config"
	"iot-simulator/internal/sim"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid simulator configuration", "error", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: cfg.LogLevel,
	}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	runner, err := sim.NewRunner(cfg, logger)
	if err != nil {
		logger.Error("failed to initialize simulator", "error", err)
		os.Exit(1)
	}
	if err := runner.Run(ctx); err != nil {
		logger.Error("simulator exited with error", "error", err)
		os.Exit(1)
	}

	logger.Info("simulator stopped cleanly")
}
