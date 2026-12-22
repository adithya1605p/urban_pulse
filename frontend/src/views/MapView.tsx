import { useState } from 'react';
import { Pause, Play, RotateCcw, SkipForward } from 'lucide-react';
import { formatMetricValue, getAqiBand, METRIC_META } from '../data/observatoryData';
import { MetricKey, Station } from '../types';
import { AqiBandBadge, AqiLegend } from '../components/AqiLegend';
import { HyderabadMap } from '../components/HyderabadMap';

interface MapViewProps {
  stations: Station[];
  selectedStationId: string;
  onSelectStation: (stationId: string) => void;
  metric: MetricKey;
  onChangeMetric: (m: MetricKey) => void;
  isDark: boolean;
  onToggleCompare: (stationId: string) => void;
  compareIds: string[];
  demoAlertId: string;
  simulating: boolean;
  onToggleSimulate: () => void;
  onStepSimulate: () => void;
  onResetSimulate: () => void;
  istTime: string;
}

export function MapView({
  stations,
  selectedStationId,
  onSelectStation,
  metric,
  onChangeMetric,
  isDark,
  onToggleCompare,
  compareIds,
  demoAlertId,
  simulating,
  onToggleSimulate,
  onStepSimulate,
  onResetSimulate,
  istTime,
}: MapViewProps) {
  const [layerMode, setLayerMode] = useState<'stations' | 'intensity'>('intensity');
  const [statusFilter, setStatusFilter] = useState<'ALL' | 'Active' | 'Stale' | 'Offline'>('ALL');
  const [showDemo, setShowDemo] = useState(true);

  const visibleStations =
    statusFilter === 'ALL' ? stations : stations.filter((s) => s.status === statusFilter);
  const selected = stations.find((s) => s.id === selectedStationId) || stations[0];

  return (
    <main className="max-w-[1440px] mx-auto px-4 lg:px-6 py-4 lg:py-5 flex flex-col gap-4">
      <section className="bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-2xl p-4 shadow-sm flex flex-col gap-3">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1 className="font-headline text-[17px] font-semibold text-light-on-surface dark:text-dark-on-surface">
              Hyderabad Station Network Map
            </h1>
            <p className="text-[11.5px] text-light-on-surface-muted dark:text-dark-on-surface-muted">
              Satellite imagery · Exact WGS84 coordinates · Simulated live index updates ({istTime})
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {/* Simulation Controls */}
            <div className="inline-flex items-center p-0.5 rounded-lg bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border">
              <button
                type="button"
                onClick={onToggleSimulate}
                className={`inline-flex items-center gap-1 px-2.5 py-1 rounded-md text-[11px] font-medium cursor-pointer ${
                  simulating
                    ? 'bg-light-surface dark:bg-dark-surface text-light-primary dark:text-dark-primary shadow-sm'
                    : 'text-light-on-surface-muted dark:text-dark-on-surface-muted'
                }`}
              >
                {simulating ? <Pause className="w-3 h-3" /> : <Play className="w-3 h-3" />}
                <span>{simulating ? 'Pause Sim' : 'Simulate'}</span>
              </button>
              <button
                type="button"
                onClick={onStepSimulate}
                aria-label="Step simulation"
                className="p-1 rounded-md text-light-on-surface-muted dark:text-dark-on-surface-muted hover:text-light-on-surface dark:hover:text-dark-on-surface cursor-pointer"
              >
                <SkipForward className="w-3 h-3" />
              </button>
              <button
                type="button"
                onClick={onResetSimulate}
                aria-label="Reset simulation"
                className="p-1 rounded-md text-light-on-surface-muted dark:text-dark-on-surface-muted hover:text-light-on-surface dark:hover:text-dark-on-surface cursor-pointer"
              >
                <RotateCcw className="w-3 h-3" />
              </button>
            </div>

            <div className="inline-flex items-center p-0.5 rounded-lg bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border">
              {(['ALL', 'Active', 'Stale', 'Offline'] as const).map((s) => (
                <button
                  key={s}
                  type="button"
                  onClick={() => setStatusFilter(s)}
                  className={`px-2.5 py-1 rounded-md text-[11px] font-medium cursor-pointer ${
                    statusFilter === s
                      ? 'bg-light-surface dark:bg-dark-surface text-light-primary dark:text-dark-primary shadow-sm'
                      : 'text-light-on-surface-muted dark:text-dark-on-surface-muted'
                  }`}
                >
                  {s === 'ALL' ? 'All (14)' : s}
                </button>
              ))}
            </div>

            <div className="inline-flex items-center p-0.5 rounded-lg bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border">
              <button
                type="button"
                onClick={() => setLayerMode('stations')}
                className={`px-2.5 py-1 rounded-md text-[11px] font-medium cursor-pointer ${
                  layerMode === 'stations'
                    ? 'bg-light-surface dark:bg-dark-surface text-light-primary dark:text-dark-primary shadow-sm'
                    : 'text-light-on-surface-muted dark:text-dark-on-surface-muted'
                }`}
              >
                Stations
              </button>
              <button
                type="button"
                onClick={() => setLayerMode('intensity')}
                className={`px-2.5 py-1 rounded-md text-[11px] font-medium cursor-pointer ${
                  layerMode === 'intensity'
                    ? 'bg-light-surface dark:bg-dark-surface text-light-primary dark:text-dark-primary shadow-sm'
                    : 'text-light-on-surface-muted dark:text-dark-on-surface-muted'
                }`}
              >
                Intensity
              </button>
            </div>

            <select
              aria-label="Map metric selector"
              value={metric}
              onChange={(e) => onChangeMetric(e.target.value as MetricKey)}
              className="px-2.5 py-1 rounded-lg bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border text-[11.5px] font-medium"
            >
              {Object.entries(METRIC_META).map(([key, meta]) => (
                <option key={key} value={key}>
                  {meta.label}
                </option>
              ))}
            </select>

            <label className="inline-flex items-center gap-1.5 text-[11px] font-medium text-light-demo dark:text-dark-demo cursor-pointer">
              <input
                type="checkbox"
                checked={showDemo}
                onChange={(e) => setShowDemo(e.target.checked)}
                className="rounded border-light-border text-light-demo focus:ring-light-demo"
              />
              DEMO
            </label>
          </div>
        </div>

        <HyderabadMap
          stations={visibleStations}
          selectedStationId={selected.id}
          onSelectStation={onSelectStation}
          metric={metric}
          layerMode={layerMode}
          showDemoMarker={showDemo}
          demoMarkerLabel={demoAlertId}
          isDark={isDark}
          simulating={simulating}
          heightClass="h-[510px]"
        />

        <div className="flex flex-wrap items-center justify-between gap-3 pt-1.5 border-t border-light-border dark:border-dark-border">
          <AqiLegend showDemoMarker={showDemo} />
          <div className="flex items-center gap-2.5 text-[12px]">
            <span className="font-semibold text-light-on-surface dark:text-dark-on-surface">
              {selected.name} · {formatMetricValue(selected, metric)}
            </span>
            <span className="font-mono text-[11px] text-light-on-surface-muted dark:text-dark-on-surface-muted tabular-nums">
              {selected.coordinates}
            </span>
            <AqiBandBadge
              aqi={selected.aqi}
              labelOverride={
                selected.status === 'Offline'
                  ? 'Missing'
                  : selected.status === 'Stale'
                    ? 'Stale'
                    : getAqiBand(selected.aqi)
              }
            />
            <button
              type="button"
              onClick={() => onToggleCompare(selected.id)}
              className="px-2.5 py-1 rounded-lg border border-light-border dark:border-dark-border text-[11px] font-medium hover:bg-light-muted dark:hover:bg-dark-muted cursor-pointer"
            >
              {compareIds.includes(selected.id) ? 'In Compare' : '+ Compare'}
            </button>
          </div>
        </div>
      </section>
    </main>
  );
}
