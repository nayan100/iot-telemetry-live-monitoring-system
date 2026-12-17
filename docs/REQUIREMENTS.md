# Requirements & Feature Matrix

This document catalogs the Functional Requirements (FR), Non-Functional Requirements (NFR), and implemented Features across **Frontend**, **Backend & Simulator**, and **DevOps**.

---

## 1. Functional Requirements (FR)

### 1.1 Frontend (React Dashboard)

| ID | Requirement | Status | Implementation |
| :--- | :--- | :--- | :--- |
| **FR-FE-01** | Interactive Live Map | Implemented | `frontend/src/components/LiveMap.tsx` using `react-leaflet` & CartoDB Dark tiles |
| **FR-FE-02** | Real-Time Telemetry Bubbles | Implemented | Permanent Leaflet `<Tooltip>` overlays displaying `device_id`, `°C`, and `%` RH |
| **FR-FE-03** | 1-Hour Historical Drill-Down | Implemented | `frontend/src/components/DeviceDrawer.tsx` with `Recharts` area/line graph |
| **FR-FE-04** | REST Hydration | Implemented | `GET /api/v1/devices` on load + `GET /api/v1/devices/{id}/telemetry?window=1h` on drill-down |
| **FR-FE-05** | Live Rolling Window Sync | Implemented | `mergeTelemetryPoint` appends live WS readings and prunes points older than 60m |
| **FR-FE-06** | Connection & Empty States | Implemented | `StatusBar.tsx` live badge (`Connected`, `Connecting`, `Reconnecting`, `Disconnected`) |

### 1.2 Backend (Golang + TimescaleDB) & Simulator

| ID | Requirement | Status | Implementation |
| :--- | :--- | :--- | :--- |
| **FR-SIM-01** | Multi-Instance Concurrency (1..5) | Implemented | `simulator/internal/sim/runner.go` spawns clamped `1..5` concurrent goroutines |
| **FR-SIM-02** | Fixed Bounded GPS Coordinates | Implemented | `simulator/internal/sim/device.go` initializes coordinates once inside `GEO_*` bounds |
| **FR-SIM-03** | Smooth Environmental Modeling | Implemented | Mean-reverting Ornstein-Uhlenbeck random walk for temperature & humidity |
| **FR-SIM-04** | 5-Second Telemetry Publishing | Implemented | Ticker publishes JSON to `<MQTT_NAMESPACE>/devices/<id>/telemetry` every `SIM_PUBLISH_INTERVAL` |
| **FR-SIM-05** | Optional History Backfill | Implemented | `SIM_BACKFILL_MINUTES` (default `0`; set `60` for instant 1h chart demos) |
| **FR-BE-01** | Namespaced Wildcard Ingestion | Implemented | `backend/internal/mqtt/consumer.go` subscribes to `<MQTT_NAMESPACE>/devices/+/telemetry` |
| **FR-BE-02** | Strict Payload Validation | Implemented | `backend/internal/model/telemetry.go` validates IDs, RFC3339 timestamps, finite floats, and ranges |
| **FR-BE-03** | MQTT Resilience | Implemented | Paho `AutoReconnect` + `OnConnectHandler` re-subscription |
| **FR-BE-04** | Time-Series Persistence | Implemented | `backend/internal/storage/postgres.go` with TimescaleDB hypertable & `(device_id, recorded_at DESC)` index |
| **FR-BE-05** | REST & Health APIs | Implemented | `backend/internal/api/handlers.go` (`/api/v1/devices`, `/telemetry`, `/healthz`, `/readyz`) |
| **FR-BE-06** | Live WebSocket Streaming | Implemented | `backend/internal/stream/hub.go` (`/ws/telemetry`) |
| **FR-BE-07** | Graceful Shutdown | Implemented | `SIGINT`/`SIGTERM` drains HTTP server, MQTT consumer queue, and DB pool |

### 1.3 DevOps (Docker & Infrastructure)

| ID | Requirement | Status | Implementation |
| :--- | :--- | :--- | :--- |
| **FR-DO-01** | Multi-Stage Dockerfiles | Implemented | `simulator/Dockerfile`, `backend/Dockerfile`, `frontend/Dockerfile` |
| **FR-DO-02** | Docker Compose Orchestration | Implemented | Root `docker-compose.yml` + optional `--profile local-broker` (`mosquitto`) |
| **FR-DO-03** | Documented Env Configuration | Implemented | `.env.example` covering broker, namespace, simulator, geo bounds, DB, and ports |
| **FR-DO-04** | Idempotent Embedded Migrations | Implemented | `backend/migrations/001_init.sql` applied automatically on backend startup |
| **FR-DO-05** | Healthchecks & Startup Ordering | Implemented | `pg_isready` (`db`), `/readyz` (`backend`), `/healthz` (`frontend`) |

---

## 2. Non-Functional Requirements (NFR)

### 2.1 Frontend
- **NFR-FE-01 (Flicker-Free Rendering)**: Static marker icons + `React.memo` per-device Zustand selectors ensure zero map or marker flicker on 5-second updates.
- **NFR-FE-02 (Chart Responsiveness)**: Recharts `isAnimationActive={false}` keeps 720-point 1-hour live updates smooth (`< 16 ms`).
- **NFR-FE-03 (Resilience)**: Exponential backoff + jitter WebSocket reconnection with automatic REST state resync.
- **NFR-FE-04 (Accessibility & UX)**: Keyboard `Escape` dismisses the drill-down drawer while keeping the map interactive for switching sensors.

### 2.2 Backend
- **NFR-BE-01 (Low Latency & Lock Safety)**: Device-sharded bounded ingestion channels (`4 x 256`) + sequential committed upsert/insert with `40P01` retry guard + immediate WS fan-out.
- **NFR-BE-02 (Backpressure Protection)**: Slow WebSocket clients with full `64`-frame buffers are evicted cleanly without stalling MQTT ingestion.
- **NFR-BE-03 (Query Performance)**: Composite `(device_id, recorded_at DESC)` index + TimescaleDB hypertable chunk pruning for 1-hour lookups.
- **NFR-BE-04 (Observability)**: Structured JSON logging (`log/slog`) across both Go services plus `/healthz` and `/readyz` probes.

### 2.3 DevOps
- **NFR-DO-01 (Reproducible Minimal Images)**: Multi-stage Alpine builds (`CGO_ENABLED=0` static Go binaries) running as non-root `appuser`.
- **NFR-DO-02 (Zero-Friction Launch)**: Single command `cp .env.example .env && docker compose up --build` boots the complete platform.
- **NFR-DO-03 (Origin & CORS Hygiene)**: Nginx reverse-proxies `/api` and `/ws` under the frontend origin (`:3000`).

---

## 3. Feature Summary

- **Frontend**: Interactive dark-mode fleet map, auto-fit bounds + "Fit Fleet" control, live temperature/humidity overlay bubbles, quick sensor selector bar, live WebSocket connection status indicator, and 1-hour drill-down drawer with Min/Avg/Max KPIs and area line chart.
- **Backend & Simulator**: 1–5 concurrent virtual sensors with realistic smooth climate drift, public or local MQTT support, strict payload validation, TimescaleDB persistence with automatic retention pruning, REST APIs, and WebSocket push hub.
- **DevOps**: Health-checked Docker Compose stack, persistent `pgdata` volume, optional local Eclipse Mosquitto profile, and automated unit tests for Simulator, Backend, and Frontend store logic.
