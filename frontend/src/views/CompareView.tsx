import { X } from 'lucide-react';
import { getAqiBand, METRIC_META } from '../data/observatoryData';
import { MetricKey, Station, TimeWindow } from '../types';
import { AqiBandBadge } from '../components/AqiLegend';

interface CompareViewProps {
  stations: Station[];
  compareIds: string[];
  onToggleCompare: (stationId: string) => void;
  metric: MetricKey;
  onChangeMetric: (m: MetricKey) => void;
  timeWindow: TimeWindow;
  onChangeTimeWindow: (w: TimeWindow) => void;
  isDark: boolean;
}

const COMPARE_COLORS = ['#006B61', '#EA8C36', '#0284C7', '#6540A2'];
const COMPARE_COLORS_DARK = ['#2DD4BF', '#F4943D', '#38BDF8', '#A78BFA'];

export function CompareView({
  stations,
  compareIds,
  onToggleCompare,
  metric,
  onChangeMetric,
  timeWindow,
  onChangeTimeWindow,
  isDark,
}: CompareViewProps) {
  const compared = compareIds
    .map((id) => stations.find((s) => s.id === id))
    .filter((s): s is Station => Boolean(s));

  const available = stations.filter((s) => !compareIds.includes(s.id));
  const palette = isDark ? COMPARE_COLORS_DARK : COMPARE_COLORS;
  const meta = METRIC_META[metric];

  // Overlay SVG chart math
  const width = 880;
  const height = 280;
  const padL = 48;
  const padR = 24;
  const padT = 24;
  const padB = 40;
  const cw = width - padL - padR;
  const ch = height - padT - padB;

  const baseLabels = (compared[0] || stations[0]).series[timeWindow].map((p) => p.label);
  const allVals = compared.flatMap((st) =>
    st.series[timeWindow].map((p) => p[metric]).filter((v): v is number => v !== null)
  );
  const yMax =
    allVals.length === 0
      ? meta.maxChart
      : metric === 'temp'
        ? Math.max(40, Math.ceil((Math.max(...allVals) + 3) / 5) * 5)
        : Math.max(100, Math.ceil((Math.max(...allVals) * 1.15) / 50) * 50);
  const yMin = metric === 'temp' ? 15 : 0;

  const xOf = (i: number, len: number) => (len <= 1 ? padL : padL + (i / (len - 1)) * cw);
  const yOf = (v: number) => padT + ch - ((v - yMin) / Math.max(1, yMax - yMin)) * ch;

  return (
    <main className="max-w-[1440px] mx-auto px-4 lg:px-6 py-5 lg:py-6 flex flex-col gap-6">
      <section className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="font-headline text-[20px] font-semibold text-light-on-surface dark:text-dark-on-surface">
            Compare Monitoring Stations
          </h1>
          <p className="text-[12px] text-light-on-surface-muted dark:text-dark-on-surface-muted mt-0.5">
            Side-by-side comparison for up to 4 stations. Missing telemetry stays unbridged.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-3">
          {compareIds.length < 4 && (
            <select
              aria-label="Add station to compare"
              value=""
              onChange={(e) => {
                if (e.target.value) onToggleCompare(e.target.value);
              }}
              className="px-3 py-2 rounded-lg bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border text-[13px] font-medium"
            >
              <option value="">+ Add station to compare...</option>
              {available.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name} ({s.code})
                </option>
              ))}
            </select>
          )}

          <div className="inline-flex items-center p-1 rounded-lg bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border">
            {(['1h', '6h', '24h', '7d'] as TimeWindow[]).map((w) => (
              <button
                key={w}
                type="button"
                onClick={() => onChangeTimeWindow(w)}
                className={`px-3 py-1 rounded-md text-[12px] font-medium tabular-nums cursor-pointer ${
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
            aria-label="Select comparison metric"
            value={metric}
            onChange={(e) => onChangeMetric(e.target.value as MetricKey)}
            className="px-3 py-2 rounded-lg bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border text-[13px] font-medium"
          >
            {Object.entries(METRIC_META).map(([k, m]) => (
              <option key={k} value={k}>
                {m.label}
              </option>
            ))}
          </select>
        </div>
      </section>

      {compared.length === 0 ? (
        <div className="bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-2xl p-12 text-center">
          <p className="text-[16px] font-semibold text-light-on-surface dark:text-dark-on-surface">
            No stations selected for comparison
          </p>
          <p className="text-[13px] text-light-on-surface-muted dark:text-dark-on-surface-muted mt-1">
            Use the dropdown above or click &ldquo;Add to Compare&rdquo; from the Overview page.
          </p>
        </div>
      ) : (
        <>
          {/* Overlay Chart */}
          <section className="bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-2xl p-5 shadow-sm flex flex-col gap-4">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <h2 className="font-headline text-[15px] font-semibold text-light-on-surface dark:text-dark-on-surface">
                {meta.label} · {timeWindow} Overlay
              </h2>
              <div className="flex flex-wrap items-center gap-3">
                {compared.map((st, idx) => (
                  <button
                    key={st.id}
                    type="button"
                    onClick={() => onToggleCompare(st.id)}
                    className="inline-flex items-center gap-2 px-3 py-1 rounded-full bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border text-[12px] font-medium cursor-pointer"
                  >
                    <span
                      className="w-2.5 h-2.5 rounded-full shrink-0"
                      style={{ backgroundColor: palette[idx % palette.length] }}
                    />
                    <span>{st.name}</span>
                    <X className="w-3.5 h-3.5 opacity-60" />
                  </button>
                ))}
              </div>
            </div>

            <div className="w-full overflow-x-auto">
              <svg viewBox={`0 0 ${width} ${height}`} className="w-full h-auto min-w-[600px]">
                {[0, 0.25, 0.5, 0.75, 1].map((t) => {
                  const val = Math.round(yMin + (yMax - yMin) * t);
                  const y = yOf(val);
                  return (
                    <g key={t}>
                      <line
                        x1={padL}
                        y1={y}
                        x2={width - padR}
                        y2={y}
                        stroke={isDark ? '#2A3B45' : '#CFDBDE'}
                        strokeDasharray={t === 0 ? undefined : '3 3'}
                      />
                      <text
                        x={padL - 8}
                        y={y + 4}
                        textAnchor="end"
                        fill={isDark ? '#94B0BB' : '#48626C'}
                        fontSize="11"
                        className="tabular-nums"
                      >
                        {val}
                      </text>
                    </g>
                  );
                })}

                {compared.map((st, stIdx) => {
                  const series = st.series[timeWindow];
                  const color = palette[stIdx % palette.length];
                  const segs: string[] = [];
                  let cur: string[] = [];
                  series.forEach((pt, idx) => {
                    const v = pt[metric];
                    if (v === null) {
                      if (cur.length > 0) {
                        segs.push(cur.join(' '));
                        cur = [];
                      }
                    } else {
                      cur.push(`${xOf(idx, series.length)},${yOf(v)}`);
                    }
                  });
                  if (cur.length > 0) segs.push(cur.join(' '));
                  return (
                    <g key={st.id}>
                      {segs.map((pts, i) => (
                        <polyline
                          key={i}
                          points={pts}
                          fill="none"
                          stroke={color}
                          strokeWidth="2.5"
                          strokeLinecap="round"
                          strokeLinejoin="round"
                        />
                      ))}
                    </g>
                  );
                })}

                {baseLabels.map((lbl, idx) => {
                  if (
                    idx !== 0 &&
                    idx !== baseLabels.length - 1 &&
                    idx !== Math.floor(baseLabels.length / 2)
                  ) {
                    return null;
                  }
                  return (
                    <text
                      key={`${lbl}-${idx}`}
                      x={xOf(idx, baseLabels.length)}
                      y={height - 14}
                      textAnchor={idx === 0 ? 'start' : idx === baseLabels.length - 1 ? 'end' : 'middle'}
                      fill={isDark ? '#94B0BB' : '#48626C'}
                      fontSize="11"
                      className="tabular-nums"
                    >
                      {lbl}
                      {timeWindow !== '7d' ? ' IST' : ''}
                    </text>
                  );
                })}
              </svg>
            </div>
          </section>

          {/* Side-by-side matrix */}
          <section className="bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-2xl overflow-hidden shadow-sm">
            <div className="overflow-x-auto">
              <table className="w-full text-left border-collapse">
                <thead className="bg-light-muted dark:bg-dark-muted border-b border-light-border dark:border-dark-border">
                  <tr>
                    <th className="px-4 py-3 text-[12px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted">
                      Metric
                    </th>
                    {compared.map((st, idx) => (
                      <th
                        key={st.id}
                        className="px-4 py-3 text-[13px] font-semibold text-light-on-surface dark:text-dark-on-surface"
                      >
                        <div className="flex items-center gap-2">
                          <span
                            className="w-2.5 h-2.5 rounded-full"
                            style={{ backgroundColor: palette[idx % palette.length] }}
                          />
                          <span>{st.name}</span>
                        </div>
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody className="divide-y divide-light-border dark:divide-dark-border text-[12px] tabular-nums">
                  <tr>
                    <td className="px-4 py-3 text-light-on-surface-muted dark:text-dark-on-surface-muted">Status / Band</td>
                    {compared.map((st) => (
                      <td key={st.id} className="px-4 py-3">
                        <AqiBandBadge
                          aqi={st.aqi}
                          labelOverride={st.status === 'Stale' ? 'Stale' : getAqiBand(st.aqi)}
                        />
                      </td>
                    ))}
                  </tr>
                  <tr>
                    <td className="px-4 py-3 text-light-on-surface-muted dark:text-dark-on-surface-muted">Indian AQI</td>
                    {compared.map((st) => (
                      <td key={st.id} className="px-4 py-3 font-semibold">{st.aqi ?? '— Unavailable'}</td>
                    ))}
                  </tr>
                  <tr>
                    <td className="px-4 py-3 text-light-on-surface-muted dark:text-dark-on-surface-muted">PM2.5 (µg/m³)</td>
                    {compared.map((st) => (
                      <td key={st.id} className="px-4 py-3">{st.pm25 ?? '— Unavailable'}</td>
                    ))}
                  </tr>
                  <tr>
                    <td className="px-4 py-3 text-light-on-surface-muted dark:text-dark-on-surface-muted">PM10 (µg/m³)</td>
                    {compared.map((st) => (
                      <td key={st.id} className="px-4 py-3">{st.pm10 ?? '— Unavailable'}</td>
                    ))}
                  </tr>
                  <tr>
                    <td className="px-4 py-3 text-light-on-surface-muted dark:text-dark-on-surface-muted">Temperature (°C)</td>
                    {compared.map((st) => (
                      <td key={st.id} className="px-4 py-3">{st.temp !== null ? `${st.temp.toFixed(1)} °C` : '— Unavailable'}</td>
                    ))}
                  </tr>
                  <tr>
                    <td className="px-4 py-3 text-light-on-surface-muted dark:text-dark-on-surface-muted">Humidity (% RH)</td>
                    {compared.map((st) => (
                      <td key={st.id} className="px-4 py-3">{st.humidity !== null ? `${st.humidity}%` : '— Unavailable'}</td>
                    ))}
                  </tr>
                  <tr>
                    <td className="px-4 py-3 text-light-on-surface-muted dark:text-dark-on-surface-muted">Last Measured</td>
                    {compared.map((st) => (
                      <td key={st.id} className="px-4 py-3 text-[13px] text-light-on-surface-muted dark:text-dark-on-surface-muted">
                        {st.lastMeasuredIst}
                      </td>
                    ))}
                  </tr>
                </tbody>
              </table>
            </div>
          </section>
        </>
      )}
    </main>
  );
}
