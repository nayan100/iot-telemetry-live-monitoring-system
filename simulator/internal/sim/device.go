package sim

import (
	"fmt"
	"math"
	"math/rand/v2"
	"time"

	"iot-simulator/internal/config"
)

// Location represents fixed GPS coordinates for a simulated sensor.
type Location struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// TelemetryPayload matches the specification's required JSON payload schema.
type TelemetryPayload struct {
	DeviceID     string   `json:"device_id"`
	Timestamp    string   `json:"timestamp"`
	TemperatureC float64  `json:"temperature_c"`
	HumidityPct  float64  `json:"humidity_pct"`
	Location     Location `json:"location"`
}

// Device emulates a single physical environmental sensor with fixed GPS coordinates
// and smoothly drifting ambient temperature and relative humidity.
type Device struct {
	ID           string
	Location     Location
	baseTempC    float64
	baseHumPct   float64
	tempC        float64
	humPct       float64
	rng          *rand.Rand
}

// NewDevice initializes a simulated sensor inside the provided bounding box.
func NewDevice(index int, bounds config.GeoBounds, rng *rand.Rand) *Device {
	if rng == nil {
		rng = rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), uint64(index+1)))
	}

	lat := roundTo(bounds.MinLat+rng.Float64()*(bounds.MaxLat-bounds.MinLat), 6)
	lon := roundTo(bounds.MinLon+rng.Float64()*(bounds.MaxLon-bounds.MinLon), 6)

	// Distinct realistic baselines per sensor (22..29 °C, 46..72 % RH)
	baseTemp := 22.0 + rng.Float64()*7.0
	baseHum := 46.0 + rng.Float64()*26.0

	return &Device{
		ID: fmt.Sprintf("sensor-%03d", index),
		Location: Location{
			Latitude:  lat,
			Longitude: lon,
		},
		baseTempC:  baseTemp,
		baseHumPct: baseHum,
		tempC:      baseTemp,
		humPct:     baseHum,
		rng:        rng,
	}
}

// Step advances the environmental state smoothly by one sampling tick and returns
// a telemetry payload stamped at ts (UTC).
func (d *Device) Step(ts time.Time) TelemetryPayload {
	// Mean-reverting Ornstein-Uhlenbeck-style random walk for smooth sensor readings.
	const (
		thetaTemp = 0.04
		sigmaTemp = 0.14
		thetaHum  = 0.04
		sigmaHum  = 0.25
	)

	dTemp := thetaTemp*(d.baseTempC-d.tempC) + sigmaTemp*d.rng.NormFloat64()
	dTemp = clamp(dTemp, -0.35, 0.35)
	d.tempC = clamp(d.tempC+dTemp, 10.0, 45.0)

	// Relative humidity gently shifts inversely with temperature plus small local noise.
	dHum := thetaHum*(d.baseHumPct-d.humPct) - 0.65*dTemp + sigmaHum*d.rng.NormFloat64()
	dHum = clamp(dHum, -0.8, 0.8)
	d.humPct = clamp(d.humPct+dHum, 15.0, 95.0)

	return TelemetryPayload{
		DeviceID:     d.ID,
		Timestamp:    ts.UTC().Format(time.RFC3339),
		TemperatureC: roundTo(d.tempC, 1),
		HumidityPct:  roundTo(d.humPct, 1),
		Location:     d.Location,
	}
}

// GenerateBackfill creates historical smooth payloads spaced by interval leading up to end.
func (d *Device) GenerateBackfill(end time.Time, minutes int, interval time.Duration) []TelemetryPayload {
	if minutes <= 0 || interval <= 0 {
		return nil
	}

	totalWindow := time.Duration(minutes) * time.Minute
	steps := int(totalWindow / interval)
	if steps <= 0 {
		return nil
	}

	out := make([]TelemetryPayload, 0, steps)
	start := end.UTC().Add(-time.Duration(steps) * interval)
	for i := 0; i < steps; i++ {
		ts := start.Add(time.Duration(i) * interval)
		out = append(out, d.Step(ts))
	}
	return out
}

func clamp(val, minVal, maxVal float64) float64 {
	if val < minVal {
		return minVal
	}
	if val > maxVal {
		return maxVal
	}
	return val
}

func roundTo(val float64, decimals int) float64 {
	factor := math.Pow10(decimals)
	return math.Round(val*factor) / factor
}
