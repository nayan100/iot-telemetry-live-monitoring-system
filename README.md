# Full Stack IoT Telemetry & Live Monitoring System

An end-to-end containerized IoT telemetry platform built with **Golang**, **TimescaleDB (PostgreSQL 16)**, **React + TypeScript**, **MQTT**, and **Docker Compose**.

---

## Live Production Deployment (`prod` Branch)

| Service | Platform | Live URL |
| :--- | :--- | :--- |
| **Frontend Dashboard** | Vercel | [https://iot-telemetry-live-monitoring-syste.vercel.app](https://iot-telemetry-live-monitoring-syste.vercel.app/) |
| **Backend API & WebSocket** | Render | [https://iot-telemetry-backend.onrender.com/readyz](https://iot-telemetry-backend.onrender.com/readyz) |
| **IoT Device Simulator** | Render | [https://iot-telemetry-simulator.onrender.com/healthz](https://iot-telemetry-simulator.onrender.com/healthz) |

> **Note on Render Free Tier:** Backend and simulator instances sleep after 15 minutes of inactivity and wake automatically (~20–40s) when the dashboard opens. See [Production Cloud Reference](docs/CLOUD_DEPLOY.md) for environment configuration.

---

## Local Quickstart

1. **Configure environment variables:**
   ```bash
   cp .env.example .env
   ```
   Edit `MQTT_NAMESPACE` in `.env` to a unique string (e.g., `iot-assessment/<your-name-or-uuid>`) to isolate your topics on the public MQTT broker (`broker.emqx.io`).

2. **Launch the full stack (Simulator + TimescaleDB + Go Backend + React Dashboard):**
   ```bash
   docker compose up --build -d
   ```
   > **EMQX Cloud TLS & CARTO API Key:** If using a managed EMQX Cloud deployment (`ssl://...:8883`), place your CA file at `certs/emqxsl-ca.crt` and set `MQTT_BROKER_URL`, `MQTT_USERNAME`, `MQTT_PASSWORD`, `MQTT_TLS_CA_CERT=/certs/emqxsl-ca.crt`, and `CARTO_API_KEY` in `.env` (see [API & Operations Guide](docs/API_AND_OPERATIONS.md)).
   >
   > **Optional Local Broker:** To run with a local Eclipse Mosquitto container instead of a public broker, set `MQTT_BROKER_URL=tcp://mosquitto:1883` in `.env` and run:
   > ```bash
   > docker compose --profile local-broker up --build -d
   > ```

3. **Open the Live Dashboard:**
   - Dashboard UI: [http://localhost:3000](http://localhost:3000)
   - Backend Health / Readiness: [http://localhost:8080/readyz](http://localhost:8080/readyz)
   - Devices REST API: [http://localhost:8080/api/v1/devices](http://localhost:8080/api/v1/devices)

> **Tip for Demoing the 1-Hour Chart Immediately:** Set `SIM_BACKFILL_MINUTES=60` in `.env` so each virtual sensor emits 60 minutes of smooth historical points on startup before entering the live 5-second loop.

---

## Architecture Overview

```
+-----------------------+       MQTT (5s)        +---------------------+
| Part 1: Go Simulator  | ---------------------> |  Public / Local     |
| 1..5 sensor goroutines|   iot-assessment/<ns>  |  MQTT Broker        |
+-----------------------+                        +----------+----------+
                                                            |
                                              Wildcard Sub  |
                                                            v
+-----------------------+       REST & WS        +---------------------+       pgxpool       +-------------------+
| Part 2C: React + Nginx| <====================> | Part 2A: Go Backend | <===================> | Part 2B:          |
| Leaflet Map + 1h Chart|    /api/* & /ws/*      | Ingest, Hub & API   |    Hypertable SQL     | TimescaleDB PG16  |
+-----------------------+                        +---------------------+                       +-------------------+
```

### Technology Stack

| Layer | Technology | Purpose |
| :--- | :--- | :--- |
| **Simulator (Part 1)** | Go 1.24, `paho.mqtt.golang` | Concurrent virtual sensors (`sensor-001`..`sensor-005`) with smooth Ornstein-Uhlenbeck drift & bounded GPS |
| **Backend (Part 2A)** | Go 1.24, `net/http`, `coder/websocket`, `pgx/v5` | Wildcard MQTT ingestion, validation, bounded worker pool, WebSocket broadcast hub, REST API |
| **Database (Part 2B)** | TimescaleDB (PostgreSQL 16) | `devices` snapshot table + `telemetry` hypertable indexed on `(device_id, recorded_at DESC)` |
| **Frontend (Part 2C)** | React 18, TypeScript, Vite, Zustand, Leaflet, Recharts, Tailwind CSS | Flicker-free live map markers, real-time overlay bubbles, 1-hour historical drill-down drawer |
| **DevOps** | Multi-stage Dockerfiles, Nginx, Docker Compose | Health-checked startup ordering, same-origin API/WS proxy, persistent `pgdata` volume |

---

## Live Verification & Screenshots

### 1. Live Telemetry Map Dashboard
Interactive Leaflet + CARTO Dark basemap showing all 5 active simulated sensors (`sensor-001`..`sensor-005`) with real-time temperature (°C) and humidity (%) overlay bubbles:

![Live IoT Telemetry Map Dashboard](docs/screenshots/dashboard-live.png)

### 2. Historical Temperature Drill-Down (Last 1 Hour)
Clicking any sensor marker opens the live-updating 1-hour historical temperature drawer (`Recharts` + `1h Min / Avg / Max` KPIs):

![1-Hour Historical Temperature Drill-Down](docs/screenshots/dashboard-drilldown.png)

### 3. Live MQTT Subscription Payloads (`EMQX Cloud TLS :8883`)
Real-time JSON telemetry payloads subscribed from `iot-assessment/<namespace>/devices/+/telemetry` over TLS:

![MQTT Subscription Live Payloads](docs/screenshots/mqtt-sub-payload.png)

### 4. Container Orchestration (`docker compose ps`)
All services (`db`, `backend`, `frontend`, `simulator`) running and passing Docker health checks:

![Docker Compose Running Services](docs/screenshots/docker-compose-ps.png)

---

## Repository Structure

```text
.
├── docs/
│   ├── screenshots/             # Live dashboard, MQTT sub, and docker compose ps proof
│   ├── ARCHITECTURE.md          # Architecture, Mermaid diagrams, tradeoffs & DDL schema
│   ├── REQUIREMENTS.md          # Full FR, NFR & Feature matrix (Frontend, Backend, DevOps)
│   ├── API_AND_OPERATIONS.md    # REST/WS API contracts, env reference & runbooks
│   ├── CLOUD_DEPLOY.md          # $0/month cloud hosting guide (Vercel + Render + Neon/Supabase)
│   └── Full Stack IoT Engineering Assignment Specification_v1.0 (4).pdf
├── simulator/                   # Part 1: Multi-Instance Go IoT Device Simulator
├── backend/                     # Part 2A: Go MQTT Ingest, REST API & WebSocket Hub
├── frontend/                    # Part 2C: React + Leaflet + Recharts Dashboard (includes vercel.json)
├── mosquitto/                   # Optional local Eclipse Mosquitto configuration
├── certs/                       # Place emqxsl-ca.crt here for EMQX Cloud TLS (gitignored)
├── render.yaml                  # Render Free Blueprint (iot-backend + iot-simulator)
├── docker-compose.yml           # Unified orchestration with healthchecks
├── .env.example                 # Documented environment template
└── README.md
```

---

## Documentation

- [Architecture, State/Flow Diagrams & Schema](docs/ARCHITECTURE.md)
- [Functional, Non-Functional Requirements & Features](docs/REQUIREMENTS.md)
- [API Reference, Environment Config & Runbooks](docs/API_AND_OPERATIONS.md)
- [Production Cloud Reference (`prod` branch)](docs/CLOUD_DEPLOY.md)

---

## Running Tests Locally

```bash
# Simulator tests
cd simulator && go test -v ./...

# Backend tests
cd backend && go test -v ./...

# Frontend unit tests & production build
cd frontend && npm ci && npm test && npm run build
```
