import { describe, expect, test } from 'bun:test';
import { BAND_COLOURS, bandFor, legendFor, NO_DATA_COLOUR, UNBANDED_COLOUR } from './bands';
import type { Reading } from './public';

const reading = (value: number | null, quality: Reading['quality'] = 'VALID'): Reading =>
  ({ value, unit: 'ug/m3', measuredAt: '2026-12-23T04:15:00Z', quality });

describe('bandFor', () => {
  test('places PM2.5 values on the CPCB category boundaries', () => {
    expect(bandFor('pm25', reading(30))?.label).toBe('Good');
    expect(bandFor('pm25', reading(30.5))?.label).toBe('Satisfactory');
    expect(bandFor('pm25', reading(61.5))?.label).toBe('Moderate');
    expect(bandFor('pm25', reading(251))?.label).toBe('Severe');
    expect(bandFor('pm25', reading(251))?.colour).toBe(BAND_COLOURS[5]);
  });

  test('converts CO thresholds to µg/m³', () => {
    expect(bandFor('co', reading(900))?.label).toBe('Good');
    expect(bandFor('co', reading(1500))?.label).toBe('Satisfactory');
  });

  test('keeps stale readings coloured but drops missing ones', () => {
    expect(bandFor('pm10', reading(40, 'STALE'))?.label).toBe('Good');
    expect(bandFor('pm10', reading(null))).toBeNull();
    expect(bandFor('pm10', reading(40, 'MISSING'))).toBeNull();
    expect(bandFor('pm10', null)).toBeNull();
    expect(NO_DATA_COLOUR).not.toBe(BAND_COLOURS[0]);
  });

  test('uses one neutral colour for metrics without bands', () => {
    expect(bandFor('temperature', reading(24))).toEqual({ label: 'Measured', colour: UNBANDED_COLOUR });
    expect(legendFor('temperature')).toEqual([]);
  });
});

test('legend ranges cover every category', () => {
  expect(legendFor('pm25').map(row => row.range)).toEqual(['0–30', '30–60', '60–90', '90–120', '120–250', '> 250']);
});

test('AQI uses the official index categories without a unit', () => {
  const index = (value: number): Reading => ({ value, unit: 'index', measuredAt: null, quality: 'VALID' });
  expect(bandFor('aqi', index(50))?.label).toBe('Good');
  expect(bandFor('aqi', index(150))?.label).toBe('Moderate');
  expect(bandFor('aqi', index(450))?.label).toBe('Severe');
  expect(legendFor('aqi').at(-1)?.range).toBe('> 400');
});
