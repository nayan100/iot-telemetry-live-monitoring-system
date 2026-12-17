package mqtt

import (
	"context"
	"fmt"
	"hash/fnv"
	"log/slog"
	"os"
	"sync"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"

	"iot-backend/internal/config"
	"iot-backend/internal/model"
	"iot-backend/internal/storage"
	"iot-backend/internal/stream"
)

const shardQueueCapacity = 256

// Consumer subscribes to the namespaced MQTT wildcard topic, validates incoming
// telemetry, persists it to storage, and broadcasts live frames to the WebSocket hub.
type Consumer struct {
	cfg    config.Config
	topic  string
	store  storage.Repository
	hub    *stream.Hub
	logger *slog.Logger
	client paho.Client
	queues []chan model.ValidatedTelemetry
}

// NewConsumer initializes the MQTT consumer with automatic reconnection, re-subscription, and optional TLS/auth.
func NewConsumer(cfg config.Config, store storage.Repository, hub *stream.Hub, logger *slog.Logger) (*Consumer, error) {
	topic := fmt.Sprintf("%s/devices/+/telemetry", cfg.MQTTNamespace)
	workers := cfg.Workers
	if workers < 1 {
		workers = 1
	}
	queues := make([]chan model.ValidatedTelemetry, workers)
	for i := range queues {
		queues[i] = make(chan model.ValidatedTelemetry, shardQueueCapacity)
	}

	c := &Consumer{
		cfg:    cfg,
		topic:  topic,
		store:  store,
		hub:    hub,
		logger: logger,
		queues: queues,
	}

	clientID := fmt.Sprintf("iot-backend-%d-%d", os.Getpid(), time.Now().UnixNano()%100000)
	opts := paho.NewClientOptions().
		AddBroker(cfg.MQTTBrokerURL).
		SetClientID(clientID).
		SetAutoReconnect(true).
		SetConnectRetry(true).
		SetConnectRetryInterval(3 * time.Second).
		SetMaxReconnectInterval(30 * time.Second).
		SetKeepAlive(30 * time.Second).
		SetPingTimeout(10 * time.Second).
		SetCleanSession(true).
		SetOnConnectHandler(func(client paho.Client) {
			logger.Info("backend connected to MQTT broker, subscribing", "broker", cfg.MQTTBrokerURL, "topic", topic)
			tok := client.Subscribe(topic, cfg.MQTTQoS, c.handleMessage)
			if !tok.WaitTimeout(10 * time.Second) {
				logger.Error("mqtt subscribe timeout", "topic", topic)
				return
			}
			if err := tok.Error(); err != nil {
				logger.Error("mqtt subscribe failed", "topic", topic, "error", err)
			}
		}).
		SetConnectionLostHandler(func(_ paho.Client, err error) {
			logger.Warn("backend MQTT connection lost", "error", err)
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
			return nil, fmt.Errorf("configure backend mqtt tls: %w", err)
		}
		opts.SetTLSConfig(tlsCfg)
	}

	c.client = paho.NewClient(opts)
	return c, nil
}

// IsConnected reports whether the MQTT client currently has an active broker connection.
func (c *Consumer) IsConnected() bool {
	return c.client != nil && c.client.IsConnectionOpen()
}

// Run connects to MQTT, runs bounded worker goroutines, and drains gracefully on ctx cancel.
func (c *Consumer) Run(ctx context.Context) error {
	tok := c.client.Connect()
	for !tok.WaitTimeout(500 * time.Millisecond) {
		if ctx.Err() != nil {
			return nil
		}
	}
	if err := tok.Error(); err != nil {
		return fmt.Errorf("connect mqtt broker %s: %w", c.cfg.MQTTBrokerURL, err)
	}

	var wg sync.WaitGroup
	for i := range c.queues {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			c.worker(ctx, c.queues[workerID])
		}(i)
	}

	<-ctx.Done()
	c.logger.Info("shutting down MQTT consumer")
	c.client.Disconnect(500)
	for _, q := range c.queues {
		close(q)
	}
	wg.Wait()
	return nil
}

func (c *Consumer) handleMessage(_ paho.Client, msg paho.Message) {
	validated, err := model.ParseAndValidateTelemetry(msg.Payload())
	if err != nil {
		c.logger.Warn("dropped invalid mqtt telemetry payload",
			"topic", msg.Topic(),
			"error", err,
		)
		return
	}

	idx := shardIndex(validated.DeviceID, len(c.queues))
	select {
	case c.queues[idx] <- validated:
	default:
		c.logger.Warn("ingest shard queue full, dropping telemetry message", "device_id", validated.DeviceID)
	}
}

func shardIndex(deviceID string, n int) int {
	if n <= 1 {
		return 0
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(deviceID))
	return int(h.Sum32() % uint32(n))
}

func (c *Consumer) worker(ctx context.Context, queue <-chan model.ValidatedTelemetry) {
	for item := range queue {
		dbCtx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		err := c.store.SaveTelemetry(dbCtx, item)
		cancel()
		if err != nil {
			c.logger.Error("failed to persist telemetry", "device_id", item.DeviceID, "error", err)
			continue
		}

		c.hub.Broadcast(model.WSMessage{
			Type: "telemetry",
			Data: item.ToPayload(),
		})

		if ctx.Err() != nil {
			// Continue draining remaining buffered items quickly before exiting.
			continue
		}
	}
}
