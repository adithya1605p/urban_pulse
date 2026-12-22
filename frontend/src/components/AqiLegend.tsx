import { Diamond } from 'lucide-react';
import { getAqiBand, getAqiColors } from '../data/observatoryData';

interface AqiLegendProps {
  showDemoMarker?: boolean;
  compact?: boolean;
  tv?: boolean;
}

const BANDS = [
  { band: 'Good' as const, label: 'Good 0–50', short: 'Good' },
  { band: 'Satisfactory' as const, label: 'Satisfactory 51–100', short: 'Satisfactory' },
  { band: 'Moderate' as const, label: 'Moderate 101–200', short: 'Moderate' },
  { band: 'Poor' as const, label: 'Poor 201–300', short: 'Poor' },
  { band: 'Very Poor' as const, label: 'Very Poor 301–400', short: 'Very Poor' },
  { band: 'Severe' as const, label: 'Severe 401+', short: 'Severe' },
  { band: 'Missing' as const, label: '— Unavailable', short: '— Missing' },
];

export function AqiLegend({ showDemoMarker = true, compact = false, tv = false }: AqiLegendProps) {
  if (tv) {
    return (
      <div className="grid grid-cols-7 gap-1.5">
        {BANDS.map((b) => {
          const colors = getAqiColors(b.band);
          return (
            <span
              key={b.band}
              className={`py-1.5 px-1.5 rounded-md text-center text-[11.5px] font-medium tabular-nums whitespace-nowrap truncate ${colors.bg} ${colors.text}`}
            >
              {b.label}
            </span>
          );
        })}
      </div>
    );
  }

  return (
    <div className="flex flex-wrap items-center justify-between gap-2 pt-0.5">
      <div className="flex flex-wrap items-center gap-1.5">
        {BANDS.filter((b) => (!compact ? true : b.band !== 'Severe')).map((b) => {
          const colors = getAqiColors(b.band);
          return (
            <span
              key={b.band}
              className={`inline-flex items-center px-2 py-0.5 rounded-md text-[10.5px] font-medium tabular-nums whitespace-nowrap ${colors.bg} ${colors.text}`}
            >
              {compact ? b.short : b.label}
            </span>
          );
        })}
      </div>
      {showDemoMarker && (
        <span className="inline-flex items-center gap-1 text-[11px] font-medium text-light-demo dark:text-dark-demo whitespace-nowrap">
          <Diamond className="w-3 h-3 fill-current" aria-hidden="true" />
          DEMO Marker
        </span>
      )}
    </div>
  );
}

export function AqiBandBadge({ aqi, labelOverride }: { aqi: number | null; labelOverride?: string }) {
  const band = getAqiBand(aqi);
  const colors = getAqiColors(band);
  return (
    <span
      className={`inline-flex items-center px-2 py-0.5 rounded-full text-[10.5px] font-medium whitespace-nowrap shrink-0 ${colors.bg} ${colors.text}`}
    >
      {labelOverride || band}
    </span>
  );
}
