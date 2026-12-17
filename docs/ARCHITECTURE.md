# System Architecture & Technical Design

This document details the architecture, state transitions, data flows, database schema, and engineering decisions behind the **Full Stack IoT Telemetry & Live Monitoring System**.

---

## 1. High-Level Architecture

The platform is split into two containerized deliverables orchestrated via Docker Compose:

1. **Part 1 — Multi-Instance IoT Device Simulator (`simulator/`)**: Spawns up to 5 concurrent virtual sensors (`sensor-001` .. `sensor-005`) in Go goroutines, each pinned to fixed random GPS coordinates inside a configured bounding box and emitting smoothly drifting temperature (°C) and humidity (%) readings every 5 seconds over MQTT.
2. **Part 2 — Full Stack Monitoring Application**:
   - **Backend (`backend/`)**: Subscribes to the namespaced MQTT wildcard topic, validates payloads, persists them in TimescaleDB/PostgreSQL, serves REST query APIs, and fans out live telemetry to browsers over WebSockets.
   - **Database (`timescale/timescaledb:latest-pg16`)**: Stores device snapshots (`devices`) and time-series records (`telemetry` hypertable).
   - **Frontend (`frontend/`)**: Nginx reverse proxy serving a React + TypeScript SPA featuring a flicker-free Leaflet live map, floating telemetry bubbles, and a live-updating 1-hour historical temperature drill-down drawer.

```mermaid
flowchart TD
    subgraph Simulator["Part 1: IoT Device Simulator (Go)"]
        S1["sensor-001 Goroutine"]
        S2["sensor-002 Goroutine"]
        SN["sensor-00N Goroutine (Max 5)"]
        SMQTT["MQTT Publisher (paho.mqtt.golang)"]
        S1 --> SMQTT
        S2 --> SMQTT
        SN --> SMQTT
    end

    Broker["MQTT Broker (broker.emqx.io or local Mosquitto)"]
    SMQTT -->|"Publish JSON every 5s"| Broker

    subgraph Backend["Part 2A: Golang Backend (:8080)"]
        Ingest["MQTT Subscriber & Validator"]
        Queue["Bounded Ingest Queue (1024) + Workers"]
        Hub["WebSocket Broadcast Hub"]
        Repo["pgxpool Repository"]
        API["HTTP & WS Server"]
        Ingest --> Queue
        Queue --> Repo
        Queue --> Hub
        Hub --> API
        API <--> Repo
    end

    Broker -->|"Subscribe Wildcard"| Ingest

    subgraph DB["Part 2B: TimescaleDB / PostgreSQL 16"]
        TSDB[("devices + telemetry hypertable")]
    end
    Repo <-->|"TCP :5432"| TSDB

    subgraph Frontend["Part 2C: Nginx + React Dashboard (:3000)"]
        Nginx["Nginx Reverse Proxy (:80)"]
        SPA["React SPA (Zustand + Leaflet + Recharts)"]
        Nginx --> SPA
    end

    SPA <-->|"REST /api/v1/* & WS /ws/telemetry"| Nginx
    Nginx <-->|"Proxy /api & /ws"| API
```

---

## 2. Key Architectural Decisions

