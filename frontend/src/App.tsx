import { useCallback, useEffect, useRef } from 'react';
import { DeviceDrawer } from './components/DeviceDrawer';
import { LiveMap } from './components/LiveMap';
import { StatusBar } from './components/StatusBar';
import { resolveSimulatorHealthUrl } from './config/mapConfig';
import { fetchDeviceHistory, fetchDevices } from './services/api';
import { TelemetryWSClient } from './services/wsClient';
import { useTelemetryStore } from './store/telemetryStore';

export function App() {
  const hydrateDevices = useTelemetryStore((s) => s.hydrateDevices);
  const setHydrateError = useTelemetryStore((s) => s.setHydrateError);
  const ingestLiveTelemetry = useTelemetryStore((s) => s.ingestLiveTelemetry);
  const selectDevice = useTelemetryStore((s) => s.selectDevice);
  const setDeviceHistory = useTelemetryStore((s) => s.setDeviceHistory);
  const setHistoryLoading = useTelemetryStore((s) => s.setHistoryLoading);
  const setConnectionStatus = useTelemetryStore((s) => s.setConnectionStatus);
  const selectedDeviceId = useTelemetryStore((s) => s.selectedDeviceId);

  const retryTimerRef = useRef<number | null>(null);
  const retryAttemptRef = useRef(0);

  const loadHistory = useCallback(
    async (deviceId: string) => {
      setHistoryLoading(deviceId, true);
      try {
        const points = await fetchDeviceHistory(deviceId, '1h');
        setDeviceHistory(deviceId, points);
      } catch {
        setHistoryLoading(deviceId, false);
      }
    },
    [setDeviceHistory, setHistoryLoading]
  );

  const handleSelectDevice = useCallback(
    (deviceId: string) => {
      selectDevice(deviceId);
      void loadHistory(deviceId);
    },
    [loadHistory, selectDevice]
  );

  const syncSnapshot = useCallback(
    async (signal?: AbortSignal) => {
      try {
        const devices = await fetchDevices(signal);
        hydrateDevices(devices);
        retryAttemptRef.current = 0;
        if (retryTimerRef.current !== null) {
          window.clearTimeout(retryTimerRef.current);
          retryTimerRef.current = null;
        }
      } catch (err) {
        if (signal?.aborted) return;
        const message =
          err instanceof Error ? err.message : 'Unable to reach telemetry backend';
        setHydrateError(message);

        // Retry with exponential backoff while services may be cold-starting
        if (retryTimerRef.current === null) {
          const delayMs = Math.min(15000, 2000 * Math.pow(2, retryAttemptRef.current));
          retryAttemptRef.current += 1;
          retryTimerRef.current = window.setTimeout(() => {
            retryTimerRef.current = null;
            void syncSnapshot(signal);
          }, delayMs);
        }
      }
    },
    [hydrateDevices, setHydrateError]
  );

  useEffect(() => {
    const abortCtrl = new AbortController();

    // Wake optional remote simulator service in parallel when configured
    const simHealthUrl = resolveSimulatorHealthUrl();
    if (simHealthUrl) {
      void fetch(simHealthUrl, { mode: 'no-cors', signal: abortCtrl.signal }).catch(() => {});
    }

    void syncSnapshot(abortCtrl.signal);

    const wsClient = new TelemetryWSClient({
      onStatusChange: setConnectionStatus,
      onTelemetry: ingestLiveTelemetry,
      onOpen: (isReconnect) => {
        void syncSnapshot(abortCtrl.signal);
        if (isReconnect) {
          const activeId = useTelemetryStore.getState().selectedDeviceId;
          if (activeId) {
            void loadHistory(activeId);
          }
        }
      },
    });
    wsClient.start();

    return () => {
      abortCtrl.abort();
      if (retryTimerRef.current !== null) {
        window.clearTimeout(retryTimerRef.current);
        retryTimerRef.current = null;
      }
      wsClient.stop();
    };
  }, [ingestLiveTelemetry, loadHistory, setConnectionStatus, syncSnapshot]);

  const handleManualRetry = useCallback(() => {
    if (retryTimerRef.current !== null) {
      window.clearTimeout(retryTimerRef.current);
      retryTimerRef.current = null;
    }
    retryAttemptRef.current = 0;
    setHydrateError(null);
    void syncSnapshot();
  }, [setHydrateError, syncSnapshot]);

  return (
    <div className="flex h-screen w-screen flex-col overflow-hidden bg-slate-950 text-slate-100">
      <StatusBar onSelectDevice={handleSelectDevice} />
      <main className="relative flex flex-1 overflow-hidden">
        <div className="relative flex-1">
          <LiveMap onSelectDevice={handleSelectDevice} onRetrySync={handleManualRetry} />
        </div>
        {selectedDeviceId && (
          <div className="absolute inset-y-0 right-0 z-[500] flex max-w-full sm:static">
            <DeviceDrawer onClose={() => selectDevice(null)} />
          </div>
        )}
      </main>
    </div>
  );
}

export default App;
