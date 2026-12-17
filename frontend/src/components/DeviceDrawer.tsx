import { useEffect, useMemo } from 'react';
import { Clock, Droplets, MapPin, Thermometer, X } from 'lucide-react';
import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import { useTelemetryStore } from '../store/telemetryStore';

interface DeviceDrawerProps {
  onClose: () => void;
}

export function DeviceDrawer({ onClose }: DeviceDrawerProps) {
  const selectedDeviceId = useTelemetryStore((s) => s.selectedDeviceId);
  const device = useTelemetryStore((s) =>
    s.selectedDeviceId ? s.devicesById[s.selectedDeviceId] : undefined
  );
  const history = useTelemetryStore((s) =>
    s.selectedDeviceId ? s.historyByDevice[s.selectedDeviceId] : undefined
  );
  const isLoading = useTelemetryStore((s) =>
    s.selectedDeviceId ? Boolean(s.historyLoading[s.selectedDeviceId]) : false
  );

  useEffect(() => {
    if (!selectedDeviceId) return;
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        onClose();
      }
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [selectedDeviceId, onClose]);

  const chartData = useMemo(() => {
    if (!history) return [];
    return history.map((pt) => ({
      timeLabel: new Date(pt.timestamp).toLocaleTimeString([], {
        hour: '2-digit',
        minute: '2-digit',
        second: '2-digit',
      }),
      timestamp: pt.timestamp,
      temperature_c: pt.temperature_c,
      humidity_pct: pt.humidity_pct,
    }));
  }, [history]);

  const stats = useMemo(() => {
    if (!history || history.length === 0) {
      return null;
    }
    let min = Infinity;
    let max = -Infinity;
    let sum = 0;
    for (const pt of history) {
      if (pt.temperature_c < min) min = pt.temperature_c;
      if (pt.temperature_c > max) max = pt.temperature_c;
      sum += pt.temperature_c;
    }
    return {
      min: min.toFixed(1),
      max: max.toFixed(1),
      avg: (sum / history.length).toFixed(1),
    };
  }, [history]);

  if (!selectedDeviceId || !device) {
    return null;
  }

  return (
    <aside
      aria-label={`Telemetry details for ${device.device_id}`}
      className="z-[500] flex h-full w-full flex-col border-l border-slate-800 bg-slate-900/95 shadow-2xl backdrop-blur-md sm:w-[440px] lg:w-[480px]"
    >
      <div className="flex items-start justify-between border-b border-slate-800 px-5 py-4">
        <div>
          <div className="flex items-center gap-2">
            <span className="h-2.5 w-2.5 rounded-full bg-emerald-400" />
            <h2 className="font-mono text-lg font-semibold text-white">
              {device.device_id}
            </h2>
          </div>
          <p className="mt-1 flex items-center gap-1.5 text-xs text-slate-400">
            <MapPin className="h-3.5 w-3.5 text-cyan-400" />
            {device.location.latitude.toFixed(4)}, {device.location.longitude.toFixed(4)}
          </p>
        </div>

        <button
          type="button"
          onClick={onClose}
          aria-label="Close device telemetry drawer"
          className="rounded-lg p-1.5 text-slate-400 transition hover:bg-slate-800 hover:text-white"
        >
          <X className="h-5 w-5" />
        </button>
      </div>

      <div className="flex-1 space-y-5 overflow-y-auto p-5">
        <div className="grid grid-cols-2 gap-3">
          <div className="rounded-xl border border-slate-800 bg-slate-950/60 p-3.5">
            <div className="flex items-center gap-1.5 text-xs text-slate-400">
              <Thermometer className="h-3.5 w-3.5 text-orange-400" />
              Current Temp
            </div>
            <div className="mt-1 font-mono text-2xl font-bold text-orange-300">
              {device.temperature_c.toFixed(1)} °C
            </div>
          </div>

          <div className="rounded-xl border border-slate-800 bg-slate-950/60 p-3.5">
            <div className="flex items-center gap-1.5 text-xs text-slate-400">
              <Droplets className="h-3.5 w-3.5 text-sky-400" />
              Relative Humidity
            </div>
            <div className="mt-1 font-mono text-2xl font-bold text-sky-300">
              {device.humidity_pct.toFixed(1)} %
            </div>
          </div>
        </div>

        {stats && (
          <div className="grid grid-cols-3 gap-2.5 text-center">
            <div className="rounded-lg border border-slate-800/80 bg-slate-950/40 px-3 py-2">
              <div className="text-[11px] uppercase tracking-wider text-slate-400">1h Min</div>
              <div className="mt-0.5 font-mono text-sm font-semibold text-slate-200">
                {stats.min}°C
              </div>
            </div>
            <div className="rounded-lg border border-slate-800/80 bg-slate-950/40 px-3 py-2">
              <div className="text-[11px] uppercase tracking-wider text-slate-400">1h Avg</div>
              <div className="mt-0.5 font-mono text-sm font-semibold text-cyan-300">
                {stats.avg}°C
              </div>
            </div>
            <div className="rounded-lg border border-slate-800/80 bg-slate-950/40 px-3 py-2">
              <div className="text-[11px] uppercase tracking-wider text-slate-400">1h Max</div>
              <div className="mt-0.5 font-mono text-sm font-semibold text-slate-200">
                {stats.max}°C
              </div>
            </div>
          </div>
        )}

        <div className="rounded-xl border border-slate-800 bg-slate-950/60 p-4">
          <div className="mb-3 flex items-center justify-between">
            <h3 className="text-sm font-medium text-slate-200">
              Temperature — Last 1 Hour
            </h3>
            <span className="font-mono text-xs text-slate-400">
              {chartData.length} pts
            </span>
          </div>

          {isLoading ? (
            <div className="flex h-64 items-center justify-center text-xs text-slate-400">
              Loading 1-hour history...
            </div>
          ) : chartData.length === 0 ? (
            <div className="flex h-64 items-center justify-center text-xs text-slate-400">
              No historical telemetry points recorded yet.
            </div>
          ) : (
            <div className="h-64 w-full">
              <ResponsiveContainer width="100%" height="100%">
                <AreaChart
                  data={chartData}
                  margin={{ top: 8, right: 8, left: -16, bottom: 0 }}
                >
                  <defs>
                    <linearGradient id="tempGradient" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="5%" stopColor="#f97316" stopOpacity={0.35} />
                      <stop offset="95%" stopColor="#f97316" stopOpacity={0.02} />
                    </linearGradient>
                  </defs>
                  <CartesianGrid strokeDasharray="3 3" stroke="#1e293b" />
                  <XAxis
                    dataKey="timeLabel"
                    tick={{ fill: '#94a3b8', fontSize: 10 }}
                    minTickGap={32}
                    stroke="#334155"
                  />
                  <YAxis
                    domain={['auto', 'auto']}
                    tick={{ fill: '#94a3b8', fontSize: 11 }}
                    stroke="#334155"
                    unit="°"
                  />
                  <Tooltip
                    contentStyle={{
                      backgroundColor: '#0f172a',
                      borderColor: '#334155',
                      borderRadius: '0.5rem',
                      fontSize: '12px',
                      color: '#f1f5f9',
                    }}
                    formatter={(value: number) => [`${value.toFixed(1)} °C`, 'Temperature']}
                    labelFormatter={(_label, payload) => {
                      const raw = payload?.[0]?.payload as { timestamp?: string } | undefined;
                      return raw?.timestamp
                        ? new Date(raw.timestamp).toLocaleString()
                        : '';
                    }}
                  />
                  <Area
                    type="monotone"
                    dataKey="temperature_c"
                    stroke="#f97316"
                    strokeWidth={2}
                    fillOpacity={1}
                    fill="url(#tempGradient)"
                    isAnimationActive={false}
                  />
                </AreaChart>
              </ResponsiveContainer>
            </div>
          )}
        </div>

        <div className="flex items-center gap-2 text-xs text-slate-400">
          <Clock className="h-3.5 w-3.5" />
          <span>
            Last updated: {new Date(device.last_seen_at).toLocaleString()}
          </span>
        </div>
      </div>
    </aside>
  );
}
