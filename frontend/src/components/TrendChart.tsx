import { useState } from 'react';
import { METRIC_META } from '../data/observatoryData';
import { MetricKey, SeriesPoint, Station, TimeWindow } from '../types';

interface TrendChartProps {
  station: Station;
  metric: MetricKey;
  timeWindow: TimeWindow;
  isDark: boolean;
}

export function TrendChart({ station, metric, timeWindow, isDark }: TrendChartProps) {
  const [showTable, setShowTable] = useState(false);
  const [hoveredIdx, setHoveredIdx] = useState<number | null>(null);

  const series = station.series[timeWindow];
  const meta = METRIC_META[metric];

  const width = 460;
  const height = 250;
  const padLeft = 45;
  const padRight = 22;
  const padTop = 28;
  const padBottom = 55;
  const chartW = width - padLeft - padRight;
  const chartH = height - padTop - padBottom;

  const yMax = (() => {
    const valid = series
      .map((p) => p[metric])
      .filter((v): v is number => v !== null);
    if (valid.length === 0) return meta.maxChart;
    const maxVal = Math.max(...valid);
    if (metric === 'temp') return Math.max(40, Math.ceil((maxVal + 4) / 5) * 5);
    return Math.max(100, Math.ceil((maxVal * 1.15) / 50) * 50);
  })();

  const yMin = metric === 'temp' ? 15 : 0;

  const getX = (idx: number) => {
    if (series.length <= 1) return padLeft;
    return padLeft + (idx / (series.length - 1)) * chartW;
  };

  const getY = (val: number) => {
    const ratio = (val - yMin) / Math.max(1, yMax - yMin);
    return padTop + chartH - ratio * chartH;
  };

  // Build unbridged polyline segments split on null values
  const segments: { points: { x: number; y: number; idx: number; p: SeriesPoint }[] }[] = [];
  let current: { x: number; y: number; idx: number; p: SeriesPoint }[] = [];
  series.forEach((p, idx) => {
    const val = p[metric];
    if (val === null) {
      if (current.length > 0) {
        segments.push({ points: current });
        current = [];
      }
    } else {
      current.push({ x: getX(idx), y: getY(val), idx, p });
    }
  });
  if (current.length > 0) segments.push({ points: current });

  // Identify contiguous gap bands
  const gaps: { startIdx: number; endIdx: number }[] = [];
  let gStart: number | null = null;
  series.forEach((p, idx) => {
    if (p[metric] === null) {
      if (gStart === null) gStart = idx;
    } else if (gStart !== null) {
      gaps.push({ startIdx: gStart, endIdx: idx - 1 });
      gStart = null;
    }
  });
  if (gStart !== null) gaps.push({ startIdx: gStart, endIdx: series.length - 1 });

  const hasAnyData = segments.length > 0;
  const gridColor = isDark ? '#2A3B45' : '#CFDBDE';
  const labelColor = isDark ? '#94B0BB' : '#48626C';
  const gapFill = isDark ? '#1E2B33' : '#E9F0F0';
  const lineColor = isDark ? '#2DD4BF' : '#006B61';
  const dotColor = isDark ? '#F4943D' : '#EA8C36';

  const yTicks = [0, 0.33, 0.66, 1].map((t) => Math.round(yMin + (yMax - yMin) * t));
  const hoveredPoint = hoveredIdx !== null ? series[hoveredIdx] : null;

  return (
    <div className="bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-2xl p-4 shadow-sm flex flex-col justify-between gap-3 h-full">
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div>
          <h2 className="font-headline text-[15px] font-semibold text-light-on-surface dark:text-dark-on-surface">
            {timeWindow === '24h'
              ? '24-Hour'
              : timeWindow === '7d'
                ? '7-Day'
                : timeWindow === '6h'
                  ? '6-Hour'
                  : '1-Hour'}{' '}
            Trend · {station.name}
          </h2>
          <p className="text-[11.5px] text-light-on-surface-muted dark:text-dark-on-surface-muted">
            Unbridged gap indicates missing sensor telemetry
          </p>
        </div>

        <button
          type="button"
          onClick={() => setShowTable((v) => !v)}
          className="px-2.5 py-1 rounded-lg bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border text-[11px] font-medium text-light-on-surface dark:text-dark-on-surface hover:opacity-90 whitespace-nowrap cursor-pointer"
        >
          {showTable ? 'View Chart' : 'View Data Table'}
        </button>
      </div>

      {showTable ? (
        <div className="w-full overflow-x-auto border border-light-border dark:border-dark-border rounded-xl max-h-[250px] overflow-y-auto">
          <table className="w-full text-left border-collapse">
            <thead className="sticky top-0 bg-light-muted dark:bg-dark-muted border-b border-light-border dark:border-dark-border">
              <tr>
                <th scope="col" className="px-3 py-1.5 text-[11px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted">
                  Time ({timeWindow === '7d' ? 'Date' : 'IST'})
                </th>
                <th scope="col" className="px-3 py-1.5 text-[11px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted text-right">
                  {meta.shortLabel}
                </th>
                <th scope="col" className="px-3 py-1.5 text-[11px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted text-right">
                  Status
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-light-border dark:divide-dark-border text-[11.5px] tabular-nums">
              {[...series].reverse().map((row, i) => {
                const v = row[metric];
                return (
                  <tr key={`${row.label}-${i}`}>
                    <td className="px-3 py-2 text-light-on-surface dark:text-dark-on-surface">
                      {row.label}
                      {timeWindow !== '7d' ? ' IST' : ''}
                    </td>
                    <td className="px-3 py-2 text-right font-medium text-light-on-surface dark:text-dark-on-surface">
                      {v === null ? '—' : metric === 'temp' ? `${v.toFixed(1)} °C` : `${v}`}
                    </td>
                    <td className="px-3 py-2 text-right text-light-on-surface-muted dark:text-dark-on-surface-muted">
                      {row.status}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      ) : (
        <div className="relative w-full">
          {hoveredPoint && hoveredIdx !== null && (
            <div className="absolute top-0 right-2 z-10 px-2.5 py-1.5 rounded-lg bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border shadow-sm text-[12px] tabular-nums pointer-events-none">
              <span className="font-semibold text-light-on-surface dark:text-dark-on-surface">
                {hoveredPoint.label}
                {timeWindow !== '7d' ? ' IST' : ''}
              </span>
              <span className="mx-1.5 text-light-on-surface-muted dark:text-dark-on-surface-muted">
                ·
              </span>
              <span className="text-light-on-surface-muted dark:text-dark-on-surface-muted">
                {hoveredPoint[metric] === null
                  ? '— Unavailable'
                  : `${hoveredPoint[metric]} ${meta.unit}`}
              </span>
            </div>
          )}

          <svg
            viewBox={`0 0 ${width} ${height}`}
            className="w-full h-auto"
            role="img"
            aria-label={`${timeWindow} ${meta.label} trend chart for ${station.name}`}
          >
            {/* Horizontal gridlines + Y labels */}
            {yTicks.map((tick, idx) => {
              const y = getY(tick);
              return (
                <g key={`ytick-${tick}`}>
                  <line
                    x1={padLeft}
                    y1={y}
                    x2={width - padRight}
                    y2={y}
                    stroke={gridColor}
                    strokeDasharray={idx === 0 ? undefined : '3 3'}
                  />
                  <text
                    x={padLeft - 9}
                    y={y + 4}
                    textAnchor="end"
                    fill={labelColor}
                    fontSize="11"
                    className="tabular-nums"
                  >
                    {tick}
                  </text>
                </g>
              );
            })}

            {/* Unbridged Missing Telemetry Gap Bands */}
            {gaps.map((g, i) => {
              const step = series.length > 1 ? chartW / (series.length - 1) : chartW;
              const x1 = Math.max(padLeft, getX(g.startIdx) - step * 0.35);
              const x2 = Math.min(width - padRight, getX(g.endIdx) + step * 0.35);
              const gapW = Math.max(24, x2 - x1);
              return (
                <g key={`gap-${i}`}>
                  <rect x={x1} y={padTop - 2} width={gapW} height={chartH + 2} fill={gapFill} />
                  <text
                    x={x1 + gapW / 2}
                    y={padTop + chartH / 2 + 4}
                    textAnchor="middle"
                    fill={labelColor}
                    fontSize="11"
                    fontWeight="500"
                  >
                    {hasAnyData ? 'Gap' : 'Station Offline — No Telemetry'}
                  </text>
                </g>
              );
            })}

            {/* Unbridged Data Segments */}
            {segments.map((seg, sIdx) => {
              const polyPoints = seg.points.map((pt) => `${pt.x},${pt.y}`).join(' ');
              return (
                <g key={`seg-${sIdx}`}>
                  {seg.points.length > 1 && (
                    <polyline
                      points={polyPoints}
                      fill="none"
                      stroke={lineColor}
                      strokeWidth="2.5"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    />
                  )}
                  {seg.points.map((pt) => {
                    const isLast = sIdx === segments.length - 1 && pt === seg.points[seg.points.length - 1];
                    const isHovered = hoveredIdx === pt.idx;
                    return (
                      <circle
                        key={`pt-${pt.idx}`}
                        cx={pt.x}
                        cy={pt.y}
                        r={isHovered ? 6 : isLast ? 4.5 : 3}
                        fill={isLast ? dotColor : lineColor}
                        stroke={isDark ? '#151E24' : '#FFFFFF'}
                        strokeWidth={isHovered || isLast ? 1.5 : 1}
                        className="cursor-pointer transition-all duration-100"
                        onMouseEnter={() => setHoveredIdx(pt.idx)}
                        onMouseLeave={() => setHoveredIdx(null)}
                      />
                    );
                  })}
                </g>
              );
            })}

            {/* X-axis Labels */}
            {series.map((p, idx) => {
              const shouldShow =
                idx === 0 ||
                idx === series.length - 1 ||
                idx === Math.floor(series.length / 2) ||
                (series.length >= 8 && idx === 5);
              if (!shouldShow) return null;
              const isLast = idx === series.length - 1;
              return (
                <text
                  key={`xlabel-${idx}`}
                  x={getX(idx)}
                  y={height - 28}
                  textAnchor={idx === 0 ? 'start' : isLast ? 'end' : 'middle'}
                  fill={labelColor}
                  fontSize="11"
                  className="tabular-nums"
                >
                  {p.label}
                  {isLast && timeWindow !== '7d' ? ' IST' : ''}
                </text>
              );
            })}
          </svg>
        </div>
      )}
    </div>
  );
}
