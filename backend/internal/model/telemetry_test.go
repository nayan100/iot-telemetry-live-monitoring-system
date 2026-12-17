package model

import (
	"testing"
)

func TestParseAndValidateTelemetry_Valid(t *testing.T) {
	raw := []byte(`{
		"device_id": "sensor-001",
		"timestamp": "2026-12-01T09:15:00Z",
		"temperature_c": 24.6,
		"humidity_pct": 58.2,
		"location": {
			"latitude": 12.9716,
			"longitude": 77.5946
		}
	}`)

	got, err := ParseAndValidateTelemetry(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.DeviceID != "sensor-001" {
		t.Fatalf("unexpected device_id: %s", got.DeviceID)
	}
	if got.TemperatureC != 24.6 || got.HumidityPct != 58.2 {
		t.Fatalf("unexpected telemetry values: %+v", got)
	}
}

func TestParseAndValidateTelemetry_InvalidCases(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"empty", ``},
		{"bad json", `{not-json`},
		{"missing device_id", `{"timestamp":"2026-12-01T09:15:00Z","temperature_c":20,"humidity_pct":50,"location":{"latitude":12,"longitude":77}}`},
		{"bad device_id chars", `{"device_id":"sensor/001","timestamp":"2026-12-01T09:15:00Z","temperature_c":20,"humidity_pct":50,"location":{"latitude":12,"longitude":77}}`},
		{"bad timestamp", `{"device_id":"sensor-001","timestamp":"not-a-date","temperature_c":20,"humidity_pct":50,"location":{"latitude":12,"longitude":77}}`},
		{"humidity over 100", `{"device_id":"sensor-001","timestamp":"2026-12-01T09:15:00Z","temperature_c":20,"humidity_pct":105,"location":{"latitude":12,"longitude":77}}`},
		{"humidity negative", `{"device_id":"sensor-001","timestamp":"2026-12-01T09:15:00Z","temperature_c":20,"humidity_pct":-1,"location":{"latitude":12,"longitude":77}}`},
		{"temp out of bounds", `{"device_id":"sensor-001","timestamp":"2026-12-01T09:15:00Z","temperature_c":120,"humidity_pct":50,"location":{"latitude":12,"longitude":77}}`},
		{"latitude out of bounds", `{"device_id":"sensor-001","timestamp":"2026-12-01T09:15:00Z","temperature_c":20,"humidity_pct":50,"location":{"latitude":95,"longitude":77}}`},
		{"longitude out of bounds", `{"device_id":"sensor-001","timestamp":"2026-12-01T09:15:00Z","temperature_c":20,"humidity_pct":50,"location":{"latitude":12,"longitude":190}}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseAndValidateTelemetry([]byte(tc.raw)); err == nil {
				t.Fatalf("expected error for case %s, got nil", tc.name)
			}
		})
	}
}
