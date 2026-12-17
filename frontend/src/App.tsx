import { useCallback, useEffect } from 'react';
import { DeviceDrawer } from './components/DeviceDrawer';
import { LiveMap } from './components/LiveMap';
import { StatusBar } from './components/StatusBar';
import { fetchDeviceHistory, fetchDevices } from './services/api';
import { TelemetryWSClient } from './services/wsClient';
import { useTelemetryStore } from './store/telemetryStore';

export function App() {
  const hydrateDevices = useTelemetryStore((s) => s.hydrateDevices);
  const ingestLiveTelemetry = useTelemetryStore((s) => s.ingestLiveTelemetry);
  const selectDevice = useTelemetryStore((s) => s.selectDevice);
  const setDeviceHistory = useTelemetryStore((s) => s.setDeviceHistory);
  const setHistoryLoading = useTelemetryStore((s) => s.setHistoryLoading);
  const setConnectionStatus = useTelemetryStore((s) => s.setConnectionStatus);
  const selectedDeviceId = useTelemetryStore((s) => s.selectedDeviceId);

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

  useEffect(() => {
    const abortCtrl = new AbortController();

    const syncSnapshot = async () => {
      try {
        const devices = await fetchDevices(abortCtrl.signal);
        hydrateDevices(devices);
      } catch {
        // Initial fetch failure is retried automatically when WS reconnects
      }
    };

    void syncSnapshot();

    const wsClient = new TelemetryWSClient({
      onStatusChange: setConnectionStatus,
      onTelemetry: ingestLiveTelemetry,
      onReconnect: () => {
        void syncSnapshot();
        const activeId = useTelemetryStore.getState().selectedDeviceId;
        if (activeId) {
          void loadHistory(activeId);
        }
      },
    });
    wsClient.start();

    return () => {
      abortCtrl.abort();
      wsClient.stop();
    };
  }, [hydrateDevices, ingestLiveTelemetry, loadHistory, setConnectionStatus]);

  return (
    <div className="flex h-screen w-screen flex-col overflow-hidden bg-slate-950 text-slate-100">
      <StatusBar onSelectDevice={handleSelectDevice} />
      <main className="relative flex flex-1 overflow-hidden">
        <div className="relative flex-1">
          <LiveMap onSelectDevice={handleSelectDevice} />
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
