import { create } from 'zustand';
import type {
  ConnectionStatus,
  DeviceSummary,
  TelemetryPayload,
  TelemetryPoint,
} from '../types/telemetry';

const ONE_HOUR_MS = 60 * 60 * 1000;

export function pruneRollingWindow(
  points: TelemetryPoint[],
  referenceNowMs: number
): TelemetryPoint[] {
  const cutoffMs = referenceNowMs - ONE_HOUR_MS;
  return points.filter((p) => Date.parse(p.timestamp) >= cutoffMs);
}

export function mergeTelemetryPoint(
  existing: TelemetryPoint[],
  incoming: TelemetryPoint,
  referenceNowMs: number
): TelemetryPoint[] {
  const incomingMs = Date.parse(incoming.timestamp);
  if (Number.isNaN(incomingMs) || incomingMs < referenceNowMs - ONE_HOUR_MS) {
    return pruneRollingWindow(existing, referenceNowMs);
  }

  // Avoid duplicate timestamps while keeping chronological order
  const filtered = existing.filter((p) => p.timestamp !== incoming.timestamp);
  filtered.push(incoming);
  filtered.sort((a, b) => Date.parse(a.timestamp) - Date.parse(b.timestamp));

  return pruneRollingWindow(filtered, referenceNowMs);
}

interface TelemetryState {
  deviceIds: string[];
  devicesById: Record<string, DeviceSummary>;
  historyByDevice: Record<string, TelemetryPoint[]>;
  historyLoading: Record<string, boolean>;
  selectedDeviceId: string | null;
  connectionStatus: ConnectionStatus;
  lastMessageAt: string | null;
  devicesHydrated: boolean;
  hydrateError: string | null;
  hydrateDevices: (devices: DeviceSummary[]) => void;
  setHydrateError: (error: string | null) => void;
  ingestLiveTelemetry: (payload: TelemetryPayload, nowMs?: number) => void;
  setDeviceHistory: (deviceId: string, points: TelemetryPoint[], nowMs?: number) => void;
  setHistoryLoading: (deviceId: string, loading: boolean) => void;
  selectDevice: (deviceId: string | null) => void;
  setConnectionStatus: (status: ConnectionStatus) => void;
}

export const useTelemetryStore = create<TelemetryState>((set) => ({
  deviceIds: [],
  devicesById: {},
  historyByDevice: {},
  historyLoading: {},
  selectedDeviceId: null,
  connectionStatus: 'connecting',
  lastMessageAt: null,
  devicesHydrated: false,
  hydrateError: null,

  hydrateDevices: (devices) =>
    set((state) => {
      const nextDevices = { ...state.devicesById };
      const idSet = new Set(state.deviceIds);

      for (const dev of devices) {
        idSet.add(dev.device_id);
        const existing = nextDevices[dev.device_id];
        if (!existing || Date.parse(dev.last_seen_at) >= Date.parse(existing.last_seen_at)) {
          nextDevices[dev.device_id] = dev;
        }
      }

      const sortedIds = Array.from(idSet).sort();
      const idsChanged =
        sortedIds.length !== state.deviceIds.length ||
        sortedIds.some((id, idx) => id !== state.deviceIds[idx]);

      return {
        deviceIds: idsChanged ? sortedIds : state.deviceIds,
        devicesById: nextDevices,
        devicesHydrated: true,
        hydrateError: null,
      };
    }),

  setHydrateError: (hydrateError) => set({ hydrateError }),

  ingestLiveTelemetry: (payload, nowMs = Date.now()) =>
    set((state) => {
      const existing = state.devicesById[payload.device_id];
      const payloadMs = Date.parse(payload.timestamp);
      const isNewerOrEqual =
        !existing ||
        (!Number.isNaN(payloadMs) && payloadMs >= Date.parse(existing.last_seen_at));

      const nextDevice: DeviceSummary = isNewerOrEqual
        ? {
            device_id: payload.device_id,
            location: payload.location,
            temperature_c: payload.temperature_c,
            humidity_pct: payload.humidity_pct,
            last_seen_at: payload.timestamp,
          }
        : existing;

      const idSet = new Set(state.deviceIds);
      const isNewDevice = !idSet.has(payload.device_id);
      if (isNewDevice) {
        idSet.add(payload.device_id);
      }

      // Only maintain rolling history buffer if this device's history has been loaded or selected
      let nextHistoryByDevice = state.historyByDevice;
      if (
        state.historyByDevice[payload.device_id] !== undefined ||
        state.selectedDeviceId === payload.device_id
      ) {
        const currentSeries = state.historyByDevice[payload.device_id] ?? [];
        const updatedSeries = mergeTelemetryPoint(
          currentSeries,
          {
            timestamp: payload.timestamp,
            temperature_c: payload.temperature_c,
            humidity_pct: payload.humidity_pct,
          },
          nowMs
        );
        nextHistoryByDevice = {
          ...state.historyByDevice,
          [payload.device_id]: updatedSeries,
        };
      }

      return {
        deviceIds: isNewDevice ? Array.from(idSet).sort() : state.deviceIds,
        devicesById: {
          ...state.devicesById,
          [payload.device_id]: nextDevice,
        },
        historyByDevice: nextHistoryByDevice,
        lastMessageAt: payload.timestamp,
        devicesHydrated: true,
        hydrateError: null,
      };
    }),

  setDeviceHistory: (deviceId, points, nowMs = Date.now()) =>
    set((state) => ({
      historyByDevice: {
        ...state.historyByDevice,
        [deviceId]: pruneRollingWindow(points, nowMs),
      },
      historyLoading: {
        ...state.historyLoading,
        [deviceId]: false,
      },
    })),

  setHistoryLoading: (deviceId, loading) =>
    set((state) => ({
      historyLoading: {
        ...state.historyLoading,
        [deviceId]: loading,
      },
    })),

  selectDevice: (deviceId) => set({ selectedDeviceId: deviceId }),

  setConnectionStatus: (connectionStatus) => set({ connectionStatus }),
}));
