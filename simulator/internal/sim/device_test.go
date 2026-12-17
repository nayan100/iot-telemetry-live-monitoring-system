package sim

import (
	"encoding/json"
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"iot-simulator/internal/config"
)

func TestClampDeviceCount(t *testing.T) {
	cases := []struct {
		in   int
		want int
	}{
		{-2, 1},
		{0, 1},
		{1, 1},
		{3, 3},
		{5, 5},
		{9, 5},
	}

	for _, tc := range cases {
		if got := config.ClampDeviceCount(tc.in); got != tc.want {
			t.Fatalf("ClampDeviceCount(%d) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestDeviceGeoBoundsAndPayloadSchema(t *testing.T) {
	bounds := config.GeoBounds{
		MinLat: 12.85,
		MaxLat: 13.10,
		MinLon: 77.45,
		MaxLon: 77.75,
	}
	rng := rand.New(rand.NewPCG(42, 99))
	dev := NewDevice(1, bounds, rng)

	if dev.ID != "sensor-001" {
		t.Fatalf("expected sensor-001, got %s", dev.ID)
	}
	if dev.Location.Latitude < bounds.MinLat || dev.Location.Latitude > bounds.MaxLat {
		t.Fatalf("latitude %f outside bounds [%f, %f]", dev.Location.Latitude, bounds.MinLat, bounds.MaxLat)
	}
	if dev.Location.Longitude < bounds.MinLon || dev.Location.Longitude > bounds.MaxLon {
		t.Fatalf("longitude %f outside bounds [%f, %f]", dev.Location.Longitude, bounds.MinLon, bounds.MaxLon)
	}

	payload := dev.Step(time.Date(2026, 12, 1, 9, 15, 0, 0, time.UTC))
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}

	for _, key := range []string{"device_id", "timestamp", "temperature_c", "humidity_pct", "location"} {
		if _, ok := decoded[key]; !ok {
			t.Fatalf("missing required JSON field %q", key)
		}
	}
}

func TestSmoothEnvironmentalDrift(t *testing.T) {
	bounds := config.GeoBounds{MinLat: 12.85, MaxLat: 13.10, MinLon: 77.45, MaxLon: 77.75}
	dev := NewDevice(2, bounds, rand.New(rand.NewPCG(7, 13)))

	prev := dev.Step(time.Now().UTC())
	for i := 0; i < 100; i++ {
		next := dev.Step(time.Now().UTC().Add(time.Duration(i+1) * 5 * time.Second))
		if math.Abs(next.TemperatureC-prev.TemperatureC) > 0.5 {
			t.Fatalf("temperature jumped too sharply: %v -> %v", prev.TemperatureC, next.TemperatureC)
		}
		if math.Abs(next.HumidityPct-prev.HumidityPct) > 1.0 {
			t.Fatalf("humidity jumped too sharply: %v -> %v", prev.HumidityPct, next.HumidityPct)
		}
		if next.Location != prev.Location {
			t.Fatalf("device coordinates must remain fixed across ticks")
		}
		prev = next
	}
}

func TestGenerateBackfill(t *testing.T) {
	bounds := config.GeoBounds{MinLat: 12.85, MaxLat: 13.10, MinLon: 77.45, MaxLon: 77.75}
	dev := NewDevice(1, bounds, rand.New(rand.NewPCG(1, 2)))
	end := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	pts := dev.GenerateBackfill(end, 60, 5*time.Second)
	if len(pts) != 720 {
		t.Fatalf("expected 720 backfill points for 60m at 5s interval, got %d", len(pts))
	}
	if pts[0].Timestamp != "2026-12-01T09:00:00Z" {
		t.Fatalf("unexpected first backfill timestamp %s", pts[0].Timestamp)
	}
}
