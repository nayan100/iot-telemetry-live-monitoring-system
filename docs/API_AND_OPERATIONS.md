# API Reference & Operations Guide

## 1. Environment Variables (`.env`)

| Variable | Default | Description |
| :--- | :--- | :--- |
| `MQTT_BROKER_URL` | `tcp://broker.emqx.io:1883` | MQTT broker URI (`ssl://...:8883` for EMQX Cloud TLS, or `tcp://mosquitto:1883` for local profile) |
| `MQTT_NAMESPACE` | `iot-assessment/change-me-unique-id` | Unique topic prefix (`<namespace>/devices/<id>/telemetry`) |
| `MQTT_QOS` | `1` | MQTT QoS level (`0`, `1`, or `2`) |
| `MQTT_USERNAME` | `""` | MQTT client username (required for EMQX Cloud) |
| `MQTT_PASSWORD` | `""` | MQTT client password (required for EMQX Cloud) |
| `MQTT_TLS_CA_CERT` | `""` | Path to CA cert inside container (e.g. `/certs/emqxsl-ca.crt`) |
| `MQTT_TLS_INSECURE_SKIP_VERIFY` | `false` | Skip TLS certificate verification (keep `false` when using `emqxsl-ca.crt`) |
| `SIM_DEVICE_COUNT` | `5` | Number of simulated sensors (clamped to `1..5`) |
| `SIM_PUBLISH_INTERVAL` | `5s` | Sampling & publish interval per simulated device |
| `SIM_BACKFILL_MINUTES` | `0` | Optional startup history backfill in minutes (`60` populates a full 1h chart immediately) |
| `GEO_MIN_LAT` / `GEO_MAX_LAT` | `12.85` / `13.10` | Latitude bounding box for fixed device GPS initialization |
| `GEO_MIN_LON` / `GEO_MAX_LON` | `77.45` / `77.75` | Longitude bounding box for fixed device GPS initialization |
| `POSTGRES_USER` | `iot_user` | PostgreSQL / TimescaleDB username |
| `POSTGRES_PASSWORD` | `iot_secret_password` | PostgreSQL / TimescaleDB password |
| `POSTGRES_DB` | `iot_telemetry` | PostgreSQL / TimescaleDB database name |
| `BACKEND_PORT` | `8080` | Host port mapped to Go backend HTTP/WS server |
| `FRONTEND_PORT` | `3000` | Host port mapped to Nginx + React dashboard |
| `MAP_TILE_URL` | `https://{s}.basemaps.cartocdn.com/dark_all/{z}/{x}/{y}{r}.png` | Map tile template URL (supports `{apiKey}` placeholder) |
| `CARTO_API_KEY` | `""` | Optional CARTO / tile provider API key injected at container startup (`?key=`) |
| `RETENTION_HOURS` | `24` | Telemetry retention window pruned hourly by backend |

---

## 2. Backend HTTP & WebSocket API

### `GET /healthz`
Process liveness probe.
```json
{ "status": "ok" }
```

### `GET /readyz`
Checks PostgreSQL `Ping()` and MQTT broker `IsConnected()`. Returns `200 OK` when ready or `503 Service Unavailable` otherwise.
```json
{
  "status": "ready",
  "db_connected": true,
  "mqtt_connected": true,
  "ws_clients": 1
}
```

### `GET /api/v1/devices`
Returns all discovered devices with their fixed GPS coordinates and latest telemetry snapshot.
```json
{
  "devices": [
    {
      "device_id": "sensor-001",
      "location": { "latitude": 12.9716, "longitude": 77.5946 },
      "temperature_c": 24.6,
      "humidity_pct": 58.2,
      "last_seen_at": "2026-12-01T09:15:00Z"
    }
  ]
}
```

### `GET /api/v1/devices/{deviceId}/telemetry?window=1h`
Returns chronological time-series telemetry for `{deviceId}` over the trailing `window` (default `1h`, accepted range `1m`..`24h`).
```json
{
  "device_id": "sensor-001",
  "window": "1h",
  "points": [
    {
      "timestamp": "2026-12-01T08:15:00Z",
      "temperature_c": 24.1,
      "humidity_pct": 59.0
    }
  ]
}
```

### `GET /ws/telemetry` (WebSocket)
Streams live telemetry packets immediately as MQTT messages are ingested and persisted:
```json
{
  "type": "telemetry",
  "data": {
    "device_id": "sensor-001",
    "timestamp": "2026-12-01T09:15:00Z",
    "temperature_c": 24.6,
    "humidity_pct": 58.2,
    "location": { "latitude": 12.9716, "longitude": 77.5946 }
  }
}
```

---

## 3. Operations & Runbooks

### Public MQTT Broker Mode (Default)
1. Copy `.env.example` to `.env` and set a unique `MQTT_NAMESPACE`.
2. Start all services:
   ```bash
   docker compose up --build -d
   ```
3. Open `http://localhost:3000`.

### EMQX Cloud TLS Mode (Port 8883 + `emqxsl-ca.crt`)
1. Download your EMQX Cloud deployment's CA certificate and save it as `certs/emqxsl-ca.crt`.
2. In EMQX Cloud Console (**Access Control -> Authentication**), create client credentials with Publish/Subscribe permissions on `<MQTT_NAMESPACE>/devices/#`.
3. Update `.env`:
   ```env
   MQTT_BROKER_URL=ssl://g2ffd41b.ala.asia-southeast1.emqxsl.com:8883
   MQTT_USERNAME=<your-emqx-username>
   MQTT_PASSWORD=<your-emqx-password>
   MQTT_TLS_CA_CERT=/certs/emqxsl-ca.crt
   MQTT_TLS_INSECURE_SKIP_VERIFY=false
   CARTO_API_KEY=<your-carto-api-key>
   ```
4. Launch or recreate containers (`./certs` is mounted read-only to `/certs` in both `backend` and `simulator`):
   ```bash
   docker compose up --build -d
   ```

### Local Mosquitto Broker Mode (Offline / Isolated)
1. Set `MQTT_BROKER_URL=tcp://mosquitto:1883` in `.env`.
2. Start with the `local-broker` profile:
   ```bash
   docker compose --profile local-broker up --build -d
   ```

### Instant 1-Hour Chart Demo Mode
Set `SIM_BACKFILL_MINUTES=60` in `.env` and restart the simulator (`docker compose up -d --force-recreate simulator`) to pre-populate 60 minutes of smooth 5-second historical data before continuing live updates.

### Running Unit Tests Locally
```bash
cd simulator && go test -v ./...
cd ../backend && go test -v ./...
cd ../frontend && npm test && npm run build
```
