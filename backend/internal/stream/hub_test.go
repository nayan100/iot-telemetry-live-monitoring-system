package stream

import (
	"io"
	"log/slog"
	"testing"

	"iot-backend/internal/model"
)

func TestHubBroadcastAndSlowClientEviction(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	hub := NewHub(logger)

	fast := &Client{send: make(chan []byte, 4)}
	slow := &Client{send: make(chan []byte, 1)}

	hub.Register(fast)
	hub.Register(slow)

	if hub.ClientCount() != 2 {
		t.Fatalf("expected 2 clients, got %d", hub.ClientCount())
	}

	msg := model.WSMessage{
		Type: "telemetry",
		Data: model.TelemetryPayload{
			DeviceID:     "sensor-001",
			Timestamp:    "2026-12-01T09:15:00Z",
			TemperatureC: 24.6,
			HumidityPct:  58.2,
			Location:     model.Location{Latitude: 12.97, Longitude: 77.59},
		},
	}

	// First broadcast fits in both buffers.
	hub.Broadcast(msg)
	// Second broadcast overflows slow client's cap=1 buffer and evicts it.
	hub.Broadcast(msg)

	if hub.ClientCount() != 1 {
		t.Fatalf("expected slow client to be evicted leaving 1 client, got %d", hub.ClientCount())
	}

	if len(fast.send) != 2 {
		t.Fatalf("expected fast client to receive 2 frames, got %d", len(fast.send))
	}
}
