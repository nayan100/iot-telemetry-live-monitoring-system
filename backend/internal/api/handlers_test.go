package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"iot-backend/internal/model"
	"iot-backend/internal/storage"
	"iot-backend/internal/stream"
)

type mockRepo struct {
	devices []model.DeviceSummary
	history map[string][]model.TelemetryPoint
	pingErr error
}

func (m *mockRepo) Ping(context.Context) error { return m.pingErr }
func (m *mockRepo) SaveTelemetry(context.Context, model.ValidatedTelemetry) error {
	return nil
}
func (m *mockRepo) ListDevices(context.Context) ([]model.DeviceSummary, error) {
	return m.devices, nil
}
func (m *mockRepo) GetDeviceHistory(_ context.Context, deviceID string, _ time.Duration) ([]model.TelemetryPoint, error) {
	pts, ok := m.history[deviceID]
	if !ok {
		return nil, storage.ErrDeviceNotFound
	}
	return pts, nil
}
func (m *mockRepo) PruneOldTelemetry(context.Context, time.Duration) (int64, error) {
	return 0, nil
}

type mockReady bool

func (r mockReady) IsConnected() bool { return bool(r) }

func TestAPIHandlers(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	hub := stream.NewHub(logger)
	repo := &mockRepo{
		devices: []model.DeviceSummary{
			{
				DeviceID:     "sensor-001",
				Location:     model.Location{Latitude: 12.9716, Longitude: 77.5946},
				TemperatureC: 24.6,
				HumidityPct:  58.2,
				LastSeenAt:   time.Date(2026, 12, 1, 9, 15, 0, 0, time.UTC),
			},
		},
		history: map[string][]model.TelemetryPoint{
			"sensor-001": {
				{
					Timestamp:    time.Date(2026, 12, 1, 9, 15, 0, 0, time.UTC),
					TemperatureC: 24.6,
					HumidityPct:  58.2,
				},
			},
		},
	}

	srv := NewServer(repo, hub, mockReady(true), logger)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Readyz
	resp, err := http.Get(ts.URL + "/readyz")
	if err != nil {
		t.Fatalf("GET /readyz: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /readyz, got %d", resp.StatusCode)
	}

	// 2. List devices
	resp, err = http.Get(ts.URL + "/api/v1/devices")
	if err != nil {
		t.Fatalf("GET /api/v1/devices: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	var devBody struct {
		Devices []model.DeviceSummary `json:"devices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&devBody); err != nil {
		t.Fatalf("decode devices: %v", err)
	}
	if len(devBody.Devices) != 1 || devBody.Devices[0].DeviceID != "sensor-001" {
		t.Fatalf("unexpected devices payload: %+v", devBody)
	}

	// 3. History valid
	respHist, err := http.Get(ts.URL + "/api/v1/devices/sensor-001/telemetry?window=1h")
	if err != nil {
		t.Fatalf("GET history: %v", err)
	}
	respHist.Body.Close()
	if respHist.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on valid history, got %d", respHist.StatusCode)
	}

	// 4. History invalid window
	respBadWin, err := http.Get(ts.URL + "/api/v1/devices/sensor-001/telemetry?window=999h")
	if err != nil {
		t.Fatalf("GET bad window: %v", err)
	}
	respBadWin.Body.Close()
	if respBadWin.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid window, got %d", respBadWin.StatusCode)
	}

	// 5. Unknown device
	resp404, err := http.Get(ts.URL + "/api/v1/devices/sensor-999/telemetry?window=1h")
	if err != nil {
		t.Fatalf("GET unknown device: %v", err)
	}
	resp404.Body.Close()
	if resp404.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 on unknown device, got %d", resp404.StatusCode)
	}
}

func TestCORSOriginNormalization(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	hub := stream.NewHub(logger)
	repo := &mockRepo{}

	srv := NewServer(repo, hub, mockReady(true), logger)
	srv.SetCORSOrigin("https://iot-telemetry-live-monitoring-syste.vercel.app/, http://localhost:5173/")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// Matching Vercel Origin (no trailing slash) must receive exact non-slash ACAO
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/healthz", nil)
	req.Header.Set("Origin", "https://iot-telemetry-live-monitoring-syste.vercel.app")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	resp.Body.Close()
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "https://iot-telemetry-live-monitoring-syste.vercel.app" {
		t.Fatalf("expected exact origin without trailing slash, got %q", got)
	}

	// Non-matching Origin must not receive ACAO
	reqBad, _ := http.NewRequest(http.MethodGet, ts.URL+"/healthz", nil)
	reqBad.Header.Set("Origin", "https://evil.example.com")
	respBad, err := http.DefaultClient.Do(reqBad)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	respBad.Body.Close()
	if got := respBad.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("expected empty ACAO for disallowed origin, got %q", got)
	}
}
