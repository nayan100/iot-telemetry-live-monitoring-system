package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"iot-backend/internal/model"
	"iot-backend/internal/storage"
	"iot-backend/internal/stream"
)

// ReadinessChecker checks downstream dependencies (e.g. MQTT broker connection).
type ReadinessChecker interface {
	IsConnected() bool
}

// Server exposes REST endpoints and the live WebSocket stream.
type Server struct {
	store      storage.Repository
	hub        *stream.Hub
	readiness  ReadinessChecker
	logger     *slog.Logger
	mux        *http.ServeMux
	corsOrigin string
}

// NewServer constructs the HTTP router with all API and health routes.
func NewServer(store storage.Repository, hub *stream.Hub, readiness ReadinessChecker, logger *slog.Logger) *Server {
	s := &Server{
		store:      store,
		hub:        hub,
		readiness:  readiness,
		logger:     logger,
		mux:        http.NewServeMux(),
		corsOrigin: "*",
	}
	s.routes()
	return s
}

// SetCORSOrigin configures the Access-Control-Allow-Origin response header.
func (s *Server) SetCORSOrigin(origin string) {
	if trimmed := strings.TrimSpace(origin); trimmed != "" {
		s.corsOrigin = trimmed
	}
}

// Handler returns the root HTTP handler wrapped in CORS middleware.
func (s *Server) Handler() http.Handler {
	return corsMiddleware(s.corsOrigin, s.mux)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealthz)
	s.mux.HandleFunc("GET /readyz", s.handleReadyz)
	s.mux.HandleFunc("GET /api/v1/devices", s.handleListDevices)
	s.mux.HandleFunc("GET /api/v1/devices/{id}/telemetry", s.handleDeviceTelemetry)
	s.mux.Handle("GET /ws/telemetry", s.hub)
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	dbOK := s.store.Ping(ctx) == nil
	mqttOK := s.readiness == nil || s.readiness.IsConnected()

	status := http.StatusOK
	state := "ready"
	if !dbOK || !mqttOK {
		status = http.StatusServiceUnavailable
		state = "not_ready"
	}

	writeJSON(w, status, map[string]any{
		"status":         state,
		"db_connected":   dbOK,
		"mqtt_connected": mqttOK,
		"ws_clients":     s.hub.ClientCount(),
	})
}

func (s *Server) handleListDevices(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()

	devices, err := s.store.ListDevices(ctx)
	if err != nil {
		s.logger.Error("failed to list devices", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to query devices"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"devices": devices})
}

func (s *Server) handleDeviceTelemetry(w http.ResponseWriter, r *http.Request) {
	deviceID := r.PathValue("id")
	if deviceID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing device id"})
		return
	}

	window, windowLabel, err := parseWindowParam(r.URL.Query().Get("window"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	points, err := s.store.GetDeviceHistory(ctx, deviceID, window)
	if err != nil {
		if errors.Is(err, storage.ErrDeviceNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "device not found"})
			return
		}
		s.logger.Error("failed to query device telemetry", "device_id", deviceID, "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to query telemetry"})
		return
	}

	if points == nil {
		points = []model.TelemetryPoint{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"device_id": deviceID,
		"window":    windowLabel,
		"points":    points,
	})
}

func parseWindowParam(raw string) (time.Duration, string, error) {
	if raw == "" {
		return time.Hour, "1h", nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d < time.Minute || d > 24*time.Hour {
		return 0, "", errors.New("window must be a valid duration between 1m and 24h (e.g. 1h)")
	}
	return d, raw, nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func parseAllowedOrigins(raw string) (wildcard bool, allowed map[string]struct{}, single string) {
	allowed = make(map[string]struct{})
	for _, part := range strings.Split(raw, ",") {
		o := strings.TrimRight(strings.TrimSpace(part), "/")
		if o == "" {
			continue
		}
		if o == "*" {
			return true, nil, "*"
		}
		allowed[o] = struct{}{}
		if len(allowed) == 1 {
			single = o
		} else {
			single = ""
		}
	}
	if len(allowed) == 0 {
		return true, nil, "*"
	}
	return false, allowed, single
}

func corsMiddleware(allowedOrigin string, next http.Handler) http.Handler {
	wildcard, allowed, single := parseAllowedOrigins(allowedOrigin)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if wildcard {
			w.Header().Set("Access-Control-Allow-Origin", "*")
		} else {
			w.Header().Add("Vary", "Origin")
			reqOrigin := strings.TrimRight(strings.TrimSpace(r.Header.Get("Origin")), "/")
			if reqOrigin != "" {
				if _, ok := allowed[reqOrigin]; ok {
					w.Header().Set("Access-Control-Allow-Origin", reqOrigin)
				}
			} else if single != "" {
				w.Header().Set("Access-Control-Allow-Origin", single)
			}
		}

		w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
