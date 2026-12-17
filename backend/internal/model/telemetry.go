package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

var deviceIDPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

// Location represents WGS84 GPS coordinates.
type Location struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// TelemetryPayload is the incoming MQTT JSON message and outbound WS telemetry shape.
type TelemetryPayload struct {
	DeviceID     string   `json:"device_id"`
	Timestamp    string   `json:"timestamp"`
	TemperatureC float64  `json:"temperature_c"`
	HumidityPct  float64  `json:"humidity_pct"`
	Location     Location `json:"location"`
}

// ValidatedTelemetry is the normalized domain representation after strict validation.
type ValidatedTelemetry struct {
	DeviceID     string
	RecordedAt   time.Time
	TemperatureC float64
	HumidityPct  float64
	Location     Location
}

// ToPayload converts a validated record back into the wire JSON structure.
func (v ValidatedTelemetry) ToPayload() TelemetryPayload {
	return TelemetryPayload{
		DeviceID:     v.DeviceID,
		Timestamp:    v.RecordedAt.UTC().Format(time.RFC3339),
		TemperatureC: v.TemperatureC,
		HumidityPct:  v.HumidityPct,
		Location:     v.Location,
	}
}

// DeviceSummary represents a device and its latest reading for REST hydration.
type DeviceSummary struct {
	DeviceID     string    `json:"device_id"`
	Location     Location  `json:"location"`
	TemperatureC float64   `json:"temperature_c"`
	HumidityPct  float64   `json:"humidity_pct"`
	LastSeenAt   time.Time `json:"last_seen_at"`
}

// TelemetryPoint represents a single historical reading in a time-series query.
type TelemetryPoint struct {
	Timestamp    time.Time `json:"timestamp"`
	TemperatureC float64   `json:"temperature_c"`
	HumidityPct  float64   `json:"humidity_pct"`
}

// WSMessage wraps events sent over WebSocket to browser clients.
type WSMessage struct {
	Type string           `json:"type"`
	Data TelemetryPayload `json:"data"`
}

// ParseAndValidateTelemetry unmarshals raw JSON bytes and validates every field and range.
func ParseAndValidateTelemetry(raw []byte) (ValidatedTelemetry, error) {
	if len(raw) == 0 {
		return ValidatedTelemetry{}, errors.New("empty payload")
	}

	var p TelemetryPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return ValidatedTelemetry{}, fmt.Errorf("invalid json: %w", err)
	}

	p.DeviceID = strings.TrimSpace(p.DeviceID)
	if !deviceIDPattern.MatchString(p.DeviceID) {
		return ValidatedTelemetry{}, fmt.Errorf("invalid device_id %q", p.DeviceID)
	}

	ts, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(p.Timestamp))
	if err != nil {
		return ValidatedTelemetry{}, fmt.Errorf("invalid timestamp %q: %w", p.Timestamp, err)
	}

	if !isFinite(p.TemperatureC) || p.TemperatureC < -80 || p.TemperatureC > 80 {
		return ValidatedTelemetry{}, fmt.Errorf("temperature_c out of range: %v", p.TemperatureC)
	}
	if !isFinite(p.HumidityPct) || p.HumidityPct < 0 || p.HumidityPct > 100 {
		return ValidatedTelemetry{}, fmt.Errorf("humidity_pct out of range: %v", p.HumidityPct)
	}
	if !isFinite(p.Location.Latitude) || p.Location.Latitude < -90 || p.Location.Latitude > 90 {
		return ValidatedTelemetry{}, fmt.Errorf("latitude out of range: %v", p.Location.Latitude)
	}
	if !isFinite(p.Location.Longitude) || p.Location.Longitude < -180 || p.Location.Longitude > 180 {
		return ValidatedTelemetry{}, fmt.Errorf("longitude out of range: %v", p.Location.Longitude)
	}

	return ValidatedTelemetry{
		DeviceID:     p.DeviceID,
		RecordedAt:   ts.UTC(),
		TemperatureC: p.TemperatureC,
		HumidityPct:  p.HumidityPct,
		Location:     p.Location,
	}, nil
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
