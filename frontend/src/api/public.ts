export const METRICS = {
  aqi: 'AQI (CPCB)',
  pm25: 'PM₂.₅',
  pm10: 'PM₁₀',
  co: 'Carbon monoxide (CO)',
  no: 'Nitric oxide (NO)',
  no2: 'Nitrogen dioxide (NO₂)',
  nox: 'Nitrogen oxides (NOₓ)',
  o3: 'Ozone (O₃)',
  so2: 'Sulfur dioxide (SO₂)',
  temperature: 'Temperature',
  humidity: 'Relative humidity',
  wind_speed: 'Wind speed',
  wind_direction: 'Wind direction',
} as const;

export type PublicMetric = keyof typeof METRICS;
export type PublicWindow = '1h' | '6h' | '24h' | '7d';

export interface Reading {
  value: number | null;
  unit: string;
  measuredAt: string | null;
  quality: 'VALID' | 'STALE' | 'MISSING' | 'INVALID';
  coverageFraction?: number;
  reason?: string;
  periodStart?: string;
  periodEnd?: string;
  category?: string;
  dominantPollutant?: string;
}

export interface Station {
  id: string;
  name: string;
  latitude: number | null;
  longitude: number | null;
  coordinateSource: string;
  mappingStatus: string;
  inventoryStatus: string;
  wardId: string | null;
  enabled: boolean;
}

interface StationMetric {
  stationId: string;
  reading: Reading | null;
  reason?: string;
}

export interface Overview {
  stations: Station[];
  stationMetrics: StationMetric[];
  coverage: {
    seedStationCount: number;
    enabledStationCount: number | null;
    t0: string | null;
    windowStart?: string;
    windowEnd?: string;
  };
}

export interface HistoryPoint {
  periodStart: string;
  periodEnd: string;
  reading: Reading | null;
  reason?: string;
}

type ObjectValue = Record<string, unknown>;

