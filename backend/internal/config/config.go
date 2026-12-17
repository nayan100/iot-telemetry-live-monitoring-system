package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds backend runtime settings loaded from environment variables.
type Config struct {
	HTTPAddr                  string
	CORSAllowedOrigin         string
	DatabaseURL               string
	MQTTBrokerURL             string
	MQTTNamespace             string
	MQTTQoS                   byte
	MQTTUsername              string
	MQTTPassword              string
	MQTTTLSCAFile             string
	MQTTTLSCAPEM              string
	MQTTTLSInsecureSkipVerify bool
	RetentionHours            int
	Workers                   int
	LogLevel                  slog.Level
}

// Load reads and validates backend environment configuration.
func Load() (Config, error) {
	httpAddr := resolveHTTPAddr(os.Getenv("HTTP_ADDR"), os.Getenv("PORT"), ":8080")
	cfg := Config{
		HTTPAddr:          httpAddr,
		CORSAllowedOrigin: getEnv("CORS_ALLOWED_ORIGIN", "*"),
		DatabaseURL:       getEnv("DATABASE_URL", "postgres://iot_user:iot_secret_password@localhost:5432/iot_telemetry?sslmode=disable"),
		MQTTBrokerURL:     getEnv("MQTT_BROKER_URL", "tcp://broker.emqx.io:1883"),
		MQTTNamespace:     strings.Trim(getEnv("MQTT_NAMESPACE", "iot-assessment/local-dev"), "/"),
		MQTTQoS:           1,
		MQTTUsername:      getEnv("MQTT_USERNAME", ""),
		MQTTPassword:      os.Getenv("MQTT_PASSWORD"),
		MQTTTLSCAFile:     getEnv("MQTT_TLS_CA_CERT", ""),
		MQTTTLSCAPEM:      os.Getenv("MQTT_TLS_CA_CERT_PEM"),
		RetentionHours:    24,
		Workers:           4,
		LogLevel:          parseLogLevel(getEnv("LOG_LEVEL", "info")),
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

	if retStr := os.Getenv("RETENTION_HOURS"); retStr != "" {
		ret, err := strconv.Atoi(retStr)
		if err != nil || ret < 1 {
			return Config{}, fmt.Errorf("invalid RETENTION_HOURS %q: must be >= 1", retStr)
		}
		cfg.RetentionHours = ret
	}

	if workersStr := os.Getenv("INGEST_WORKERS"); workersStr != "" {
		w, err := strconv.Atoi(workersStr)
		if err != nil || w < 1 || w > 32 {
			return Config{}, fmt.Errorf("invalid INGEST_WORKERS %q: must be 1..32", workersStr)
		}
		cfg.Workers = w
	}

	return cfg, nil
}

// RetentionDuration converts RetentionHours to a time.Duration.
func (c Config) RetentionDuration() time.Duration {
	return time.Duration(c.RetentionHours) * time.Hour
}

func resolveHTTPAddr(httpAddr, port, fallback string) string {
	if v := strings.TrimSpace(httpAddr); v != "" {
		return v
	}
	if p := strings.TrimSpace(port); p != "" {
		if strings.HasPrefix(p, ":") {
			return p
		}
		return ":" + p
	}
	return fallback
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
