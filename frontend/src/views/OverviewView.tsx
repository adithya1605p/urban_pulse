import { useMemo, useState } from 'react';
import {
  Building2,
  Megaphone,
  Pause,
  Play,
  Radio,
  RotateCcw,
  Search,
  SkipForward,
  SlidersHorizontal,
  Wind,
  X,
} from 'lucide-react';
import {
  formatMetricValue,
  getAqiBand,
  METRIC_META,
} from '../data/observatoryData';
import { MetricKey, RouteKey, Station, TimeWindow } from '../types';
import { AqiBandBadge, AqiLegend } from '../components/AqiLegend';
import { HyderabadMap } from '../components/HyderabadMap';
import { TrendChart } from '../components/TrendChart';

interface OverviewViewProps {
  stations: Station[];
  selectedStationId: string;
  onSelectStation: (stationId: string) => void;
  timeWindow: TimeWindow;
  onChangeTimeWindow: (w: TimeWindow) => void;
  metric: MetricKey;
  onChangeMetric: (m: MetricKey) => void;
  compareIds: string[];
  onToggleCompare: (stationId: string) => void;
  onNavigate: (route: RouteKey) => void;
  isDark: boolean;
  demoAlertId: string;
  simulating: boolean;
  onToggleSimulate: () => void;
  onStepSimulate: () => void;
  onResetSimulate: () => void;
  istTime: string;
}

const TIME_WINDOWS: TimeWindow[] = ['1h', '6h', '24h', '7d'];

