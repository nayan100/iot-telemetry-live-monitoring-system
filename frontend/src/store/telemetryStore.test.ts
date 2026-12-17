import { beforeEach, describe, expect, it } from 'vitest';
import {
  mergeTelemetryPoint,
  pruneRollingWindow,
  useTelemetryStore,
} from './telemetryStore';

describe('telemetryStore rolling 1h window', () => {
  beforeEach(() => {
    useTelemetryStore.setState({
      deviceIds: [],
      devicesById: {},
      historyByDevice: {},
      historyLoading: {},
      selectedDeviceId: null,
      connectionStatus: 'connecting',
      lastMessageAt: null,
    });
  });

  it('prunes telemetry points older than 1 hour', () => {
    const now = Date.parse('2026-12-01T10:00:00Z');
    const points = [
      { timestamp: '2026-12-01T08:59:55Z', temperature_c: 22.0, humidity_pct: 55.0 },
      { timestamp: '2026-12-01T09:00:00Z', temperature_c: 23.0, humidity_pct: 54.0 },
      { timestamp: '2026-12-01T09:59:55Z', temperature_c: 24.5, humidity_pct: 53.0 },
    ];

    const pruned = pruneRollingWindow(points, now);
    expect(pruned).toHaveLength(2);
    expect(pruned[0].timestamp).toBe('2026-12-01T09:00:00Z');
  });

  it('merges live points chronologically and prevents backfill from regressing live bubble', () => {
    const now = Date.parse('2026-12-01T10:00:00Z');
    const store = useTelemetryStore.getState();

    store.selectDevice('sensor-001');
    store.ingestLiveTelemetry(
      {
        device_id: 'sensor-001',
        timestamp: '2026-12-01T10:00:00Z',
        temperature_c: 26.4,
        humidity_pct: 52.1,
        location: { latitude: 12.9716, longitude: 77.5946 },
      },
      now
    );

    // Older historical/backfill frame arrives out of order
    store.ingestLiveTelemetry(
      {
        device_id: 'sensor-001',
        timestamp: '2026-12-01T09:30:00Z',
        temperature_c: 24.1,
        humidity_pct: 58.0,
        location: { latitude: 12.9716, longitude: 77.5946 },
      },
      now
    );

    const state = useTelemetryStore.getState();
    // Live bubble keeps newer 26.4 °C
    expect(state.devicesById['sensor-001'].temperature_c).toBe(26.4);
    // History preserves both sorted ascending
    expect(state.historyByDevice['sensor-001']).toHaveLength(2);
    expect(state.historyByDevice['sensor-001'][0].temperature_c).toBe(24.1);
    expect(state.historyByDevice['sensor-001'][1].temperature_c).toBe(26.4);
  });

  it('deduplicates identical timestamps when merging', () => {
    const now = Date.parse('2026-12-01T10:00:00Z');
    const initial = [
      { timestamp: '2026-12-01T09:59:55Z', temperature_c: 24.0, humidity_pct: 55.0 },
    ];
    const merged = mergeTelemetryPoint(
      initial,
      { timestamp: '2026-12-01T09:59:55Z', temperature_c: 24.2, humidity_pct: 55.1 },
      now
    );
    expect(merged).toHaveLength(1);
    expect(merged[0].temperature_c).toBe(24.2);
  });
});
