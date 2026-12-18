# Production Cloud Deployment Reference (`prod` Branch)

The production stack runs at **$0/month** from the `prod` branch across Vercel, Render, managed PostgreSQL, and EMQX Cloud Serverless.

---

## Live Service Endpoints

| Layer | Provider | Live URL / Endpoint |
| :--- | :--- | :--- |
| **Frontend Dashboard** | Vercel | `https://iot-telemetry-live-monitoring-syste.vercel.app` |
| **Backend API & WebSocket** | Render | `https://iot-telemetry-backend.onrender.com` (`/readyz`, `/api/v1/devices`, `/ws/telemetry`) |
| **IoT Device Simulator** | Render | `https://iot-telemetry-simulator.onrender.com` (`/healthz`) |
| **MQTT Broker** | EMQX Cloud Serverless | `ssl://g2ffd41b.ala.asia-southeast1.emqxsl.com:8883` |
| **Database** | Managed PostgreSQL 16 | External `DATABASE_URL` (`sslmode=require`) |

> **PostgreSQL Compatibility:** `backend/migrations/001_init.sql` applies automatically on backend startup and gracefully skips TimescaleDB `create_hypertable` on standard PostgreSQL providers while keeping the `(device_id, recorded_at DESC)` composite index.

---

## Production Environment Variables

### Backend (`iot-telemetry-backend` on Render)
- `DATABASE_URL` — PostgreSQL connection string (`?sslmode=require`)
- `MQTT_BROKER_URL` — `ssl://g2ffd41b.ala.asia-southeast1.emqxsl.com:8883`
- `MQTT_NAMESPACE` — Unique topic prefix (`<namespace>/devices/+/telemetry`)
- `MQTT_USERNAME` / `MQTT_PASSWORD` — EMQX Cloud client credentials
- `MQTT_TLS_CA_CERT_PEM` — EMQX Cloud CA certificate (`emqxsl-ca.crt` contents or base64 PEM)
- `CORS_ALLOWED_ORIGIN` — `https://iot-telemetry-live-monitoring-syste.vercel.app` *(trailing slashes are normalized automatically; supports comma-separated origins)*
- `RETENTION_HOURS` — `24`

### Simulator (`iot-telemetry-simulator` on Render)
- `MQTT_BROKER_URL` — `ssl://g2ffd41b.ala.asia-southeast1.emqxsl.com:8883`
- `MQTT_NAMESPACE` — Same namespace as backend
- `MQTT_USERNAME` / `MQTT_PASSWORD` — EMQX Cloud client credentials
- `MQTT_TLS_CA_CERT_PEM` — EMQX Cloud CA certificate (`emqxsl-ca.crt` contents or base64 PEM)
- `SIM_DEVICE_COUNT` — `5`
- `SIM_PUBLISH_INTERVAL` — `5s`
- `GEO_MIN_LAT` / `GEO_MAX_LAT` / `GEO_MIN_LON` / `GEO_MAX_LON` — `12.85` / `13.10` / `77.45` / `77.75`

### Frontend (Vercel)
- `VITE_API_BASE_URL` — `https://iot-telemetry-backend.onrender.com`
- `VITE_SIMULATOR_URL` — `https://iot-telemetry-simulator.onrender.com` *(wakes the Render simulator automatically when the dashboard opens)*
- `VITE_CARTO_API_KEY` — CARTO basemap API key
- *(Optional)* `VITE_MAP_TILE_URL` — `https://{s}.basemaps.cartocdn.com/dark_all/{z}/{x}/{y}{r}.png`
- *(Note: `VITE_WS_URL` is derived automatically as `wss://iot-telemetry-backend.onrender.com/ws/telemetry` from `VITE_API_BASE_URL`.)*

---

## Verification & Cold-Start Behavior

1. **Backend Readiness & CORS Check:**
   ```bash
   curl -i -H "Origin: https://iot-telemetry-live-monitoring-syste.vercel.app" \
     https://iot-telemetry-backend.onrender.com/readyz
   ```
   Confirm HTTP `200`, `"db_connected": true`, `"mqtt_connected": true`, and `access-control-allow-origin: https://iot-telemetry-live-monitoring-syste.vercel.app`.
2. **Simulator Health Check:**
   ```bash
   curl https://iot-telemetry-simulator.onrender.com/healthz
   ```
   Confirm `{"device_count":5,"status":"ok"}`.
3. **Render Free Tier Cold Start:** Free Render Web Services sleep after 15 minutes without inbound HTTP traffic (~20–40s cold start). The dashboard automatically retries `/api/v1/devices` with exponential backoff and wakes the simulator when `VITE_SIMULATOR_URL` is configured.
