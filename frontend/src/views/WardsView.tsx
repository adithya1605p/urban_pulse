import { useMemo, useState } from 'react';
import { Search } from 'lucide-react';
import { getAqiBand, WARDS_DATA } from '../data/observatoryData';
import { RouteKey, Station } from '../types';
import { AqiBandBadge } from '../components/AqiLegend';

interface WardsViewProps {
  stations: Station[];
  onSelectStation: (stationId: string) => void;
  onNavigate: (route: RouteKey) => void;
}

export function WardsView({ stations, onSelectStation, onNavigate }: WardsViewProps) {
  const [query, setQuery] = useState('');

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return WARDS_DATA;
    return WARDS_DATA.filter(
      (w) =>
        w.name.toLowerCase().includes(q) ||
        w.circle.toLowerCase().includes(q) ||
        String(w.wardNo).includes(q)
    );
  }, [query]);

  return (
    <main className="max-w-[1440px] mx-auto px-4 lg:px-6 py-5 lg:py-6 flex flex-col gap-6">
      <section className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="font-headline text-[20px] font-semibold text-light-on-surface dark:text-dark-on-surface">
            GHMC Monitored Wards
          </h1>
          <p className="text-[12px] text-light-on-surface-muted dark:text-dark-on-surface-muted mt-0.5">
            8 of 150 Greater Hyderabad Municipal Corporation wards currently have mapped monitoring stations.
          </p>
        </div>

        <label className="relative flex items-center w-full sm:w-72">
          <Search className="w-4 h-4 absolute left-3 text-light-on-surface-muted dark:text-dark-on-surface-muted pointer-events-none" />
          <input
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search ward name, number, or circle..."
            className="w-full pl-9 pr-3 py-2 rounded-lg bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border text-[13px]"
          />
        </label>
      </section>

      <section className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-4 items-stretch">
        {filtered.map((ward) => {
          const station = stations.find((s) => s.id === ward.stationIds[0]);
          const aqi = station?.aqi ?? null;
          return (
            <article
              key={ward.id}
              className="bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-2xl p-5 shadow-sm flex flex-col justify-between gap-4"
            >
              <div className="flex flex-col gap-2">
                <div className="flex items-start justify-between gap-2">
                  <div>
                    <span className="text-[10.5px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted tabular-nums">
                      Ward {ward.wardNo} · {ward.coverageStatus}
                    </span>
                    <h2 className="font-headline text-[15px] font-semibold text-light-on-surface dark:text-dark-on-surface mt-0.5">
                      {ward.name}
                    </h2>
                  </div>
                  <AqiBandBadge
                    aqi={aqi}
                    labelOverride={station?.status === 'Stale' ? 'Stale' : getAqiBand(aqi)}
                  />
                </div>
                <p className="text-[11px] text-light-on-surface-muted dark:text-dark-on-surface-muted">
                  {ward.circle}
                </p>
                <div className="py-2 px-2.5 rounded-xl bg-light-muted dark:bg-dark-muted flex items-baseline justify-between mt-1">
                  <span className="font-headline text-[19px] font-semibold tabular-nums text-light-on-surface dark:text-dark-on-surface">
                    {aqi === null ? '—' : aqi}
                  </span>
                  <span className="text-[11px] text-light-on-surface-muted dark:text-dark-on-surface-muted tabular-nums">
                    Indian AQI · {station?.name || 'No station'}
                  </span>
                </div>
                <p className="text-[11.5px] text-light-on-surface-muted dark:text-dark-on-surface-muted leading-snug mt-0.5">
                  {ward.notes}
                </p>
              </div>

              <div className="flex items-center justify-between pt-3 border-t border-light-border dark:border-dark-border">
                <span className="text-[12px] text-light-on-surface-muted dark:text-dark-on-surface-muted tabular-nums">
                  Est. pop. {ward.populationEst}
                </span>
                {station && (
                  <button
                    type="button"
                    onClick={() => {
                      onSelectStation(station.id);
                      onNavigate('overview');
                    }}
                    className="text-[13px] font-semibold text-light-primary dark:text-dark-primary hover:underline cursor-pointer"
                  >
                    Inspect →
                  </button>
                )}
              </div>
            </article>
          );
        })}
      </section>
    </main>
  );
}
