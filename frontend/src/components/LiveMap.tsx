import React, { useEffect, useRef } from 'react';
import L from 'leaflet';
import { LocateFixed, Droplets, Thermometer } from 'lucide-react';
import { MapContainer, Marker, TileLayer, Tooltip, useMap } from 'react-leaflet';
import { resolveMapTileUrl } from '../config/mapConfig';
import { useTelemetryStore } from '../store/telemetryStore';

// Pre-built static DivIcons ensure Leaflet never destroys/recreates marker DOM nodes on telemetry ticks.
const DEFAULT_PIN_ICON = L.divIcon({
  className: 'sensor-pin-icon',
  html: `<div style="width:18px;height:18px;border-radius:9999px;background:#06b6d4;border:3px solid #0f172a;box-shadow:0 0 0 3px rgba(6,182,212,0.35);"></div>`,
  iconSize: [18, 18],
  iconAnchor: [9, 9],
});

const SELECTED_PIN_ICON = L.divIcon({
  className: 'sensor-pin-icon',
  html: `<div style="width:22px;height:22px;border-radius:9999px;background:#f59e0b;border:3px solid #0f172a;box-shadow:0 0 0 5px rgba(245,158,11,0.4);"></div>`,
  iconSize: [22, 22],
  iconAnchor: [11, 11],
});

interface DeviceMarkerProps {
  deviceId: string;
  onSelect: (deviceId: string) => void;
}

const DeviceMarker = React.memo(function DeviceMarker({
  deviceId,
  onSelect,
}: DeviceMarkerProps) {
  const device = useTelemetryStore((s) => s.devicesById[deviceId]);
  const isSelected = useTelemetryStore((s) => s.selectedDeviceId === deviceId);

  if (!device) return null;

  return (
    <Marker
      position={[device.location.latitude, device.location.longitude]}
      icon={isSelected ? SELECTED_PIN_ICON : DEFAULT_PIN_ICON}
      eventHandlers={{
        click: () => onSelect(deviceId),
      }}
    >
      <Tooltip
        permanent
        direction="top"
        offset={[0, -14]}
        interactive
        className="telemetry-tooltip"
      >
        <button
          type="button"
          onClick={(e) => {
            e.stopPropagation();
            onSelect(deviceId);
          }}
          className={`flex flex-col gap-1 rounded-xl border px-3 py-2 text-left shadow-xl backdrop-blur-md transition ${
            isSelected
              ? 'border-amber-400/70 bg-slate-900/95 ring-2 ring-amber-400/30'
              : 'border-slate-700/80 bg-slate-900/90 hover:border-cyan-400/70'
          }`}
        >
          <div className="flex items-center justify-between gap-3">
            <span className="font-mono text-[11px] font-semibold text-cyan-300">
              {device.device_id}
            </span>
            <span className="h-1.5 w-1.5 rounded-full bg-emerald-400" />
          </div>
          <div className="flex items-center gap-3 text-xs font-medium text-slate-100">
            <span className="inline-flex items-center gap-1 text-orange-300">
              <Thermometer className="h-3.5 w-3.5" />
              {device.temperature_c.toFixed(1)}°C
            </span>
            <span className="inline-flex items-center gap-1 text-sky-300">
              <Droplets className="h-3.5 w-3.5" />
              {device.humidity_pct.toFixed(1)}%
            </span>
          </div>
        </button>
      </Tooltip>
    </Marker>
  );
});

function MapBoundsController({ fitTrigger }: { fitTrigger: number }) {
  const map = useMap();
  const deviceIds = useTelemetryStore((s) => s.deviceIds);
  const devicesById = useTelemetryStore((s) => s.devicesById);
  const hasFittedInitially = useRef(false);

  useEffect(() => {
    if (deviceIds.length === 0) return;
    if (hasFittedInitially.current && fitTrigger === 0) return;

    const coords = deviceIds
      .map((id) => devicesById[id])
      .filter(Boolean)
      .map((d) => [d.location.latitude, d.location.longitude] as [number, number]);

    if (coords.length === 0) return;

    if (coords.length === 1) {
      map.setView(coords[0], 13, { animate: true });
    } else {
      map.fitBounds(L.latLngBounds(coords), { padding: [70, 70], maxZoom: 14 });
    }
    hasFittedInitially.current = true;
  }, [deviceIds, devicesById, fitTrigger, map]);

  return null;
}

interface LiveMapProps {
  onSelectDevice: (deviceId: string) => void;
  onRetrySync?: () => void;
}

export function LiveMap({ onSelectDevice, onRetrySync }: LiveMapProps) {
  const deviceIds = useTelemetryStore((s) => s.deviceIds);
  const hydrateError = useTelemetryStore((s) => s.hydrateError);
  const connectionStatus = useTelemetryStore((s) => s.connectionStatus);
  const [fitTrigger, setFitTrigger] = React.useState(0);
  const tileUrl = React.useMemo(() => resolveMapTileUrl(), []);

  return (
    <div className="relative h-full w-full">
      <MapContainer
        center={[12.9716, 77.5946]}
        zoom={12}
        className="h-full w-full bg-slate-950"
        zoomControl={true}
      >
        <TileLayer
          attribution='&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> &copy; <a href="https://carto.com/">CARTO</a>'
          url={tileUrl}
        />
        <MapBoundsController fitTrigger={fitTrigger} />
        {deviceIds.map((id) => (
          <DeviceMarker key={id} deviceId={id} onSelect={onSelectDevice} />
        ))}
      </MapContainer>

      {deviceIds.length > 0 && (
        <button
          type="button"
          onClick={() => setFitTrigger((c) => c + 1)}
          title="Fit all sensors in view"
          className="absolute bottom-6 left-4 z-[400] inline-flex items-center gap-2 rounded-lg border border-slate-700 bg-slate-900/90 px-3 py-2 text-xs font-medium text-slate-200 shadow-lg backdrop-blur hover:border-cyan-500/60 hover:text-white"
        >
          <LocateFixed className="h-4 w-4 text-cyan-400" />
          Fit Fleet
        </button>
      )}

      {deviceIds.length === 0 && (
        <div className="pointer-events-none absolute inset-0 z-[400] flex items-center justify-center px-4">
          <div className="pointer-events-auto max-w-md rounded-xl border border-slate-800 bg-slate-900/95 px-6 py-4 text-center shadow-2xl backdrop-blur">
            <p className="text-sm font-medium text-slate-200">
              {hydrateError
                ? 'Waking telemetry backend & retrying...'
                : connectionStatus === 'connected'
                  ? 'Connected — waiting for sensor telemetry...'
                  : 'Waking telemetry service & loading sensors...'}
            </p>
            <p className="mt-1 text-xs text-slate-400">
              {hydrateError
                ? `Last response: ${hydrateError}. Free cloud instances may take 20–40s to wake.`
                : 'Markers appear automatically once sensors publish or snapshot sync completes.'}
            </p>
            {hydrateError && onRetrySync && (
              <button
                type="button"
                onClick={onRetrySync}
                className="mt-3 rounded-lg border border-cyan-500/40 bg-cyan-500/15 px-3 py-1.5 text-xs font-medium text-cyan-300 transition hover:bg-cyan-500/25"
              >
                Retry Now
              </button>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
