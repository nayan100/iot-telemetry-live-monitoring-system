package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

// GeoBounds defines the latitude/longitude bounding box for device placement.
type GeoBounds struct {
	MinLat float64
	MaxLat float64
	MinLon float64
	MaxLon float64
}

// Config holds runtime configuration for the multi-instance IoT simulator.
type Config struct {
	MQTTBrokerURL             string
	MQTTNamespace             string
	MQTTQoS                   byte
	MQTTUsername              string
	MQTTPassword              string
	MQTTTLSCAFile             string
	MQTTTLSCAPEM              string
	MQTTTLSInsecureSkipVerify bool
	HealthAddr                string
	DeviceCount               int
	PublishInterval           time.Duration
	BackfillMinutes           int
	GeoBounds                 GeoBounds
	LogLevel                  slog.Level
}

// Load reads configuration from environment variables with sensible defaults and validation.
func Load() (Config, error) {
	cfg := Config{
		MQTTBrokerURL:   getEnv("MQTT_BROKER_URL", "tcp://broker.emqx.io:1883"),
		MQTTNamespace:   strings.Trim(getEnv("MQTT_NAMESPACE", "iot-assessment/local-dev"), "/"),
		MQTTQoS:         1,
		MQTTUsername:    getEnv("MQTT_USERNAME", ""),
		MQTTPassword:    os.Getenv("MQTT_PASSWORD"),
		MQTTTLSCAFile:   getEnv("MQTT_TLS_CA_CERT", ""),
		MQTTTLSCAPEM:    os.Getenv("MQTT_TLS_CA_CERT_PEM"),
		HealthAddr:      resolveHealthAddr(os.Getenv("SIM_HEALTH_ADDR"), os.Getenv("PORT")),
		DeviceCount:     5,
		PublishInterval: 5 * time.Second,
		BackfillMinutes: 0,
		GeoBounds: GeoBounds{
			MinLat: 12.85,
			MaxLat: 13.10,
			MinLon: 77.45,
			MaxLon: 77.75,
		},
		LogLevel: parseLogLevel(getEnv("LOG_LEVEL", "info")),
	}

	if rawSkip := os.Getenv("MQTT_TLS_INSECURE_SKIP_VERIFY"); rawSkip != "" {
		skip, err := strconv.ParseBool(rawSkip)
		if err != nil {
			return Config{}, fmt.Errorf("invalid MQTT_TLS_INSECURE_SKIP_VERIFY %q: %w", rawSkip, err)
		}
		cfg.MQTTTLSInsecureSkipVerify = skip
	}

	if cfg.MQTTNamespace == "" {
		return Config{}, fmt.Errorf("MQTT_NAMESPACE cannot be empty")
	}

	if qosStr := os.Getenv("MQTT_QOS"); qosStr != "" {
		qos, err := strconv.Atoi(qosStr)
		if err != nil || qos < 0 || qos > 2 {
			return Config{}, fmt.Errorf("invalid MQTT_QOS %q: must be 0, 1, or 2", qosStr)
		}
		cfg.MQTTQoS = byte(qos)
	}

	if countStr := os.Getenv("SIM_DEVICE_COUNT"); countStr != "" {
		count, err := strconv.Atoi(countStr)
		if err != nil {
			return Config{}, fmt.Errorf("invalid SIM_DEVICE_COUNT %q: %w", countStr, err)
		}
		cfg.DeviceCount = ClampDeviceCount(count)
	}

	if intervalStr := os.Getenv("SIM_PUBLISH_INTERVAL"); intervalStr != "" {
		d, err := time.ParseDuration(intervalStr)
		if err != nil || d <= 0 {
			return Config{}, fmt.Errorf("invalid SIM_PUBLISH_INTERVAL %q", intervalStr)
		}
		cfg.PublishInterval = d
	}

	if backfillStr := os.Getenv("SIM_BACKFILL_MINUTES"); backfillStr != "" {
		m, err := strconv.Atoi(backfillStr)
		if err != nil || m < 0 {
			return Config{}, fmt.Errorf("invalid SIM_BACKFILL_MINUTES %q", backfillStr)
		}
		cfg.BackfillMinutes = m
	}

	var err error
	if cfg.GeoBounds.MinLat, err = parseFloatEnv("GEO_MIN_LAT", cfg.GeoBounds.MinLat); err != nil {
		return Config{}, err
	}
	if cfg.GeoBounds.MaxLat, err = parseFloatEnv("GEO_MAX_LAT", cfg.GeoBounds.MaxLat); err != nil {
		return Config{}, err
	}
	if cfg.GeoBounds.MinLon, err = parseFloatEnv("GEO_MIN_LON", cfg.GeoBounds.MinLon); err != nil {
		return Config{}, err
	}
	if cfg.GeoBounds.MaxLon, err = parseFloatEnv("GEO_MAX_LON", cfg.GeoBounds.MaxLon); err != nil {
		return Config{}, err
	}

	if err := validateGeoBounds(cfg.GeoBounds); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

// ClampDeviceCount enforces the specification limit of 1..5 concurrent devices.
func ClampDeviceCount(count int) int {
	if count < 1 {
		return 1
	}
	if count > 5 {
		return 5
	}
	return count
}

func validateGeoBounds(b GeoBounds) error {
	if b.MinLat < -90 || b.MaxLat > 90 || b.MinLat > b.MaxLat {
		return fmt.Errorf("invalid latitude bounds [%f, %f]", b.MinLat, b.MaxLat)
	}
	if b.MinLon < -180 || b.MaxLon > 180 || b.MinLon > b.MaxLon {
		return fmt.Errorf("invalid longitude bounds [%f, %f]", b.MinLon, b.MaxLon)
	}
	return nil
}

func parseFloatEnv(key string, fallback float64) (float64, error) {
	val := os.Getenv(key)
	if val == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseFloat(val, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s %q: %w", key, val, err)
	}
	return parsed, nil
}

func resolveHealthAddr(healthAddr, port string) string {
	if v := strings.TrimSpace(healthAddr); v != "" {
		return v
	}
	if p := strings.TrimSpace(port); p != "" {
		if strings.HasPrefix(p, ":") {
			return p
		}
		return ":" + p
	}
	return ""
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func parseLogLevel(raw string) slog.Level {
	switch strings.ToLower(raw) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
