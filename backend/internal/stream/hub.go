package stream

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"iot-backend/internal/model"
)

const (
	clientBufferSize = 64
	writeTimeout     = 5 * time.Second
	pingInterval     = 20 * time.Second
)

// Client represents a single connected WebSocket browser subscriber.
type Client struct {
	send   chan []byte
	cancel context.CancelFunc
}

// Hub manages WebSocket client registrations and broadcasts telemetry frames without
// letting slow consumers block MQTT ingestion.
type Hub struct {
	mu      sync.RWMutex
	clients map[*Client]struct{}
	logger  *slog.Logger
}

// NewHub creates a WebSocket broadcast hub.
func NewHub(logger *slog.Logger) *Hub {
	return &Hub{
		clients: make(map[*Client]struct{}),
		logger:  logger,
	}
}

// ClientCount returns the number of currently connected WebSocket clients.
func (h *Hub) ClientCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

// Register adds a client to the broadcast pool.
func (h *Hub) Register(c *Client) {
	h.mu.Lock()
	h.clients[c] = struct{}{}
	count := len(h.clients)
	h.mu.Unlock()
	h.logger.Debug("websocket client registered", "clients", count)
}

// Unregister removes a client and closes its outbound channel.
func (h *Hub) Unregister(c *Client) {
	h.mu.Lock()
	if _, ok := h.clients[c]; ok {
		delete(h.clients, c)
		close(c.send)
	}
	count := len(h.clients)
	h.mu.Unlock()
	h.logger.Debug("websocket client unregistered", "clients", count)
}

// Broadcast serializes msg once and pushes it non-blockingly to all connected clients.
// Clients whose outbound buffers overflow are evicted so fast clients stay unaffected.
func (h *Hub) Broadcast(msg model.WSMessage) {
	raw, err := json.Marshal(msg)
	if err != nil {
		h.logger.Error("failed to marshal websocket broadcast", "error", err)
		return
	}

	h.mu.RLock()
	var slow []*Client
	for c := range h.clients {
		select {
		case c.send <- raw:
		default:
			slow = append(slow, c)
		}
	}
	h.mu.RUnlock()

	for _, c := range slow {
		h.logger.Warn("evicting slow websocket client")
		if c.cancel != nil {
			c.cancel()
		}
		h.Unregister(c)
	}
}

// ServeHTTP upgrades an HTTP request to a WebSocket connection and streams live telemetry.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true, // Reverse proxy / cross-origin local dev compatibility
	})
	if err != nil {
		h.logger.Warn("websocket upgrade failed", "error", err)
		return
	}
	defer conn.CloseNow()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	client := &Client{
		send:   make(chan []byte, clientBufferSize),
		cancel: cancel,
	}
	h.Register(client)
	defer h.Unregister(client)

	// Reader goroutine handles browser close frames and control messages.
	go func() {
		defer cancel()
		for {
			if _, _, err := conn.Read(ctx); err != nil {
				return
			}
		}
	}()

	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			_ = conn.Close(websocket.StatusNormalClosure, "closing")
			return
		case payload, ok := <-client.send:
			if !ok {
				_ = conn.Close(websocket.StatusGoingAway, "evicted")
				return
			}
			wCtx, wCancel := context.WithTimeout(ctx, writeTimeout)
			err := conn.Write(wCtx, websocket.MessageText, payload)
			wCancel()
			if err != nil {
				return
			}
		case <-ticker.C:
			pCtx, pCancel := context.WithTimeout(ctx, writeTimeout)
			err := conn.Ping(pCtx)
			pCancel()
			if err != nil {
				return
			}
		}
	}
}
