import { Activity, Radio, Wifi, WifiOff } from 'lucide-react';
import { useTelemetryStore } from '../store/telemetryStore';

interface StatusBarProps {
  onSelectDevice: (deviceId: string) => void;
}

export function StatusBar({ onSelectDevice }: StatusBarProps) {
  const connectionStatus = useTelemetryStore((s) => s.connectionStatus);
  const deviceIds = useTelemetryStore((s) => s.deviceIds);
  const selectedDeviceId = useTelemetryStore((s) => s.selectedDeviceId);
  const lastMessageAt = useTelemetryStore((s) => s.lastMessageAt);

  const statusMeta = {
    connected: {
      label: 'Live Stream Connected',
      dot: 'bg-emerald-400 animate-pulse',
      badge: 'border-emerald-500/30 bg-emerald-500/10 text-emerald-300',
      Icon: Wifi,
    },
    connecting: {
      label: 'Connecting...',
      dot: 'bg-amber-400 animate-pulse',
      badge: 'border-amber-500/30 bg-amber-500/10 text-amber-300',
      Icon: Radio,
    },
    reconnecting: {
      label: 'Reconnecting...',
      dot: 'bg-amber-400 animate-ping',
      badge: 'border-amber-500/30 bg-amber-500/10 text-amber-300',
      Icon: Radio,
    },
    disconnected: {
      label: 'Disconnected',
      dot: 'bg-rose-500',
      badge: 'border-rose-500/30 bg-rose-500/10 text-rose-300',
      Icon: WifiOff,
    },
  }[connectionStatus];

  const StatusIcon = statusMeta.Icon;

  return (
    <header className="z-20 flex flex-wrap items-center justify-between gap-3 border-b border-slate-800 bg-slate-900/95 px-4 py-3 backdrop-blur">
      <div className="flex items-center gap-3">
        <div className="flex h-9 w-9 items-center justify-center rounded-lg bg-cyan-500/15 text-cyan-400 ring-1 ring-cyan-500/30">
          <Activity className="h-5 w-5" />
        </div>
        <div>
          <h1 className="text-sm font-semibold tracking-tight text-slate-100 sm:text-base">
            IoT Environmental Telemetry Monitor
          </h1>
          <p className="text-xs text-slate-400">
            {deviceIds.length} active {deviceIds.length === 1 ? 'sensor' : 'sensors'}
            {lastMessageAt
              ? ` · Last packet ${new Date(lastMessageAt).toLocaleTimeString()}`
              : ' · Waiting for telemetry...'}
          </p>
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        {deviceIds.length > 0 && (
          <nav aria-label="Sensor quick selector" className="hidden items-center gap-1.5 md:flex">
            {deviceIds.map((id) => {
              const active = id === selectedDeviceId;
              return (
                <button
                  key={id}
                  type="button"
                  onClick={() => onSelectDevice(id)}
                  className={`rounded-md px-2.5 py-1 font-mono text-xs transition ${
                    active
                      ? 'bg-cyan-500 text-slate-950 font-semibold shadow-sm'
                      : 'bg-slate-800 text-slate-300 hover:bg-slate-700 hover:text-white'
                  }`}
                >
                  {id}
                </button>
              );
            })}
          </nav>
        )}

        <div
          className={`inline-flex items-center gap-2 rounded-full border px-3 py-1 text-xs font-medium ${statusMeta.badge}`}
        >
          <span className={`h-2 w-2 rounded-full ${statusMeta.dot}`} />
          <StatusIcon className="h-3.5 w-3.5" />
          <span>{statusMeta.label}</span>
        </div>
      </div>
    </header>
  );
}
