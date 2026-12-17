import { resolveApiBaseUrl } from '../config/mapConfig';
import type { DeviceSummary, TelemetryPoint } from '../types/telemetry';

export async function fetchDevices(signal?: AbortSignal): Promise<DeviceSummary[]> {
  const apiBase = resolveApiBaseUrl();
  const res = await fetch(`${apiBase}/api/v1/devices`, { signal });
  if (!res.ok) {
    throw new Error(`Failed to fetch devices (${res.status})`);
  }
  const body = (await res.json()) as { devices?: DeviceSummary[] };
  return body.devices ?? [];
}

export async function fetchDeviceHistory(
  deviceId: string,
  windowParam = '1h',
  signal?: AbortSignal
): Promise<TelemetryPoint[]> {
  const apiBase = resolveApiBaseUrl();
  const encodedId = encodeURIComponent(deviceId);
  const res = await fetch(
    `${apiBase}/api/v1/devices/${encodedId}/telemetry?window=${encodeURIComponent(windowParam)}`,
    { signal }
  );
  if (!res.ok) {
    throw new Error(`Failed to fetch history for ${deviceId} (${res.status})`);
  }
  const body = (await res.json()) as { points?: TelemetryPoint[] };
  return body.points ?? [];
}
