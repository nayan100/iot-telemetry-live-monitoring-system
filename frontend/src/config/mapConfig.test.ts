import { describe, expect, it } from 'vitest';
import {
  DEFAULT_MAP_TILE_URL,
  resolveApiBaseUrl,
  resolveMapTileUrl,
  resolveSimulatorHealthUrl,
  resolveWsUrl,
} from './mapConfig';

describe('resolveMapTileUrl', () => {
  it('returns default CARTO dark tile URL when no overrides or key exist', () => {
    expect(resolveMapTileUrl(undefined, '')).toBe(DEFAULT_MAP_TILE_URL);
  });

  it('appends key query parameter when CARTO_API_KEY is provided', () => {
    expect(resolveMapTileUrl(DEFAULT_MAP_TILE_URL, 'my-secret-key')).toBe(
      `${DEFAULT_MAP_TILE_URL}?key=my-secret-key`
    );
  });

  it('uses & when URL already has query parameters', () => {
    expect(resolveMapTileUrl('https://tiles.example.com/{z}/{x}/{y}.png?style=dark', 'k123')).toBe(
      'https://tiles.example.com/{z}/{x}/{y}.png?style=dark&key=k123'
    );
  });

  it('replaces {apiKey} placeholder when present in template URL', () => {
    expect(
      resolveMapTileUrl('https://api.maptiler.com/maps/dark/{z}/{x}/{y}.png?key={apiKey}', 'abc')
    ).toBe('https://api.maptiler.com/maps/dark/{z}/{x}/{y}.png?key=abc');
  });
});

describe('resolveApiBaseUrl and resolveWsUrl', () => {
  it('strips trailing slashes from API base URL', () => {
    expect(resolveApiBaseUrl('https://iot-backend.onrender.com///')).toBe(
      'https://iot-backend.onrender.com'
    );
  });

  it('derives wss:// URL automatically from HTTPS API base URL', () => {
    expect(resolveWsUrl('', 'https://iot-backend.onrender.com/')).toBe(
      'wss://iot-backend.onrender.com/ws/telemetry'
    );
  });

  it('uses explicit WS URL when provided', () => {
    expect(
      resolveWsUrl('wss://custom.example.com/ws/telemetry', 'https://ignored.example.com')
    ).toBe('wss://custom.example.com/ws/telemetry');
  });

  it('resolves optional simulator health URL cleanly', () => {
    expect(resolveSimulatorHealthUrl('')).toBe('');
    expect(resolveSimulatorHealthUrl('https://iot-telemetry-simulator.onrender.com/')).toBe(
      'https://iot-telemetry-simulator.onrender.com/healthz'
    );
    expect(resolveSimulatorHealthUrl('https://iot-telemetry-simulator.onrender.com/healthz')).toBe(
      'https://iot-telemetry-simulator.onrender.com/healthz'
    );
  });
});
