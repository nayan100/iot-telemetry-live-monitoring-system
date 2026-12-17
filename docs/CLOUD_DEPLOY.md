# Zero-Cost ($0/Month) Cloud Deployment Guide (`prod` Branch)

This guide deploys the entire Full Stack IoT Telemetry & Live Monitoring System at **$0/month** from the `prod` branch using free cloud tiers:

| Layer | Provider | Tier | Notes |
| :--- | :--- | :--- | :--- |
| **MQTT Broker** | **EMQX Cloud Serverless** | $0/mo | TLS on port `8883` (`g2ffd41b.ala.asia-southeast1.emqxsl.com`) |
| **Database** | **Neon.tech** or **Supabase** | $0/mo | Standard PostgreSQL 16 (migration automatically skips TimescaleDB extension) |
| **Backend + Simulator** | **Render** (`render.yaml`) | $0/mo | Two Free Docker Web Services (`/readyz` and `/healthz` probes) |
| **Frontend Dashboard** | **Vercel** (`frontend/vercel.json`) | $0/mo | Always-on global static CDN |

---

## Step 1: Provision a $0 PostgreSQL Database (Neon or Supabase)

1. Create a free project on **[Neon](https://neon.tech/)** (recommended, zero sleep penalty on connection) or **[Supabase](https://supabase.com/)**.
2. Copy the PostgreSQL connection string (`DATABASE_URL`), ensuring `?sslmode=require` is included:
   ```text
   postgres://<user>:<password>@<host>/<db>?sslmode=require
   ```
3. You do **not** need to run SQL manually — `backend/migrations/001_init.sql` runs automatically on startup and gracefully falls back to standard PostgreSQL tables + `(device_id, recorded_at DESC)` B-Tree indexing when TimescaleDB is absent.

---

## Step 2: Deploy Backend & Simulator on Render ($0 Free Plan)

1. In the Render Dashboard, choose **New -> Blueprint** and connect `https://github.com/nayan100/iot-telemetry-live-monitoring-system`.
2. Select branch **`prod`** (`render.yaml` is configured for `branch: prod` and `plan: free`).
3. Fill in the prompted secrets for both `iot-telemetry-backend` and `iot-telemetry-simulator`:
   - `MQTT_NAMESPACE`: your unique topic prefix (e.g., `iot-assessment/prod-01`)
   - `MQTT_USERNAME` / `MQTT_PASSWORD`: your EMQX Cloud client credentials
   - `MQTT_TLS_CA_CERT_PEM`: paste the contents of `certs/emqxsl-ca.crt` (raw PEM or base64-encoded PEM, e.g. `base64 -w0 certs/emqxsl-ca.crt`)
   - On `iot-telemetry-backend` only:
     - `DATABASE_URL`: your Neon / Supabase connection string
     - `CORS_ALLOWED_ORIGIN`: your Vercel URL once created (e.g., `https://iot-telemetry-dashboard.vercel.app`, or `*` initially)
4. Wait for both Render services to deploy and note the backend URL (e.g., `https://iot-telemetry-backend.onrender.com`).

> **Note on Render Free Tier:** Render Free Web Services sleep after 15 minutes with no inbound HTTP requests (~25–40s cold start on first request). Keeping the dashboard open (or using an external `/healthz` ping every 10 minutes during demos) keeps both services active.

---

## Step 3: Deploy Frontend on Vercel ($0 Free Plan)

1. In Vercel, click **Add New -> Project** and import `nayan100/iot-telemetry-live-monitoring-system`.
2. Set **Production Branch** to `prod` and **Root Directory** to `frontend`.
3. Add these **Environment Variables** in Vercel:
   - `VITE_API_BASE_URL` = `https://iot-telemetry-backend.onrender.com` *(your Render backend URL, no trailing slash)*
   - `VITE_CARTO_API_KEY` = `<your-carto-api-key>`
   - *(Optional)* `VITE_MAP_TILE_URL` = `https://{s}.basemaps.cartocdn.com/dark_all/{z}/{x}/{y}{r}.png`
   - *(Note: `VITE_WS_URL` is automatically derived as `wss://<backend-host>/ws/telemetry` from `VITE_API_BASE_URL`.)*
4. Deploy! Then update `CORS_ALLOWED_ORIGIN` on Render (`iot-telemetry-backend`) to your Vercel URL (e.g., `https://your-app.vercel.app`).

---

## Step 4: Verify Production Deployment

1. Check backend readiness:
   ```bash
   curl https://<your-render-backend>.onrender.com/readyz
   ```
   Confirm `"db_connected": true` and `"mqtt_connected": true`.
2. Check simulator health:
   ```bash
   curl https://<your-render-simulator>.onrender.com/healthz
   ```
3. Open your Vercel URL, confirm **Live Stream Connected**, verify all 5 markers appear with CARTO tiles, and click a marker to inspect the 1-hour temperature chart.