export function OverviewView({
  stations,
  selectedStationId,
  onSelectStation,
  timeWindow,
  onChangeTimeWindow,
  metric,
  onChangeMetric,
  compareIds,
  onToggleCompare,
  onNavigate,
  isDark,
  demoAlertId,
  simulating,
  onToggleSimulate,
  onStepSimulate,
  onResetSimulate,
  istTime,
}: OverviewViewProps) {
  const [layerMode, setLayerMode] = useState<'stations' | 'intensity'>('stations');
  const [searchQuery, setSearchQuery] = useState('');
  const [mobileFilterOpen, setMobileFilterOpen] = useState(false);
  const [detailModalOpen, setDetailModalOpen] = useState(false);

  const selectedStation = useMemo(
    () => stations.find((s) => s.id === selectedStationId) || stations[0],
    [stations, selectedStationId]
  );

  const filteredStations = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    if (!q) return stations;
    return stations.filter(
      (s) =>
        s.name.toLowerCase().includes(q) ||
        s.ward.toLowerCase().includes(q) ||
        s.code.toLowerCase().includes(q) ||
        s.status.toLowerCase().includes(q)
    );
  }, [stations, searchQuery]);

  const reportingCount = stations.filter((s) => s.status !== 'Offline').length;
  const offlineCount = stations.length - reportingCount;
  const validCount = stations.filter((s) => s.status === 'Active').length;
  const staleCount = stations.filter((s) => s.status === 'Stale').length;
  const advisoryCount = stations.filter((s) => s.hasAdvisory).length;
  const isInCompare = compareIds.includes(selectedStation.id);

  const getQualityBadgeLabel = (station: Station) => {
    if (station.status === 'Offline' || station.aqi === null) return 'Missing';
    if (station.status === 'Stale') return 'Stale';
    return getAqiBand(station.aqi);
  };

  return (
    <main className="max-w-[1440px] mx-auto px-4 lg:px-6 py-3.5 lg:py-5 flex flex-col gap-4 lg:gap-5">
      {/* Desktop Context Bar */}
      <section
        aria-label="Regional context controls"
        className="hidden sm:flex bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-2xl px-4 py-2.5 flex-wrap items-center justify-between gap-2.5 shadow-sm"
      >
        <div className="flex flex-wrap items-center gap-2.5">
          <h1 className="font-headline text-[17px] font-semibold tracking-[-0.015em] text-light-on-surface dark:text-dark-on-surface">
            Hyderabad Region
          </h1>
          <span
            role="status"
            className="inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full bg-aqi-good text-on-aqi-good text-[11px] font-medium whitespace-nowrap"
          >
            <Radio className="w-3 h-3" aria-hidden="true" />
            <span>{simulating ? 'Simulated Live' : 'Paused'}</span>
          </span>
          <span className="text-[11.5px] font-mono text-light-on-surface-muted dark:text-dark-on-surface-muted tabular-nums">
            {istTime}
          </span>
          <span className="px-1.5 py-0.5 rounded bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border text-[10.5px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted">
            Fixture
          </span>
        </div>

        <div className="flex flex-wrap items-center gap-2.5">
          {/* Compact Simulation Controls */}
          <div
            role="group"
            aria-label="Live map simulation controls"
            className="inline-flex items-center p-0.5 rounded-lg bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border"
          >
            <button
              type="button"
              onClick={onToggleSimulate}
              className={`inline-flex items-center gap-1 px-2.5 py-1 rounded-md text-[11px] font-medium cursor-pointer transition-colors ${
                simulating
                  ? 'bg-light-surface dark:bg-dark-surface text-light-primary dark:text-dark-primary shadow-sm'
                  : 'text-light-on-surface-muted dark:text-dark-on-surface-muted hover:text-light-on-surface dark:hover:text-dark-on-surface'
              }`}
            >
              {simulating ? <Pause className="w-3 h-3" /> : <Play className="w-3 h-3" />}
              <span>{simulating ? 'Pause' : 'Simulate'}</span>
            </button>
            <button
              type="button"
              onClick={onStepSimulate}
              title="Advance simulation by 1 tick"
              aria-label="Step simulation"
              className="p-1 rounded-md text-light-on-surface-muted dark:text-dark-on-surface-muted hover:text-light-on-surface dark:hover:text-dark-on-surface cursor-pointer"
            >
              <SkipForward className="w-3 h-3" />
            </button>
            <button
              type="button"
              onClick={onResetSimulate}
              title="Reset values to baseline"
              aria-label="Reset simulation"
              className="p-1 rounded-md text-light-on-surface-muted dark:text-dark-on-surface-muted hover:text-light-on-surface dark:hover:text-dark-on-surface cursor-pointer"
            >
              <RotateCcw className="w-3 h-3" />
            </button>
          </div>

          <div
            role="group"
            aria-label="Time window"
            className="inline-flex items-center p-0.5 rounded-lg bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border"
          >
            {TIME_WINDOWS.map((w) => {
              const active = timeWindow === w;
              return (
                <button
                  key={w}
                  type="button"
                  aria-pressed={active}
                  onClick={() => onChangeTimeWindow(w)}
                  className={`px-2.5 py-1 rounded-md text-[11px] font-medium tabular-nums transition-colors duration-150 cursor-pointer ${
                    active
                      ? 'bg-light-surface dark:bg-dark-surface text-light-primary dark:text-dark-primary shadow-sm'
                      : 'text-light-on-surface-muted dark:text-dark-on-surface-muted hover:text-light-on-surface dark:hover:text-dark-on-surface'
                  }`}
                >
                  {w}
                </button>
              );
            })}
          </div>

          <label className="inline-flex items-center gap-1.5">
            <span className="text-[11px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted">
              Metric
            </span>
            <select
              aria-label="Select environmental metric"
              value={metric}
              onChange={(e) => onChangeMetric(e.target.value as MetricKey)}
              className="px-2.5 py-1 rounded-lg bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border text-light-on-surface dark:text-dark-on-surface text-[11.5px] font-medium cursor-pointer"
            >
              {Object.entries(METRIC_META).map(([key, meta]) => (
                <option key={key} value={key}>
                  {meta.label}
                </option>
              ))}
            </select>
          </label>
        </div>
      </section>

      {/* Mobile Context Header */}
      <section className="sm:hidden flex flex-col gap-1">
        <div className="flex items-center justify-between gap-2">
          <h1 className="font-headline text-[17px] font-semibold text-light-on-surface dark:text-dark-on-surface">
            Hyderabad Region
          </h1>
          <button
            type="button"
            onClick={onToggleSimulate}
            className="inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full bg-aqi-good text-on-aqi-good text-[11px] font-medium whitespace-nowrap"
          >
            {simulating ? <Pause className="w-3 h-3" /> : <Play className="w-3 h-3" />}
            <span>{simulating ? 'Live Sim' : 'Paused'}</span>
          </button>
        </div>
        <p className="text-[11.5px] text-light-on-surface-muted dark:text-dark-on-surface-muted tabular-nums font-mono">
          {istTime} · {timeWindow} · {METRIC_META[metric].label}
        </p>
      </section>

      {/* 4 Multi-Color KPI Bento Tiles */}
      <section
        aria-label="Regional summary metrics"
        className="grid grid-cols-2 lg:grid-cols-4 gap-3 items-stretch"
      >
        <article className="relative overflow-hidden h-full bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-xl p-3 lg:p-4 shadow-sm flex flex-col justify-between">
          <div className="absolute inset-x-0 top-0 h-0.5 bg-light-primary dark:bg-dark-primary" aria-hidden="true" />
          <div className="flex items-center justify-between gap-2 pt-0.5 mb-1.5">
            <span className="text-[11px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted">
              Reporting Stations
            </span>
            <span
              className="hidden sm:inline-flex items-center justify-center w-7 h-7 rounded-full bg-light-primary-tint text-light-on-primary-tint dark:bg-dark-primary-tint dark:text-dark-on-primary-tint shrink-0"
              aria-hidden="true"
            >
              <Radio className="w-3.5 h-3.5" />
            </span>
          </div>
          <div>
            <p className="font-headline text-[19px] lg:text-[22px] font-semibold tracking-[-0.02em] text-light-on-surface dark:text-dark-on-surface tabular-nums leading-tight">
              {reportingCount} / {stations.length}
            </p>
            <p className="hidden sm:block text-[11.5px] text-light-on-surface-muted dark:text-dark-on-surface-muted mt-0.5">
              {offlineCount} offline
            </p>
          </div>
        </article>

        <article className="relative overflow-hidden h-full bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-xl p-3 lg:p-4 shadow-sm flex flex-col justify-between">
          <div className="absolute inset-x-0 top-0 h-0.5 bg-light-amber dark:bg-dark-amber" aria-hidden="true" />
          <div className="flex items-center justify-between gap-2 pt-0.5 mb-1.5">
            <span className="text-[11px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted">
              Valid Indian AQI
            </span>
            <span
              className="hidden sm:inline-flex items-center justify-center w-7 h-7 rounded-full bg-light-amber-tint text-light-on-amber-tint dark:bg-dark-amber-tint dark:text-dark-on-amber-tint shrink-0"
              aria-hidden="true"
            >
              <Wind className="w-3.5 h-3.5" />
            </span>
          </div>
          <div>
            <p className="font-headline text-[19px] lg:text-[22px] font-semibold tracking-[-0.02em] text-light-on-surface dark:text-dark-on-surface tabular-nums leading-tight">
              {validCount} / {stations.length}
            </p>
            <p className="hidden sm:block text-[11.5px] text-light-on-surface-muted dark:text-dark-on-surface-muted mt-0.5">
              {staleCount} stale
            </p>
          </div>
        </article>

        <article className="relative overflow-hidden h-full bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-xl p-3 lg:p-4 shadow-sm flex flex-col justify-between">
          <div className="absolute inset-x-0 top-0 h-0.5 bg-light-blue dark:bg-dark-blue" aria-hidden="true" />
          <div className="flex items-center justify-between gap-2 pt-0.5 mb-1.5">
            <span className="text-[11px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted">
              Wards Monitored
            </span>
            <span
              className="hidden sm:inline-flex items-center justify-center w-7 h-7 rounded-full bg-light-blue-tint text-light-on-blue-tint dark:bg-dark-blue-tint dark:text-dark-on-blue-tint shrink-0"
              aria-hidden="true"
            >
              <Building2 className="w-3.5 h-3.5" />
            </span>
          </div>
          <div>
            <p className="font-headline text-[19px] lg:text-[22px] font-semibold tracking-[-0.02em] text-light-on-surface dark:text-dark-on-surface tabular-nums leading-tight">
              8 / 150
            </p>
            <p className="hidden sm:block text-[11.5px] text-light-on-surface-muted dark:text-dark-on-surface-muted mt-0.5">
              GHMC wards
            </p>
          </div>
        </article>

        <article className="relative overflow-hidden h-full bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-xl p-3 lg:p-4 shadow-sm flex flex-col justify-between">
          <div className="absolute inset-x-0 top-0 h-0.5 bg-light-coral dark:bg-dark-coral" aria-hidden="true" />
          <div className="flex items-center justify-between gap-2 pt-0.5 mb-1.5">
            <span className="text-[11px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted">
              <span className="sm:hidden">Active Advisories</span>
              <span className="hidden sm:inline">Active Public Advisories</span>
            </span>
            <span
              className="hidden sm:inline-flex items-center justify-center w-7 h-7 rounded-full bg-light-coral-tint text-light-on-coral-tint dark:bg-dark-coral-tint dark:text-dark-on-coral-tint shrink-0"
              aria-hidden="true"
            >
              <Megaphone className="w-3.5 h-3.5" />
            </span>
          </div>
          <div>
            <p className="font-headline text-[19px] lg:text-[22px] font-semibold tracking-[-0.02em] text-light-on-surface dark:text-dark-on-surface tabular-nums leading-tight">
              {advisoryCount}
            </p>
            <p className="hidden sm:block text-[11.5px] text-light-on-surface-muted dark:text-dark-on-surface-muted mt-0.5">
              Sanathnagar corridor
            </p>
          </div>
        </article>
      </section>

      {/* 8/4 Split Grid: Map + Selected Station Rail */}
      <section
        aria-label="Hyderabad station map and selected station details"
        className="grid grid-cols-1 lg:grid-cols-12 gap-4 items-stretch"
      >
        {/* Left (8 cols): Map */}
        <div className="lg:col-span-8 bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-2xl p-3.5 sm:p-4 shadow-sm flex flex-col justify-between gap-2.5">
          <div className="hidden sm:flex flex-wrap items-center justify-between gap-2.5">
            <div>
              <h2 className="font-headline text-[15px] font-semibold text-light-on-surface dark:text-dark-on-surface">
                Hyderabad Station Network
              </h2>
              <p className="text-[11.5px] text-light-on-surface-muted dark:text-dark-on-surface-muted">
                Satellite imagery · Exact WGS84 coordinates · Station intensity only
              </p>
            </div>
            <div
              role="group"
              aria-label="Map layer mode"
              className="inline-flex items-center p-0.5 rounded-lg bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border"
            >
              <button
                type="button"
                aria-pressed={layerMode === 'stations'}
                onClick={() => setLayerMode('stations')}
                className={`px-2.5 py-1 rounded-md text-[11px] font-medium transition-colors duration-150 cursor-pointer ${
                  layerMode === 'stations'
                    ? 'bg-light-surface dark:bg-dark-surface text-light-primary dark:text-dark-primary shadow-sm'
                    : 'text-light-on-surface-muted dark:text-dark-on-surface-muted'
                }`}
              >
                Stations
              </button>
              <button
                type="button"
                aria-pressed={layerMode === 'intensity'}
                onClick={() => setLayerMode('intensity')}
                className={`px-2.5 py-1 rounded-md text-[11px] font-medium transition-colors duration-150 cursor-pointer ${
                  layerMode === 'intensity'
                    ? 'bg-light-surface dark:bg-dark-surface text-light-primary dark:text-dark-primary shadow-sm'
                    : 'text-light-on-surface-muted dark:text-dark-on-surface-muted'
                }`}
              >
                Station Intensity
              </button>
            </div>
          </div>

          {/* Mobile Map */}
          <div className="sm:hidden relative">
            <button
              type="button"
              onClick={() => setMobileFilterOpen((v) => !v)}
              className="absolute top-2 right-2 z-10 inline-flex items-center gap-1 px-2.5 py-1 rounded-full bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border shadow-sm text-[11px] font-medium text-light-on-surface dark:text-dark-on-surface"
            >
              <SlidersHorizontal className="w-3 h-3" aria-hidden="true" />
              Filters
            </button>
            <HyderabadMap
              stations={stations}
              selectedStationId={selectedStation.id}
              onSelectStation={onSelectStation}
              metric={metric}
              layerMode={layerMode}
              isDark={isDark}
              mobile
              simulating={simulating}
              demoMarkerLabel={demoAlertId}
            />
            {mobileFilterOpen && (
              <div className="mt-2 p-3 rounded-xl bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border flex flex-col gap-2.5">
                <div className="flex items-center justify-between">
                  <span className="text-[11px] font-semibold">Map &amp; Metric Filters</span>
                  <button
                    type="button"
                    onClick={() => setMobileFilterOpen(false)}
                    className="p-0.5"
                    aria-label="Close filters"
                  >
                    <X className="w-3.5 h-3.5" />
                  </button>
                </div>
                <div className="grid grid-cols-4 gap-1">
                  {TIME_WINDOWS.map((w) => (
                    <button
                      key={w}
                      type="button"
                      onClick={() => onChangeTimeWindow(w)}
                      className={`py-1 rounded-md text-[11px] font-medium tabular-nums ${
                        timeWindow === w
                          ? 'bg-light-surface dark:bg-dark-surface text-light-primary dark:text-dark-primary shadow-sm'
                          : 'text-light-on-surface-muted dark:text-dark-on-surface-muted'
                      }`}
                    >
                      {w}
                    </button>
                  ))}
                </div>
                <select
                  aria-label="Mobile metric selector"
                  value={metric}
                  onChange={(e) => onChangeMetric(e.target.value as MetricKey)}
                  className="w-full px-2.5 py-1.5 rounded-lg bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border text-[12px] font-medium"
                >
                  {Object.entries(METRIC_META).map(([key, meta]) => (
                    <option key={key} value={key}>
                      {meta.label}
                    </option>
                  ))}
                </select>
                <div className="grid grid-cols-2 gap-1.5">
                  <button
                    type="button"
                    onClick={() => setLayerMode('stations')}
                    className={`py-1 rounded-md text-[11px] font-medium border ${
                      layerMode === 'stations'
                        ? 'bg-light-surface dark:bg-dark-surface border-light-primary dark:border-dark-primary text-light-primary dark:text-dark-primary'
                        : 'border-light-border dark:border-dark-border text-light-on-surface-muted dark:text-dark-on-surface-muted'
                    }`}
                  >
                    Stations
                  </button>
                  <button
                    type="button"
                    onClick={() => setLayerMode('intensity')}
                    className={`py-1 rounded-md text-[11px] font-medium border ${
                      layerMode === 'intensity'
                        ? 'bg-light-surface dark:bg-dark-surface border-light-primary dark:border-dark-primary text-light-primary dark:text-dark-primary'
                        : 'border-light-border dark:border-dark-border text-light-on-surface-muted dark:text-dark-on-surface-muted'
                    }`}
                  >
                    Intensity
                  </button>
                </div>
              </div>
            )}
          </div>

          {/* Desktop Map */}
          <div className="hidden sm:block">
            <HyderabadMap
              stations={stations}
              selectedStationId={selectedStation.id}
              onSelectStation={onSelectStation}
              metric={metric}
              layerMode={layerMode}
              isDark={isDark}
              simulating={simulating}
              demoMarkerLabel={demoAlertId}
              heightClass="h-[365px]"
            />
          </div>

          <div className="hidden sm:block">
            <AqiLegend showDemoMarker />
          </div>
          <div className="sm:hidden">
            <AqiLegend showDemoMarker={false} compact />
          </div>
        </div>

        {/* Right (4 cols): Selected Station Rail */}
        <aside
          aria-label="Selected station telemetry"
          className="lg:col-span-4 bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-2xl p-4 shadow-sm flex flex-col justify-between gap-3.5"
        >
          <div className="flex flex-col gap-3">
            <div className="flex items-start justify-between gap-2.5">
              <div className="min-w-0">
                <span className="text-[10.5px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted">
                  Selected Station
                </span>
                <h2 className="font-headline text-[16px] sm:text-[17px] font-semibold tracking-[-0.015em] text-light-on-surface dark:text-dark-on-surface mt-0.5 truncate">
                  {selectedStation.name}{' '}
                  <span className="font-mono text-[11px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted">
                    · {selectedStation.code}
                  </span>
                </h2>
                <p className="font-mono text-[10.5px] text-light-on-surface-muted dark:text-dark-on-surface-muted tabular-nums mt-0.5">
                  {selectedStation.coordinates}
                </p>
              </div>
              <AqiBandBadge
                aqi={selectedStation.aqi}
                labelOverride={getQualityBadgeLabel(selectedStation)}
              />
            </div>

            <div className="p-3.5 rounded-xl bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border flex items-baseline justify-between gap-2">
              <div className="min-w-0">
                <span className="font-headline text-[28px] sm:text-[32px] font-semibold tracking-[-0.03em] text-light-on-surface dark:text-dark-on-surface tabular-nums leading-none">
                  {selectedStation[metric] === null
                    ? '—'
                    : metric === 'temp'
                      ? selectedStation.temp?.toFixed(1)
                      : selectedStation[metric]}
                </span>
                <span className="font-headline text-[13px] font-semibold text-light-on-surface-muted dark:text-dark-on-surface-muted ml-1">
                  {selectedStation[metric] === null ? 'Unavailable' : METRIC_META[metric].unit}
                </span>
              </div>
              <span className="text-[10.5px] font-mono font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted tabular-nums whitespace-nowrap shrink-0">
                {selectedStation.status === 'Offline'
                  ? 'Offline'
                  : selectedStation.status === 'Stale'
                    ? 'Stale'
                    : 'Observed'}{' '}
                · {selectedStation.lastMeasuredIst}
              </span>
            </div>

            <div className="grid grid-cols-2 gap-2.5">
              <div className="relative overflow-hidden p-2.5 rounded-xl bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border">
                <div className="absolute inset-x-0 top-0 h-0.5 bg-light-amber dark:bg-dark-amber" aria-hidden="true" />
                <span className="text-[10.5px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted block pt-0.5">
                  PM2.5
                </span>
                <span className="font-headline text-[15px] font-semibold text-light-on-surface dark:text-dark-on-surface tabular-nums block mt-0.5">
                  {selectedStation.pm25 === null ? '— Unavailable' : `${selectedStation.pm25} µg/m³`}
                </span>
              </div>

              <div className="relative overflow-hidden p-2.5 rounded-xl bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border">
                <div className="absolute inset-x-0 top-0 h-0.5 bg-light-amber dark:bg-dark-amber" aria-hidden="true" />
                <span className="text-[10.5px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted block pt-0.5">
                  PM10
                </span>
                <span className="font-headline text-[15px] font-semibold text-light-on-surface dark:text-dark-on-surface tabular-nums block mt-0.5">
                  {selectedStation.pm10 === null ? '— Unavailable' : `${selectedStation.pm10} µg/m³`}
                </span>
              </div>

              <div className="relative overflow-hidden p-2.5 rounded-xl bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border">
                <div className="absolute inset-x-0 top-0 h-0.5 bg-light-blue dark:bg-dark-blue" aria-hidden="true" />
                <span className="text-[10.5px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted block pt-0.5">
                  Temp
                </span>
                <span className="font-headline text-[15px] font-semibold text-light-on-surface dark:text-dark-on-surface tabular-nums block mt-0.5">
                  {selectedStation.temp === null ? '— Unavailable' : `${selectedStation.temp.toFixed(1)} °C`}
                </span>
              </div>

              <div className="relative overflow-hidden p-2.5 rounded-xl bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border">
                <div className="absolute inset-x-0 top-0 h-0.5 bg-light-blue dark:bg-dark-blue" aria-hidden="true" />
                <span className="text-[10.5px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted block pt-0.5">
                  Humidity
                </span>
                <span className="font-headline text-[15px] font-semibold text-light-on-surface dark:text-dark-on-surface tabular-nums block mt-0.5">
                  {selectedStation.humidity === null ? '— Unavailable' : `${selectedStation.humidity}% RH`}
                </span>
              </div>
            </div>
          </div>

          <footer className="flex flex-col sm:flex-row gap-2 pt-2.5 border-t border-light-border dark:border-dark-border">
            <button
              type="button"
              onClick={() => setDetailModalOpen(true)}
              className="flex-1 inline-flex items-center justify-center px-3 py-2 rounded-lg bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary text-[12.5px] font-medium hover:opacity-90 transition-opacity duration-150 whitespace-nowrap cursor-pointer"
            >
              View Station →
            </button>
            <button
              type="button"
              onClick={() => onToggleCompare(selectedStation.id)}
              className={`flex-1 inline-flex items-center justify-center px-3 py-2 rounded-lg border text-[12.5px] font-medium transition-colors duration-150 whitespace-nowrap cursor-pointer ${
                isInCompare
                  ? 'bg-light-primary-tint dark:bg-dark-primary-tint border-light-primary dark:border-dark-primary text-light-on-primary-tint dark:text-dark-on-primary-tint'
                  : 'bg-light-surface dark:bg-dark-surface text-light-on-surface dark:text-dark-on-surface border-light-border dark:border-dark-border hover:bg-light-muted dark:hover:bg-dark-muted'
              }`}
            >
              {isInCompare ? 'Added' : 'Add to Compare'}
            </button>
          </footer>
        </aside>
      </section>

      {/* Bottom 2-Column Row: 14-Station Table + Trend Chart */}
      <section
        aria-label="Station table and trend chart"
        className="grid grid-cols-1 lg:grid-cols-12 gap-4 items-stretch"
      >
        {/* Searchable 14-Station Table (7 cols) */}
        <div className="lg:col-span-7 bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-2xl p-4 shadow-sm flex flex-col gap-3">
          <div className="flex flex-wrap items-center justify-between gap-2.5">
            <h2 className="font-headline text-[15px] font-semibold text-light-on-surface dark:text-dark-on-surface">
              All Regional Stations ({filteredStations.length})
            </h2>
            <label className="relative flex items-center w-full sm:w-56">
              <Search
                className="w-3.5 h-3.5 absolute left-2.5 text-light-on-surface-muted dark:text-dark-on-surface-muted pointer-events-none"
                aria-hidden="true"
              />
              <input
                type="search"
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                placeholder="Search station or ward..."
                className="w-full pl-8 pr-2.5 py-1 rounded-lg bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border text-light-on-surface dark:text-dark-on-surface text-[12px] placeholder:text-light-on-surface-muted dark:placeholder:text-dark-on-surface-muted"
              />
            </label>
          </div>

          {/* Mobile Stacked Cards */}
          <div className="sm:hidden flex flex-col gap-2">
            {filteredStations.map((station) => {
              const active = station.id === selectedStation.id;
              return (
                <button
                  key={station.id}
                  type="button"
                  onClick={() => onSelectStation(station.id)}
                  className={`w-full text-left rounded-xl p-2.5 border shadow-sm transition-colors ${
                    active
                      ? 'bg-light-primary-tint/50 dark:bg-dark-primary-tint/40 border-light-primary dark:border-dark-primary'
                      : 'bg-light-surface dark:bg-dark-surface border-light-border dark:border-dark-border'
                  }`}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-[13px] font-semibold text-light-on-surface dark:text-dark-on-surface">
                      {station.name}
                    </span>
                    <AqiBandBadge
                      aqi={station.aqi}
                      labelOverride={
                        station.aqi === null
                          ? '— Unavailable'
                          : `${formatMetricValue(station, metric)} · ${getQualityBadgeLabel(station)}`
                      }
                    />
                  </div>
                  <div className="flex items-center justify-between mt-0.5 text-[11px] text-light-on-surface-muted dark:text-dark-on-surface-muted tabular-nums font-mono">
                    <span>
                      {station.lat.toFixed(3)}°N, {station.lng.toFixed(3)}°E
                    </span>
                    <span>{station.lastMeasuredIst}</span>
                  </div>
                </button>
              );
            })}
          </div>

          {/* Desktop Interactive Table */}
          <div className="hidden sm:block w-full overflow-x-auto border border-light-border dark:border-dark-border rounded-xl max-h-[380px] overflow-y-auto">
            <table className="w-full text-left border-collapse">
              <thead className="sticky top-0 z-10 bg-light-muted dark:bg-dark-muted border-b border-light-border dark:border-dark-border">
                <tr>
                  <th scope="col" className="px-3 py-2 text-[11px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted">
                    Station
                  </th>
                  <th scope="col" className="px-3 py-2 text-[11px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted">
                    Coordinates / Ward
                  </th>
                  <th scope="col" className="px-3 py-2 text-[11px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted text-right">
                    Metric
                  </th>
                  <th scope="col" className="px-3 py-2 text-[11px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted">
                    Quality
                  </th>
                  <th scope="col" className="px-3 py-2 text-[11px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted text-right whitespace-nowrap">
                    Measured IST
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-light-border dark:divide-dark-border">
                {filteredStations.length === 0 ? (
                  <tr>
                    <td
                      colSpan={5}
                      className="px-4 py-6 text-center text-[12px] text-light-on-surface-muted dark:text-dark-on-surface-muted"
                    >
                      No stations matched &ldquo;{searchQuery}&rdquo;.
                    </td>
                  </tr>
                ) : (
                  filteredStations.map((station) => {
                    const isSelected = station.id === selectedStation.id;
                    return (
                      <tr
                        key={station.id}
                        onClick={() => onSelectStation(station.id)}
                        className={`cursor-pointer transition-colors duration-100 ${
                          isSelected
                            ? 'bg-light-primary-tint dark:bg-dark-primary-tint'
                            : 'hover:bg-light-muted/60 dark:hover:bg-dark-muted/60'
                        }`}
                      >
                        <td
                          className={`px-3 py-2 text-[12.5px] font-semibold whitespace-nowrap ${
                            isSelected
                              ? 'text-light-on-primary-tint dark:text-dark-on-primary-tint'
                              : 'text-light-on-surface dark:text-dark-on-surface'
                          }`}
                        >
                          {station.name}
                        </td>
                        <td
                          className={`px-3 py-2 text-[11px] whitespace-nowrap font-mono tabular-nums ${
                            isSelected
                              ? 'text-light-on-primary-tint dark:text-dark-on-primary-tint'
                              : 'text-light-on-surface-muted dark:text-dark-on-surface-muted'
                          }`}
                        >
                          {station.lat.toFixed(4)}°N, {station.lng.toFixed(4)}°E
                          <span className="font-sans ml-1.5 opacity-80">· {station.ward}</span>
                        </td>
                        <td
                          className={`px-3 py-2 text-[12.5px] font-semibold tabular-nums text-right whitespace-nowrap ${
                            isSelected
                              ? 'text-light-on-primary-tint dark:text-dark-on-primary-tint'
                              : station[metric] === null
                                ? 'text-light-on-surface-muted dark:text-dark-on-surface-muted'
                                : 'text-light-on-surface dark:text-dark-on-surface'
                          }`}
                        >
                          {formatMetricValue(station, metric)}
                        </td>
                        <td className="px-3 py-2">
                          <AqiBandBadge
                            aqi={station.aqi}
                            labelOverride={getQualityBadgeLabel(station)}
                          />
                        </td>
                        <td
                          className={`px-3 py-2 text-[11px] font-mono tabular-nums text-right whitespace-nowrap ${
                            isSelected
                              ? 'text-light-on-primary-tint dark:text-dark-on-primary-tint'
                              : 'text-light-on-surface-muted dark:text-dark-on-surface-muted'
                          }`}
                        >
                          {station.lastMeasuredIst}
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>
        </div>

        {/* Trend Chart (5 cols) */}
        <div className="lg:col-span-5">
          <TrendChart
            station={selectedStation}
            metric={metric}
            timeWindow={timeWindow}
            isDark={isDark}
          />
        </div>
      </section>

      {/* Station Detail Modal */}
      {detailModalOpen && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center p-4"
          role="dialog"
          aria-modal="true"
          aria-labelledby="station-detail-title"
        >
          <button
            type="button"
            aria-label="Close station detail"
            onClick={() => setDetailModalOpen(false)}
            className="fixed inset-0 bg-black/50"
          />
          <div className="relative z-10 w-full max-w-xl rounded-2xl bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border p-5 shadow-xl flex flex-col gap-4 max-h-[90vh] overflow-y-auto">
            <div className="flex items-start justify-between gap-4">
              <div>
                <p className="text-[11px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted">
                  {selectedStation.zone} · {selectedStation.ward} Ward
                </p>
                <h2
                  id="station-detail-title"
                  className="font-headline text-[19px] font-semibold text-light-on-surface dark:text-dark-on-surface mt-0.5"
                >
                  {selectedStation.name}{' '}
                  <span className="font-mono text-[12px] text-light-on-surface-muted dark:text-dark-on-surface-muted">
                    ({selectedStation.code})
                  </span>
                </h2>
                <p className="text-[11px] font-mono text-light-on-surface-muted dark:text-dark-on-surface-muted mt-0.5 tabular-nums">
                  {selectedStation.coordinates} · Last measured {selectedStation.lastMeasuredIst}
                </p>
              </div>
              <button
                type="button"
                onClick={() => setDetailModalOpen(false)}
                aria-label="Close"
                className="p-1.5 rounded-lg hover:bg-light-muted dark:hover:bg-dark-muted cursor-pointer"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            {selectedStation.hasAdvisory && selectedStation.advisoryText && (
              <div className="p-3 rounded-xl bg-light-coral-tint dark:bg-dark-coral-tint border border-light-coral dark:border-dark-coral text-light-on-coral-tint dark:text-dark-on-coral-tint text-[12.5px]">
                <strong className="font-semibold block mb-0.5">Active Public Advisory</strong>
                {selectedStation.advisoryText}
              </div>
            )}

            <div className="grid grid-cols-2 sm:grid-cols-3 gap-2.5">
              {[
                { label: 'Indian AQI', value: formatMetricValue(selectedStation, 'aqi') },
                { label: 'PM2.5', value: selectedStation.pm25 === null ? '— Unavailable' : `${selectedStation.pm25} µg/m³` },
                { label: 'PM10', value: selectedStation.pm10 === null ? '— Unavailable' : `${selectedStation.pm10} µg/m³` },
                { label: 'NO₂', value: selectedStation.no2 === null ? '— Unavailable' : `${selectedStation.no2} ppb` },
                { label: 'Temperature', value: selectedStation.temp === null ? '— Unavailable' : `${selectedStation.temp.toFixed(1)} °C` },
                { label: 'Humidity', value: selectedStation.humidity === null ? '— Unavailable' : `${selectedStation.humidity}% RH` },
              ].map((cell) => (
                <div
                  key={cell.label}
                  className="p-2.5 rounded-xl bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border"
                >
                  <span className="text-[11px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted block">
                    {cell.label}
                  </span>
                  <span className="font-headline text-[15px] font-semibold tabular-nums text-light-on-surface dark:text-dark-on-surface mt-0.5 block">
                    {cell.value}
                  </span>
                </div>
              ))}
            </div>

            <div className="flex flex-wrap items-center justify-end gap-2.5 pt-2.5 border-t border-light-border dark:border-dark-border">
              <button
                type="button"
                onClick={() => onToggleCompare(selectedStation.id)}
                className="px-3.5 py-1.5 rounded-lg border border-light-border dark:border-dark-border text-[12.5px] font-medium hover:bg-light-muted dark:hover:bg-dark-muted cursor-pointer"
              >
                {isInCompare ? 'Remove from Compare' : 'Add to Compare'}
              </button>
              <button
                type="button"
                onClick={() => {
                  setDetailModalOpen(false);
                  onNavigate('compare');
                }}
                className="px-3.5 py-1.5 rounded-lg bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary text-[12.5px] font-medium hover:opacity-90 cursor-pointer"
              >
                Open Compare View →
              </button>
            </div>
          </div>
        </div>
      )}
    </main>
  );
}