### 2.1 Real-Time Client Transport: WebSockets
- **Choice**: Native WebSockets via `github.com/coder/websocket` (backend) and a custom `TelemetryWSClient` (frontend).
- **Rationale**: Persistent low-overhead framing, built-in ping/pong keepalive (`20s` interval), and clean slow-client protection. The Go `Hub` assigns a bounded `64`-frame outbound channel per connected browser; if a browser stalls, it is evicted cleanly without blocking MQTT ingestion or other viewers.
- **Reconnect Resync**: On reconnect after a network drop, the frontend automatically re-fetches `/api/v1/devices` (and the active drawer's 1-hour history) so no data gap appears.

### 2.2 Database Schema & Time-Series Indexing
- **Choice**: **TimescaleDB (`latest-pg16`)** with two normalized tables:
  - `devices`: Stores static GPS coordinates and the latest reading (`last_temperature_c`, `last_humidity_pct`, `last_seen_at`). Hydrating the map on page load reads at most 5 rows instead of scanning the time-series table.
  - `telemetry`: Converted into a TimescaleDB **hypertable** partitioned on `recorded_at` with a composite B-Tree index `(device_id, recorded_at DESC)`.
- **Out-of-Order / Backfill Safety**: The `devices` upsert uses a conditional `CASE WHEN EXCLUDED.last_seen_at >= devices.last_seen_at` guard so historical backfill or delayed packets never overwrite newer live readings.
- **Single-Round-Trip vs. Chunk-Lock Safety**: `SaveTelemetry` executes the `devices` upsert and `telemetry` insert as separate committed statements (backed by a `40P01` deadlock retry guard) rather than a single multi-statement transaction, preventing `RowExclusiveLock` on `devices` from colliding with TimescaleDB's `ShareRowExclusiveLock` when initializing a new hypertable chunk with a foreign key.

### 2.3 Go Concurrency & Graceful Shutdown
- **Ingestion Decoupling**: The Paho MQTT message callback validates payloads immediately and hashes `device_id` (`FNV-1a`) onto per-worker sharded Go channels (`INGEST_WORKERS`, default `4`), guaranteeing strict FIFO ordering per device.
- **Lifecycle**: `signal.NotifyContext` captures `SIGINT`/`SIGTERM`, shutting down the HTTP server with a 10-second timeout, disconnecting MQTT, draining buffered queue items, and closing `pgxpool`.

### 2.4 React State Management & Flicker-Free Map Rendering
- **Selector Isolation (Zustand)**: `devicesById` stores per-device snapshots while `deviceIds` holds the sorted ID array. Each `<DeviceMarker />` is wrapped in `React.memo` and subscribes *only* to its own `devicesById[deviceId]`. Updating `sensor-001` never re-renders `sensor-002..005`.
- **Stable Leaflet DOM Pins**: Marker icons (`DEFAULT_PIN_ICON`, `SELECTED_PIN_ICON`) are pre-allocated module constants that never change on telemetry updates. Live values render inside a permanent `<Tooltip />`, avoiding `setIcon()` DOM replacements and marker flicker.
- **Rolling 1-Hour Window**: `mergeTelemetryPoint` appends incoming WebSocket points to the selected device's series chronologically, deduplicates timestamps, and prunes points older than 60 minutes. `isAnimationActive={false}` keeps 5-second Recharts updates crisp.

---

## 3. State & Flow Diagrams

### 3.1 End-to-End Telemetry Sequence

```mermaid
sequenceDiagram
    autonumber
    participant Sim as Go Simulator
    participant MQTT as MQTT Broker
    participant Sub as Go Backend Ingest
    participant DB as TimescaleDB
    participant Hub as WebSocket Hub
    participant UI as React Dashboard

    UI->>Hub: GET /api/v1/devices
    Hub->>DB: SELECT * FROM devices
    DB-->>UI: Active device snapshots
    UI->>Hub: WS /ws/telemetry

    loop Every 5s per device
        Sim->>Sim: Ornstein-Uhlenbeck smooth step
        Sim->>MQTT: PUBLISH <ns>/devices/<id>/telemetry
        MQTT-->>Sub: Deliver JSON frame
        Sub->>Sub: Validate schema & numeric bounds
        Sub->>DB: UPSERT devices + INSERT telemetry (sharded by device_id)
        Sub->>Hub: Broadcast WSMessage
        Hub-->>UI: Push frame to connected browsers
        UI->>UI: Update bubble & append to 1h chart
    end
```

### 3.2 Backend Lifecycle & MQTT State Machine

```mermaid
stateDiagram-v2
    [*] --> Initializing: Load Env & Connect DB
    Initializing --> DBReady: Ping & Migrations OK
    DBReady --> ConnectingMQTT: Start HTTP/WS & MQTT Client
    ConnectingMQTT --> Subscribed: Connected & Wildcard Subscribed
    ConnectingMQTT --> ReconnectingMQTT: Broker Error / Timeout
    Subscribed --> ProcessingMessage: MQTT Message Received
    ProcessingMessage --> Subscribed: Validated, Saved & Broadcast
    ProcessingMessage --> Subscribed: Invalid Payload (Dropped)
    Subscribed --> ReconnectingMQTT: Connection Lost
    ReconnectingMQTT --> Subscribed: Auto-Reconnect & Re-Subscribe
    Subscribed --> ShuttingDown: SIGINT / SIGTERM
    ReconnectingMQTT --> ShuttingDown: SIGINT / SIGTERM
    ShuttingDown --> [*]: Drain Queue, Close MQTT & DB
```

### 3.3 Frontend State & Drill-Down Flow

```mermaid
stateDiagram-v2
    [*] --> Hydrating: Fetch /api/v1/devices
    Hydrating --> MapLive: Devices Loaded & WS Open
    MapLive --> MapLive: WS Frame (Update Bubble Only)
    MapLive --> Reconnecting: WS Drop (Exponential Backoff)
    Reconnecting --> MapLive: WS Reconnected & REST Resynced
    MapLive --> DrillDownLoading: Click Marker / Bubble
    DrillDownLoading --> DrillDownOpen: 1h History Loaded
    DrillDownOpen --> DrillDownOpen: Live WS Frame (Append + Prune > 1h)
    DrillDownOpen --> MapLive: Close Drawer or Press Esc
```

---

## 4. Database Schema (DDL)

Located at `backend/migrations/001_init.sql`:

```sql
CREATE EXTENSION IF NOT EXISTS timescaledb;

CREATE TABLE IF NOT EXISTS devices (
    device_id          TEXT PRIMARY KEY,
    latitude           DOUBLE PRECISION NOT NULL,
    longitude          DOUBLE PRECISION NOT NULL,
    last_temperature_c DOUBLE PRECISION NOT NULL,
    last_humidity_pct  DOUBLE PRECISION NOT NULL,
    last_seen_at       TIMESTAMPTZ NOT NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS telemetry (
    recorded_at   TIMESTAMPTZ NOT NULL,
    device_id     TEXT NOT NULL REFERENCES devices(device_id) ON DELETE CASCADE,
    temperature_c DOUBLE PRECISION NOT NULL,
    humidity_pct  DOUBLE PRECISION NOT NULL,
    latitude      DOUBLE PRECISION NOT NULL,
    longitude     DOUBLE PRECISION NOT NULL
);

SELECT create_hypertable(
    'telemetry',
    'recorded_at',
    chunk_time_interval => INTERVAL '1 day',
    if_not_exists => TRUE
);

CREATE INDEX IF NOT EXISTS idx_telemetry_device_time_desc
    ON telemetry (device_id, recorded_at DESC);
```
