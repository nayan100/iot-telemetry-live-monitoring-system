export interface RuntimeAppConfig {
  MAP_TILE_URL?: string;
  CARTO_API_KEY?: string;
  API_BASE_URL?: string;
  WS_URL?: string;
  SIMULATOR_URL?: string;
}

declare global {
  interface Window {
    __APP_CONFIG__?: RuntimeAppConfig;
  }
}

export const DEFAULT_MAP_TILE_URL =
  'https://{s}.basemaps.cartocdn.com/dark_all/{z}/{x}/{y}{r}.png';

export function resolveApiBaseUrl(overrideBaseUrl?: string): string {
  const runtimeCfg = typeof window !== 'undefined' ? window.__APP_CONFIG__ : undefined;
  const raw =
    overrideBaseUrl ??
    runtimeCfg?.API_BASE_URL ??
    import.meta.env.VITE_API_BASE_URL ??
    '';
  return raw.trim().replace(/\/+$/, '');
}

export function resolveWsUrl(
  overrideWsUrl?: string,
  overrideApiBaseUrl?: string
): string {
  const runtimeCfg = typeof window !== 'undefined' ? window.__APP_CONFIG__ : undefined;
  const explicit = (
    overrideWsUrl ??
    runtimeCfg?.WS_URL ??
    import.meta.env.VITE_WS_URL ??
    ''
  ).trim();
  if (explicit) {
    return explicit;
  }

  const apiBase = resolveApiBaseUrl(overrideApiBaseUrl);
  if (apiBase) {
    const wsBase = apiBase.replace(/^https:/i, 'wss:').replace(/^http:/i, 'ws:');
    return `${wsBase}/ws/telemetry`;
  }

  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  return `${protocol}//${window.location.host}/ws/telemetry`;
}

export function resolveSimulatorHealthUrl(overrideUrl?: string): string {
  const runtimeCfg = typeof window !== 'undefined' ? window.__APP_CONFIG__ : undefined;
  const raw = (
    overrideUrl ??
    runtimeCfg?.SIMULATOR_URL ??
    import.meta.env.VITE_SIMULATOR_URL ??
    ''
  )
    .trim()
    .replace(/\/+$/, '');

  if (!raw) {
    return '';
  }
  return raw.endsWith('/healthz') ? raw : `${raw}/healthz`;
}

export function resolveMapTileUrl(
  overrideUrl?: string,
  overrideApiKey?: string
): string {
  const runtimeCfg = typeof window !== 'undefined' ? window.__APP_CONFIG__ : undefined;

  const rawUrl =
    overrideUrl ??
    (runtimeCfg?.MAP_TILE_URL?.trim() ||
      import.meta.env.VITE_MAP_TILE_URL?.trim() ||
      DEFAULT_MAP_TILE_URL);

  const apiKey = (
    overrideApiKey ??
    runtimeCfg?.CARTO_API_KEY ??
    import.meta.env.VITE_CARTO_API_KEY ??
    ''
  ).trim();

  const baseUrl = rawUrl.trim() || DEFAULT_MAP_TILE_URL;

  if (!apiKey) {
    return baseUrl;
  }

  const encodedKey = encodeURIComponent(apiKey);
  if (baseUrl.includes('{apiKey}') || baseUrl.includes('{CARTO_API_KEY}')) {
    return baseUrl
      .replaceAll('{apiKey}', encodedKey)
      .replaceAll('{CARTO_API_KEY}', encodedKey);
  }

  if (/[?&]key=/.test(baseUrl)) {
    return baseUrl;
  }

  const separator = baseUrl.includes('?') ? '&' : '?';
  return `${baseUrl}${separator}key=${encodedKey}`;
}
