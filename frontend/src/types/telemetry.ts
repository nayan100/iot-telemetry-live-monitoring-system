export interface GeoLocation {
  latitude: number;
  longitude: number;
}

export interface TelemetryPayload {
  device_id: string;
  timestamp: string;
  temperature_c: number;
  humidity_pct: number;
  location: GeoLocation;
}

export interface DeviceSummary {
  device_id: string;
  location: GeoLocation;
  temperature_c: number;
  humidity_pct: number;
  last_seen_at: string;
}

export interface TelemetryPoint {
  timestamp: string;
  temperature_c: number;
  humidity_pct: number;
}

export interface WSMessage {
  type: 'telemetry';
  data: TelemetryPayload;
}

export type ConnectionStatus =
  | 'connecting'
  | 'connected'
  | 'reconnecting'
  | 'disconnected';
