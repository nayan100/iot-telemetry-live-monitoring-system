package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"os"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"

	"iot-simulator/internal/config"
)

// Runner coordinates N concurrent simulated devices publishing over MQTT.
type Runner struct {
	cfg     config.Config
	logger  *slog.Logger
	devices []*Device
	client  mqtt.Client
}

// NewRunner builds devices and configures the MQTT client with automatic reconnection and optional TLS/auth.
func NewRunner(cfg config.Config, logger *slog.Logger) (*Runner, error) {
	devices := make([]*Device, 0, cfg.DeviceCount)
	seedBase := uint64(time.Now().UnixNano())
	for i := 1; i <= cfg.DeviceCount; i++ {
		rng := rand.New(rand.NewPCG(seedBase, uint64(i*7919)))
		devices = append(devices, NewDevice(i, cfg.GeoBounds, rng))
	}

	clientID := fmt.Sprintf("iot-sim-%d-%d", os.Getpid(), time.Now().UnixNano()%100000)
	opts := mqtt.NewClientOptions().
		AddBroker(cfg.MQTTBrokerURL).
		SetClientID(clientID).
		SetAutoReconnect(true).
		SetConnectRetry(true).
		SetConnectRetryInterval(3 * time.Second).
		SetMaxReconnectInterval(30 * time.Second).
		SetKeepAlive(30 * time.Second).
		SetPingTimeout(10 * time.Second).
		SetCleanSession(true).
		SetOnConnectHandler(func(_ mqtt.Client) {
			logger.Info("simulator connected to MQTT broker", "broker", cfg.MQTTBrokerURL, "namespace", cfg.MQTTNamespace)
		}).
		SetConnectionLostHandler(func(_ mqtt.Client, err error) {
			logger.Warn("simulator MQTT connection lost", "error", err)
		})

	if cfg.MQTTUsername != "" {
		opts.SetUsername(cfg.MQTTUsername)
	}
	if cfg.MQTTPassword != "" {
		opts.SetPassword(cfg.MQTTPassword)
	}
	if UsesTLS(cfg.MQTTBrokerURL, cfg.MQTTTLSCAFile, cfg.MQTTTLSCAPEM) {
		tlsCfg, err := BuildTLSConfig(cfg.MQTTTLSCAFile, cfg.MQTTTLSCAPEM, cfg.MQTTTLSInsecureSkipVerify)
		if err != nil {
			return nil, fmt.Errorf("configure simulator mqtt tls: %w", err)
		}
		opts.SetTLSConfig(tlsCfg)
	}

	return &Runner{
		cfg:     cfg,
		logger:  logger,
		devices: devices,
		client:  mqtt.NewClient(opts),
	}, nil
}

// Run connects to MQTT, launches concurrent device goroutines, and blocks until ctx is canceled.
func (r *Runner) Run(ctx context.Context) error {
	token := r.client.Connect()
	for !token.WaitTimeout(500 * time.Millisecond) {
		if ctx.Err() != nil {
			return nil
		}
	}
	if err := token.Error(); err != nil {
		return fmt.Errorf("connect mqtt broker %s: %w", r.cfg.MQTTBrokerURL, err)
	}

	defer func() {
		r.logger.Info("disconnecting simulator MQTT client")
		r.client.Disconnect(500)
	}()

	var wg sync.WaitGroup
	for _, dev := range r.devices {
		wg.Add(1)
		go func(d *Device) {
			defer wg.Done()
			r.runDevice(ctx, d)
		}(dev)
	}

	<-ctx.Done()
	r.logger.Info("shutdown signal received, waiting for simulated devices to stop")
	wg.Wait()
	return nil
}

func (r *Runner) runDevice(ctx context.Context, d *Device) {
	topic := fmt.Sprintf("%s/devices/%s/telemetry", r.cfg.MQTTNamespace, d.ID)
	r.logger.Info("started simulated device",
		"device_id", d.ID,
		"topic", topic,
		"latitude", d.Location.Latitude,
		"longitude", d.Location.Longitude,
		"interval", r.cfg.PublishInterval.String(),
	)

	if r.cfg.BackfillMinutes > 0 {
		backfill := d.GenerateBackfill(time.Now().UTC(), r.cfg.BackfillMinutes, r.cfg.PublishInterval)
		r.logger.Info("publishing historical backfill", "device_id", d.ID, "points", len(backfill))
		for _, payload := range backfill {
			if ctx.Err() != nil {
				return
			}
			r.publishPayload(ctx, topic, payload)
			// Pace slightly to avoid flooding public MQTT brokers.
			select {
			case <-ctx.Done():
				return
			case <-time.After(15 * time.Millisecond):
			}
		}
	}

	// Publish an initial live reading immediately so UI shows data without waiting 5s.
	r.publishPayload(ctx, topic, d.Step(time.Now().UTC()))

	ticker := time.NewTicker(r.cfg.PublishInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			r.logger.Info("stopped simulated device", "device_id", d.ID)
			return
		case ts := <-ticker.C:
			r.publishPayload(ctx, topic, d.Step(ts))
		}
	}
}

func (r *Runner) publishPayload(ctx context.Context, topic string, payload TelemetryPayload) {
	raw, err := json.Marshal(payload)
	if err != nil {
		r.logger.Error("failed to marshal telemetry payload", "device_id", payload.DeviceID, "error", err)
		return
	}

	if !r.client.IsConnectionOpen() {
		r.logger.Warn("mqtt connection unavailable, skipping publish", "device_id", payload.DeviceID)
		return
	}

	tok := r.client.Publish(topic, r.cfg.MQTTQoS, false, raw)
	for !tok.WaitTimeout(250 * time.Millisecond) {
		if ctx.Err() != nil {
			return
		}
	}
	if err := tok.Error(); err != nil {
		r.logger.Warn("failed to publish telemetry", "device_id", payload.DeviceID, "error", err)
		return
	}

	r.logger.Debug("published telemetry",
		"device_id", payload.DeviceID,
		"temp_c", payload.TemperatureC,
		"humidity_pct", payload.HumidityPct,
	)
}
