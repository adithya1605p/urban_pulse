import type { PublicMetric, Reading } from './public';

// Indicative concentration bands from the CPCB National AQI breakpoints
// (upper bound of each category, µg/m³; CO converted from mg/m³). They colour
// the map only: hourly averages are not the official index, so single
// pollutants are labelled "indicative"; the AQI metric uses the index bands.
export const BAND_LABELS = ['Good', 'Satisfactory', 'Moderate', 'Poor', 'Very poor', 'Severe'] as const;
export const BAND_COLOURS = ['#2e7d32', '#8bc34a', '#fbc02d', '#f57c00', '#d32f2f', '#7b1f1f'] as const;
export const NO_DATA_COLOUR = '#9e9e9e';
export const UNBANDED_COLOUR = '#1e88e5';

const UPPER_BOUNDS: Partial<Record<PublicMetric, readonly number[]>> = {
  aqi: [50, 100, 200, 300, 400],
  pm25: [30, 60, 90, 120, 250],
  pm10: [50, 100, 250, 350, 430],
  no2: [40, 80, 180, 280, 400],
  o3: [50, 100, 168, 208, 748],
  so2: [40, 80, 380, 800, 1600],
  co: [1000, 2000, 10000, 17000, 34000],
};

export interface Band {
  label: string;
  colour: string;
}

export function hasBands(metric: PublicMetric) {
  return UPPER_BOUNDS[metric] !== undefined;
}

/** Returns the band for a reading, or null when there is no usable value. */
export function bandFor(metric: PublicMetric, reading: Reading | null | undefined): Band | null {
  if (!reading || reading.value === null || (reading.quality !== 'VALID' && reading.quality !== 'STALE')) {
    return null;
  }
  const bounds = UPPER_BOUNDS[metric];
  if (!bounds) return { label: 'Measured', colour: UNBANDED_COLOUR };
  const index = bounds.findIndex(bound => reading.value! <= bound);
  const category = index === -1 ? bounds.length : index;
  return { label: BAND_LABELS[category], colour: BAND_COLOURS[category] };
}

/** Unit shown in the legend: AQI is a unitless index. */
export function legendUnit(metric: PublicMetric) {
  return metric === 'aqi' ? '' : ' µg/m³';
}

/** The legend rows for a metric, e.g. "0–30", "31–60" … "> 250". */
export function legendFor(metric: PublicMetric): { label: string; colour: string; range: string }[] {
  const bounds = UPPER_BOUNDS[metric];
  if (!bounds) return [];
  return BAND_LABELS.map((label, index) => ({
    label,
    colour: BAND_COLOURS[index],
    range: index === 0 ? `0–${bounds[0]}` : index === bounds.length ? `> ${bounds[index - 1]}` : `${bounds[index - 1]}–${bounds[index]}`,
  }));
}
