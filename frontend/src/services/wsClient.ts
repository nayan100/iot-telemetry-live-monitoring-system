import type { ConnectionStatus, TelemetryPayload, WSMessage } from '../types/telemetry';

interface WSClientOptions {
  onStatusChange: (status: ConnectionStatus) => void;
  onTelemetry: (payload: TelemetryPayload) => void;
  onReconnect: () => void;
}

export class TelemetryWSClient {
  private ws: WebSocket | null = null;
  private retryAttempt = 0;
  private retryTimer: number | null = null;
  private stopped = false;
  private hasConnectedOnce = false;
  private readonly options: WSClientOptions;

  constructor(options: WSClientOptions) {
    this.options = options;
  }

  public start(): void {
    this.stopped = false;
    this.connect();
  }

  public stop(): void {
    this.stopped = true;
    if (this.retryTimer !== null) {
      window.clearTimeout(this.retryTimer);
      this.retryTimer = null;
    }
    if (this.ws) {
      this.ws.close(1000, 'client unmount');
      this.ws = null;
    }
    this.options.onStatusChange('disconnected');
  }

  private resolveUrl(): string {
    const explicit = import.meta.env.VITE_WS_URL;
    if (explicit) {
      return explicit;
    }
    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    return `${protocol}//${window.location.host}/ws/telemetry`;
  }

  private connect(): void {
    if (this.stopped) return;

    this.options.onStatusChange(this.hasConnectedOnce ? 'reconnecting' : 'connecting');

    const socket = new WebSocket(this.resolveUrl());
    this.ws = socket;

    socket.onopen = () => {
      const wasReconnect = this.hasConnectedOnce;
      this.hasConnectedOnce = true;
      this.retryAttempt = 0;
      this.options.onStatusChange('connected');
      if (wasReconnect) {
        this.options.onReconnect();
      }
    };

    socket.onmessage = (event: MessageEvent<string>) => {
      try {
        const msg = JSON.parse(event.data) as WSMessage;
        if (msg.type === 'telemetry' && msg.data) {
          this.options.onTelemetry(msg.data);
        }
      } catch {
        // Ignore malformed frames cleanly
      }
    };

    socket.onclose = () => {
      this.ws = null;
      if (this.stopped) return;
      this.scheduleReconnect();
    };

    socket.onerror = () => {
      // onclose fires immediately after onerror in standard browsers
    };
  }

  private scheduleReconnect(): void {
    this.options.onStatusChange('reconnecting');
    const baseMs = Math.min(15000, 1000 * Math.pow(2, this.retryAttempt));
    const jitterMs = Math.floor(Math.random() * 500);
    this.retryAttempt += 1;

    this.retryTimer = window.setTimeout(() => {
      this.retryTimer = null;
      this.connect();
    }, baseMs + jitterMs);
  }
}
