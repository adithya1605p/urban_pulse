import { useEffect } from 'react';
import { ArrowLeft, Megaphone, Radio } from 'lucide-react';
import { getAqiBand } from '../data/observatoryData';
import { RouteKey, Station } from '../types';
import { AqiBandBadge, AqiLegend } from '../components/AqiLegend';
import { HyderabadMap } from '../components/HyderabadMap';
import { BrandMark } from '../components/PublicHeader';

interface TvDisplayViewProps {
  stations: Station[];
  selectedStationId: string;
  onSelectStation: (stationId: string) => void;
  onNavigate: (route: RouteKey) => void;
  simulating?: boolean;
  istTime?: string;
}

export function TvDisplayView({
  stations,
  selectedStationId,
  onSelectStation,
  onNavigate,
  simulating = true,
  istTime = '10:15 IST',
}: TvDisplayViewProps) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onNavigate('overview');
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onNavigate]);

  const featured = stations.find((s) => s.id === selectedStationId) || stations[0];
  const reportingCount = stations.filter((s) => s.status !== 'Offline').length;
  const offlineCount = stations.length - reportingCount;
  const humidityMissing = featured.tvHumidityMissing || featured.humidity === null;

  return (
    <div className="min-h-screen bg-light-canvas text-light-on-surface p-4 sm:p-6 lg:px-12 lg:py-8 flex flex-col justify-between gap-5">
      {/* Top TV Header (Zero login or admin buttons) */}
      <header className="bg-light-surface border border-light-border rounded-2xl px-5 lg:px-7 py-3.5 shadow-sm flex flex-wrap items-center justify-between gap-4">
        <div className="flex items-center gap-3.5">
          <BrandMark size="md" />
          <div>
            <h1 className="font-headline text-[19px] lg:text-[23px] font-semibold tracking-[-0.02em] text-light-on-surface leading-tight">
              UrbanPulse · Hyderabad Region
            </h1>
            <p className="text-[13px] lg:text-[15px] font-medium text-light-on-surface-muted tabular-nums">
              {reportingCount} / {stations.length} Stations Reporting
            </p>
          </div>
        </div>

        <div className="flex items-center gap-4 lg:gap-6">
          <span className="inline-flex items-center gap-1.5 px-4 py-1.5 rounded-full bg-aqi-good text-on-aqi-good text-[13px] lg:text-[15px] font-medium whitespace-nowrap">
            <Radio className="w-4 h-4" aria-hidden="true" />
            {simulating ? 'LIVE DATA' : 'PAUSED'}
          </span>
          <div className="text-right">
            <span className="font-headline text-[22px] lg:text-[32px] font-semibold tracking-[-0.02em] text-light-on-surface tabular-nums block leading-none font-mono">
              {istTime}
            </span>
            <span className="text-[12px] font-medium text-light-on-surface-muted tabular-nums">
              22 Dec 2026
            </span>
          </div>
        </div>
      </header>

      {/* Main 2:1 Split */}
      <main className="flex-1 grid grid-cols-1 lg:grid-cols-12 gap-5 items-stretch">
        {/* Left (8 cols): Map + Oversized 7-Band Legend */}
        <section
          aria-label="Hyderabad regional AQI map"
          className="lg:col-span-8 bg-light-surface border border-light-border rounded-2xl p-5 shadow-sm flex flex-col justify-between gap-3.5"
        >
          <div className="flex items-center justify-between gap-3">
            <h2 className="font-headline text-[16px] lg:text-[18px] font-semibold text-light-on-surface">
              Regional Air Quality Network
            </h2>
            <span className="text-[12px] lg:text-[13px] font-medium text-light-on-surface-muted">
              Exact WGS84 coordinates · Station intensity only
            </span>
          </div>

          <div className="flex-1 min-h-[340px] lg:min-h-[430px]">
            <HyderabadMap
              stations={stations}
              selectedStationId={featured.id}
              onSelectStation={onSelectStation}
              metric="aqi"
              layerMode="stations"
              showDemoMarker={false}
              isDark={false}
              tv
              simulating={simulating}
              heightClass="h-full min-h-[340px] lg:min-h-[430px]"
            />
          </div>

          <div className="overflow-x-auto">
            <div className="min-w-[640px]">
              <AqiLegend tv showDemoMarker={false} />
            </div>
          </div>
        </section>

        {/* Right (4 cols): 4 Large Metric Tiles + Public Advisory Card */}
        <aside
          aria-label="Selected station metrics and public advisory"
          className="lg:col-span-4 flex flex-col justify-between gap-3.5"
        >
          <div className="bg-light-surface border border-light-border rounded-2xl p-4 shadow-sm">
            <span className="text-[11.5px] font-medium text-light-on-surface-muted block tabular-nums font-mono">
              Featured · {featured.lastMeasuredIst} · {featured.coordinates}
            </span>
            <h2 className="font-headline text-[19px] lg:text-[22px] font-semibold text-light-on-surface mt-0.5 truncate">
              {featured.name} · {featured.code}
            </h2>
          </div>

          <div className="grid grid-cols-2 gap-3.5 flex-1">
            {/* AQI Tile */}
            <article className="relative overflow-hidden bg-light-surface border border-light-border rounded-2xl p-4 shadow-sm flex flex-col justify-between">
              <div className="absolute inset-x-0 top-0 h-1 bg-light-primary" aria-hidden="true" />
              <span className="text-[14px] font-medium text-light-on-surface-muted pt-0.5">
                Indian AQI
              </span>
              <div className="mt-2">
                <p className="font-headline text-[34px] lg:text-[42px] font-semibold text-light-on-surface tabular-nums leading-none">
                  {featured.aqi ?? '—'}
                </p>
                <div className="mt-1.5">
                  <AqiBandBadge aqi={featured.aqi} labelOverride={getAqiBand(featured.aqi)} />
                </div>
              </div>
            </article>

            {/* PM2.5 Tile */}
            <article className="relative overflow-hidden bg-light-surface border border-light-border rounded-2xl p-4 shadow-sm flex flex-col justify-between">
              <div className="absolute inset-x-0 top-0 h-1 bg-light-amber" aria-hidden="true" />
              <span className="text-[14px] font-medium text-light-on-surface-muted pt-0.5">
                PM2.5
              </span>
              <div className="mt-2">
                <p className="font-headline text-[34px] lg:text-[42px] font-semibold text-light-on-surface tabular-nums leading-none">
                  {featured.pm25 ?? '—'}
                </p>
                <span className="text-[12px] font-medium text-light-on-surface-muted block mt-1">
                  {featured.pm25 !== null ? 'µg/m³' : 'Offline'}
                </span>
              </div>
            </article>

            {/* Temperature Tile */}
            <article className="relative overflow-hidden bg-light-surface border border-light-border rounded-2xl p-4 shadow-sm flex flex-col justify-between">
              <div className="absolute inset-x-0 top-0 h-1 bg-light-blue" aria-hidden="true" />
              <span className="text-[14px] font-medium text-light-on-surface-muted pt-0.5">
                Temperature
              </span>
              <div className="mt-2">
                <p className="font-headline text-[34px] lg:text-[42px] font-semibold text-light-on-surface tabular-nums leading-none">
                  {featured.temp !== null ? featured.temp.toFixed(1) : '—'}
                </p>
                <span className="text-[12px] font-medium text-light-on-surface-muted block mt-1">
                  {featured.temp !== null ? '°C' : 'Offline'}
                </span>
              </div>
            </article>

            {/* Humidity Tile */}
            <article className="relative overflow-hidden bg-light-surface border border-light-border rounded-2xl p-4 shadow-sm flex flex-col justify-between">
              <div
                className={`absolute inset-x-0 top-0 h-1 ${
                  humidityMissing ? 'bg-aqi-unavailable' : 'bg-light-blue'
                }`}
                aria-hidden="true"
              />
              <span className="text-[14px] font-medium text-light-on-surface-muted pt-0.5">
                Humidity
              </span>
              <div className="mt-2">
                {humidityMissing ? (
                  <>
                    <p className="font-headline text-[18px] lg:text-[20px] font-semibold text-light-on-surface-muted tabular-nums leading-tight">
                      — Unavailable
                    </p>
                    <span className="text-[12px] font-medium text-light-on-surface-muted block mt-1">
                      Offline
                    </span>
                  </>
                ) : (
                  <>
                    <p className="font-headline text-[34px] lg:text-[42px] font-semibold text-light-on-surface tabular-nums leading-none">
                      {featured.humidity}
                    </p>
                    <span className="text-[12px] font-medium text-light-on-surface-muted block mt-1">
                      % RH
                    </span>
                  </>
                )}
              </div>
            </article>
          </div>

          {/* Prominent Public Advisory Card */}
          <article className="relative overflow-hidden bg-light-coral-tint border border-light-coral rounded-2xl p-4 shadow-sm">
            <div className="flex items-center gap-2 text-light-on-coral-tint mb-1">
              <Megaphone className="w-4 h-4 shrink-0" aria-hidden="true" />
              <h3 className="font-headline text-[13.5px] lg:text-[14.5px] font-semibold">
                Public Advisory · Sanathnagar
              </h3>
            </div>
            <p className="text-[13px] lg:text-[14.5px] text-light-on-coral-tint leading-snug">
              {stations[0]?.advisoryText ||
                'Poor air quality (234 AQI). Sensitive groups should limit prolonged outdoor exertion.'}
            </p>
          </article>
        </aside>
      </main>

      {/* Coverage Caveat Footer */}
      <footer className="flex flex-wrap items-center justify-between gap-3 text-light-on-surface-muted border-t border-light-border pt-2.5">
        <span className="text-[13px] lg:text-[14px] font-medium">
          Coverage caveat: {reportingCount} of {stations.length} regional stations reporting;{' '}
          {offlineCount} stations offline (— Unavailable).
        </span>
        <span className="text-[13px] lg:text-[14px] font-medium tabular-nums">
          GHMC · 8 / 150 Wards
        </span>
      </footer>

      {/* Subtle floating exit control for web navigation */}
      <button
        type="button"
        onClick={() => onNavigate('overview')}
        className="fixed bottom-4 right-4 z-40 inline-flex items-center gap-1.5 px-3 py-1.5 rounded-full bg-light-on-surface/85 text-white text-[11px] font-medium opacity-25 hover:opacity-100 focus-visible:opacity-100 transition-opacity shadow-md cursor-pointer"
      >
        <ArrowLeft className="w-3 h-3" />
        Exit TV Display
      </button>
    </div>
  );
}
