package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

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

	// Optional HTTP health endpoint for free cloud PaaS Web Service probes (when PORT or SIM_HEALTH_ADDR is set).
	var healthSrv *http.Server
	if cfg.HealthAddr != "" {
		mux := http.NewServeMux()
		mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":       "ok",
				"device_count": cfg.DeviceCount,
			})
		})
		mux.HandleFunc("GET /", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("iot-simulator running\n"))
		})
		healthSrv = &http.Server{
			Addr:              cfg.HealthAddr,
			Handler:           mux,
			ReadHeaderTimeout: 5 * time.Second,
		}
		go func() {
			logger.Info("starting simulator health server", "addr", cfg.HealthAddr)
			if err := healthSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				logger.Warn("simulator health server stopped", "error", err)
			}
		}()
	}

	runner, err := sim.NewRunner(cfg, logger)
	if err != nil {
		logger.Error("failed to initialize simulator", "error", err)
		os.Exit(1)
	}
	if err := runner.Run(ctx); err != nil {
		logger.Error("simulator exited with error", "error", err)
		os.Exit(1)
	}

	if healthSrv != nil {
		sCtx, sCancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = healthSrv.Shutdown(sCtx)
		sCancel()
	}

	logger.Info("simulator stopped cleanly")
}