function object(value: unknown): value is ObjectValue {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function number(value: unknown): value is number {
  return typeof value === 'number' && Number.isFinite(value);
}

function text(value: unknown): value is string {
  return typeof value === 'string' && value.length > 0;
}

function time(value: unknown): value is string {
  return text(value) && value.endsWith('Z') && Number.isFinite(Date.parse(value));
}

function reading(value: unknown): value is Reading {
  return object(value) && value.dataset === 'LIVE' &&
    (value.value === null || number(value.value)) && text(value.unit) &&
    (value.measuredAt === null || time(value.measuredAt)) &&
    (value.quality === 'VALID' || value.quality === 'STALE' || value.quality === 'INVALID' || value.quality === 'MISSING') &&
    (value.coverageFraction === undefined || (number(value.coverageFraction) && value.coverageFraction >= 0 && value.coverageFraction <= 1)) &&
    (value.reason === undefined || text(value.reason)) &&
    (value.periodStart === undefined || time(value.periodStart)) &&
    (value.periodEnd === undefined || time(value.periodEnd)) &&
    (value.category === undefined || text(value.category)) &&
    (value.dominantPollutant === undefined || text(value.dominantPollutant));
}

function station(value: unknown): value is Station {
  return object(value) && value.dataset === 'LIVE' && text(value.id) && text(value.name) &&
    (value.latitude === null || number(value.latitude)) &&
    (value.longitude === null || number(value.longitude)) &&
    typeof value.coordinateSource === 'string' && text(value.mappingStatus) && text(value.inventoryStatus) &&
    (value.wardId === null || text(value.wardId)) && typeof value.enabled === 'boolean';
}

function decodeOverview(value: unknown, metric: PublicMetric): Overview {
  if (!object(value) || value.dataset !== 'LIVE' || !object(value.coverage) ||
    !number(value.coverage.seedStationCount) ||
    !(value.coverage.enabledStationCount === null || number(value.coverage.enabledStationCount)) ||
    !(value.coverage.t0 === null || time(value.coverage.t0)) ||
    !(value.coverage.windowStart === undefined || time(value.coverage.windowStart)) ||
    !(value.coverage.windowEnd === undefined || time(value.coverage.windowEnd)) ||
    !Array.isArray(value.stations) || !value.stations.every(station) ||
    !Array.isArray(value.stationMetrics) || !value.stationMetrics.every((item: unknown) =>
      object(item) && text(item.stationId) && (item.reason === undefined || text(item.reason)) &&
      (item.reading === null || (object(item.reading) && item.reading.metric === metric && reading(item.reading)))
    )
  ) {
    throw new Error('The API returned an invalid overview.');
  }
  return value as unknown as Overview;
}

function decodeHistory(value: unknown, stationId: string, metric: PublicMetric): HistoryPoint[] {
  if (!object(value) || value.dataset !== 'LIVE' || value.stationId !== stationId || value.metric !== metric ||
    !Array.isArray(value.points) || !value.points.every((item: unknown) =>
      object(item) && time(item.periodStart) && time(item.periodEnd) &&
      (item.reason === undefined || text(item.reason)) &&
      (item.reading === null || (object(item.reading) && item.reading.metric === metric && reading(item.reading)))
    )
  ) {
    throw new Error('The API returned invalid station history.');
  }
  return value.points as HistoryPoint[];
}

async function request(path: string, parameters: Record<string, string>, signal: AbortSignal): Promise<unknown> {
  const response = await fetch(`/api/v1/public${path}?${new URLSearchParams({ dataset: 'LIVE', ...parameters })}`, {
    signal: AbortSignal.any([signal, AbortSignal.timeout(8000)]),
    headers: { Accept: 'application/json' },
  });
  if (!response.ok) {
    const requestID = response.headers.get('X-Request-ID');
    const detail = response.status === 503 ? 'Public data is temporarily unavailable.'
      : `The data request failed (HTTP ${response.status}).`;
    throw new Error(requestID ? `${detail} Request ID: ${requestID}` : detail);
  }
  return response.json();
}

export async function getOverview(metric: PublicMetric, window: PublicWindow, signal: AbortSignal) {
  return decodeOverview(await request('/overview', { metric, window }, signal), metric);
}

export async function getHistory(stationId: string, metric: Exclude<PublicMetric, 'aqi'>,
  from: string, to: string, signal: AbortSignal) {
  const body = await request(`/stations/${encodeURIComponent(stationId)}/readings`, { metric, from, to }, signal);
  return decodeHistory(body, stationId, metric);
}

export const istDateTime = new Intl.DateTimeFormat('en-IN', {
  dateStyle: 'medium', timeStyle: 'short', timeZone: 'Asia/Kolkata',
});

export function formatTime(value: string | null | undefined) {
  return value ? `${istDateTime.format(new Date(value))} IST` : 'Unavailable';
}

export function formatReading(value: Reading | null | undefined) {
  if (value == null || value.value == null || (value.quality !== 'VALID' && value.quality !== 'STALE')) {
    return 'Unavailable';
  }
  const units: Record<string, string> = { 'ug/m3': 'µg/m³', degC: '°C', percent: '%', deg: '°', index: '' };
  const unit = units[value.unit] ?? value.unit;
  return `${new Intl.NumberFormat('en-IN', { maximumFractionDigits: 2 }).format(value.value)}${unit ? ` ${unit}` : ''}`;
}

export function reasonLabel(reason: string | undefined) {
  const labels: Record<string, string> = {
    METADATA_PENDING: 'Station or sensor verification pending',
    METHOD_NOT_APPROVED: 'AQI method awaiting approval',
    INSUFFICIENT_HISTORY: 'Collection started after this window began',
    INSUFFICIENT_COVERAGE: 'Insufficient measured coverage',
    RECOMPUTATION_PENDING: 'Recomputing after a source update',
    NO_DATA: 'No reading for this window',
    PARTIAL_COVERAGE: 'Partial coverage',
    STALE: 'Stale reading',
  };
  return reason ? labels[reason] || 'Check data quality' : '';
}
