import {
  AqiBand,
  MetricKey,
  OperatorAlert,
  SeriesPoint,
  SimulationRun,
  Station,
  Subscriber,
  TimeWindow,
  WardSummary,
} from '../types';

export function getAqiBand(aqi: number | null): AqiBand {
  if (aqi === null) return 'Missing';
  if (aqi <= 50) return 'Good';
  if (aqi <= 100) return 'Satisfactory';
  if (aqi <= 200) return 'Moderate';
  if (aqi <= 300) return 'Poor';
  if (aqi <= 400) return 'Very Poor';
  return 'Severe';
}

export function getAqiColors(band: AqiBand): {
  bg: string;
  text: string;
  hex: string;
  onHex: string;
} {
  switch (band) {
    case 'Good':
      return { bg: 'bg-aqi-good', text: 'text-on-aqi-good', hex: '#18864B', onHex: '#FFFFFF' };
    case 'Satisfactory':
      return { bg: 'bg-aqi-satisfactory', text: 'text-on-aqi-satisfactory', hex: '#92C957', onHex: '#102C35' };
    case 'Moderate':
      return { bg: 'bg-aqi-moderate', text: 'text-on-aqi-moderate', hex: '#F0D14F', onHex: '#102C35' };
    case 'Poor':
      return { bg: 'bg-aqi-poor', text: 'text-on-aqi-poor', hex: '#EA8C36', onHex: '#102C35' };
    case 'Very Poor':
      return { bg: 'bg-aqi-very-poor', text: 'text-on-aqi-very-poor', hex: '#C33E35', onHex: '#FFFFFF' };
    case 'Severe':
      return { bg: 'bg-aqi-severe', text: 'text-on-aqi-severe', hex: '#762B38', onHex: '#FFFFFF' };
    case 'Missing':
    default:
      return { bg: 'bg-aqi-unavailable', text: 'text-on-aqi-unavailable', hex: '#B7C2C6', onHex: '#102C35' };
  }
}

export const METRIC_META: Record<
  MetricKey,
  { label: string; shortLabel: string; unit: string; maxChart: number }
> = {
  aqi: { label: 'Indian AQI', shortLabel: 'AQI', unit: 'AQI', maxChart: 350 },
  pm25: { label: 'PM2.5 (µg/m³)', shortLabel: 'PM2.5', unit: 'µg/m³', maxChart: 200 },
  pm10: { label: 'PM10 (µg/m³)', shortLabel: 'PM10', unit: 'µg/m³', maxChart: 320 },
  temp: { label: 'Temperature (°C)', shortLabel: 'Temp', unit: '°C', maxChart: 42 },
};

function buildSeries(
  aqi: number | null,
  pm25: number | null,
  pm10: number | null,
  temp: number | null,
  status: 'Active' | 'Stale' | 'Offline',
  gapIndices: number[] = []
): Record<TimeWindow, SeriesPoint[]> {
  if (status === 'Offline' || aqi === null) {
    const empty = (labels: string[]): SeriesPoint[] =>
      labels.map((label) => ({
        label,
        aqi: null,
        pm25: null,
        pm10: null,
        temp: null,
        status: 'Unavailable',
      }));
    return {
      '1h': empty(['09:15', '09:30', '09:45', '10:00', '10:15']),
      '6h': empty(['04:00', '05:00', '06:00', '07:00', '08:00', '09:00', '10:00']),
      '24h': empty(['10:00', '14:00', '18:00', '22:00', '02:00', '04:00', '06:00', '08:00', '10:00']),
      '7d': empty(['16 Dec', '17 Dec', '18 Dec', '19 Dec', '20 Dec', '21 Dec', '22 Dec']),
    };
  }

  const point = (
    label: string,
    factor: number,
    tempDelta: number,
    isGap: boolean
  ): SeriesPoint => {
    if (isGap) {
      return {
        label,
        aqi: null,
        pm25: null,
        pm10: null,
        temp: null,
        status: 'Unavailable',
      };
    }
    return {
      label,
      aqi: Math.max(18, Math.round(aqi * factor)),
      pm25: pm25 !== null ? Math.max(8, Math.round(pm25 * factor)) : null,
      pm10: pm10 !== null ? Math.max(15, Math.round(pm10 * factor)) : null,
      temp: temp !== null ? Number((temp + tempDelta).toFixed(1)) : null,
      status: status === 'Stale' ? 'Stale' : 'Observed',
    };
  };

  const labels24 = ['10:00', '13:00', '16:00', '19:00', '00:00', '03:00', '04:00', '06:00', '08:00', '10:00'];
  const factors24 = [0.71, 0.77, 0.65, 0.58, 0.74, 0.79, 0.81, 0.86, 0.97, 1.0];
  const temps24 = [-0.4, 2.8, 3.4, 0.8, -3.9, -5.2, -5.5, -4.4, -2.0, 0.0];

  const labels1h = ['09:15', '09:30', '09:45', '10:00', '10:15'];
  const factors1h = [0.95, 0.97, 0.98, 1.0, 1.0];
  const temps1h = [-0.5, -0.3, -0.1, 0.0, 0.1];

  const labels6h = ['04:00', '05:00', '06:00', '07:00', '08:00', '09:00', '10:00'];
  const factors6h = [0.76, 0.8, 0.85, 0.91, 0.95, 0.98, 1.0];
  const temps6h = [-5.4, -5.1, -4.2, -3.0, -1.8, -0.7, 0.0];

  const labels7d = ['16 Dec', '17 Dec', '18 Dec', '19 Dec', '20 Dec', '21 Dec', '22 Dec'];
  const factors7d = [0.84, 0.91, 0.78, 0.88, 0.95, 0.93, 1.0];
  const temps7d = [-0.8, -0.2, 0.4, 0.1, -0.5, 0.3, 0.0];

  return {
    '1h': labels1h.map((l, i) => point(l, factors1h[i], temps1h[i], status === 'Stale' && i >= 3)),
    '6h': labels6h.map((l, i) => point(l, factors6h[i], temps6h[i], gapIndices.includes(5) && i === 1)),
    '24h': labels24.map((l, i) =>
      point(l, factors24[i], temps24[i], gapIndices.includes(i) || (status === 'Stale' && i >= 8))
    ),
    '7d': labels7d.map((l, i) => point(l, factors7d[i], temps7d[i], gapIndices.length > 0 && i === 2)),
  };
}

export const INITIAL_STATIONS: Station[] = [
  {
    id: 'sanathnagar',
    code: 'OAQ:5647',
    name: 'Sanathnagar',
    shortName: 'Sanathnagar',
    ward: 'Sanathnagar',
    zone: 'Central Industrial Corridor',
    status: 'Active',
    aqi: 234,
    pm25: 102,
    pm10: 168,
    no2: 48,
    temp: 29.4,
    humidity: 54,
    tvHumidityMissing: true,
    lastMeasuredIst: '10:00 IST',
    mapX: 335,
    mapY: 165,
    mobileX: 150,
    mobileY: 108,
    hasAdvisory: true,
    advisoryText:
      'Poor air quality (234 AQI). Sensitive groups should limit prolonged outdoor exertion.',
    coordinates: '17.4563° N, 78.4439° E',
    lat: 17.4563,
    lng: 78.4439,
    labelAnchor: 'top',
    series: buildSeries(234, 102, 168, 29.4, 'Active', [5, 6]),
  },
  {
    id: 'bollaram',
    code: 'OAQ:5649',
    name: 'Bollaram Industrial',
    shortName: 'Bollaram',
    ward: 'Patancheru',
    zone: 'North-West Industrial',
    status: 'Active',
    aqi: 312,
    pm25: 138,
    pm10: 244,
    no2: 66,
    temp: 30.1,
    humidity: 48,
    lastMeasuredIst: '10:00 IST',
    mapX: 265,
    mapY: 92,
    mobileX: 115,
    mobileY: 62,
    coordinates: '17.5409° N, 78.3489° E',
    lat: 17.5409,
    lng: 78.3489,
    labelAnchor: 'top',
    series: buildSeries(312, 138, 244, 30.1, 'Active'),
  },
  {
    id: 'pashamylaram',
    code: 'OAQ:5652',
    name: 'Pashamylaram',
    shortName: 'Pashamylaram',
    ward: 'Sangareddy',
    zone: 'West Outer Ring',
    status: 'Active',
    aqi: 188,
    pm25: 84,
    pm10: 146,
    no2: 39,
    temp: 28.9,
    humidity: 51,
    lastMeasuredIst: '10:00 IST',
    mapX: 155,
    mapY: 145,
    mobileX: 72,
    mobileY: 96,
    coordinates: '17.5317° N, 78.2189° E',
    lat: 17.5317,
    lng: 78.2189,
    labelAnchor: 'bottom',
    series: buildSeries(188, 84, 146, 28.9, 'Active'),
  },
  {
    id: 'zoopark',
    code: 'OAQ:5644',
    name: 'Zoo Park',
    shortName: 'Zoo Park',
    ward: 'Bahadurpura',
    zone: 'South Central',
    status: 'Active',
    aqi: 162,
    pm25: 76,
    pm10: 132,
    no2: 34,
    temp: 29.8,
    humidity: 57,
    lastMeasuredIst: '10:00 IST',
    mapX: 385,
    mapY: 295,
    mobileX: 178,
    mobileY: 198,
    coordinates: '17.3496° N, 78.4514° E',
    lat: 17.3496,
    lng: 78.4514,
    labelAnchor: 'bottom',
    series: buildSeries(162, 76, 132, 29.8, 'Active', [4]),
  },
  {
    id: 'nacharam',
    code: 'OAQ:344108',
    name: 'Nacharam',
    shortName: 'Nacharam',
    ward: 'Uppal',
    zone: 'East Industrial',
    status: 'Stale',
    aqi: 145,
    pm25: 68,
    pm10: 121,
    no2: 29,
    temp: 28.2,
    humidity: 60,
    lastMeasuredIst: '07:30 IST',
    mapX: 525,
    mapY: 215,
    mobileX: 235,
    mobileY: 148,
    coordinates: '17.4334° N, 78.5540° E',
    lat: 17.4334,
    lng: 78.554,
    labelAnchor: 'right',
    series: buildSeries(145, 68, 121, 28.2, 'Stale', [7, 8, 9]),
  },
  {
    id: 'somajiguda',
    code: 'OAQ:344112',
    name: 'Somajiguda',
    shortName: 'Somajiguda',
    ward: 'Khairatabad',
    zone: 'Central Urban',
    status: 'Active',
    aqi: 118,
    pm25: 59,
    pm10: 108,
    no2: 31,
    temp: 29.2,
    humidity: 55,
    lastMeasuredIst: '10:00 IST',
    mapX: 362,
    mapY: 198,
    mobileX: 162,
    mobileY: 132,
    coordinates: '17.4239° N, 78.4570° E',
    lat: 17.4239,
    lng: 78.457,
    labelAnchor: 'right',
    series: buildSeries(118, 59, 108, 29.2, 'Active'),
  },
  {
    id: 'malakpet',
    code: 'OAQ:344115',
    name: 'New Malakpet',
    shortName: 'Malakpet',
    ward: 'Malakpet',
    zone: 'East Central',
    status: 'Active',
    aqi: 96,
    pm25: 44,
    pm10: 88,
    no2: 25,
    temp: 29.5,
    humidity: 56,
    lastMeasuredIst: '10:00 IST',
    mapX: 455,
    mapY: 268,
    mobileX: 212,
    mobileY: 178,
    coordinates: '17.3728° N, 78.4986° E',
    lat: 17.3728,
    lng: 78.4986,
    labelAnchor: 'right',
    series: buildSeries(96, 44, 88, 29.5, 'Active'),
  },
  {
    id: 'kapra',
    code: 'OAQ:344103',
    name: 'ECIL Kapra',
    shortName: 'ECIL Kapra',
    ward: 'Kapra',
    zone: 'North-East Residential',
    status: 'Active',
    aqi: 84,
    pm25: 38,
    pm10: 76,
    no2: 22,
    temp: 28.6,
    humidity: 58,
    lastMeasuredIst: '10:00 IST',
    mapX: 565,
    mapY: 142,
    mobileX: 260,
    mobileY: 92,
    coordinates: '17.4795° N, 78.5718° E',
    lat: 17.4795,
    lng: 78.5718,
    labelAnchor: 'top',
    series: buildSeries(84, 38, 76, 28.6, 'Active'),
  },
  {
    id: 'jubileehills',
    code: 'OAQ:344118',
    name: 'Jubilee Hills',
    shortName: 'Jubilee Hills',
    ward: 'Jubilee Hills',
    zone: 'West Urban',
    status: 'Active',
    aqi: 72,
    pm25: 31,
    pm10: 66,
    no2: 19,
    temp: 28.4,
    humidity: 55,
    lastMeasuredIst: '10:00 IST',
    mapX: 305,
    mapY: 218,
    mobileX: 132,
    mobileY: 144,
    coordinates: '17.4319° N, 78.4094° E',
    lat: 17.4319,
    lng: 78.4094,
    labelAnchor: 'left',
    series: buildSeries(72, 31, 66, 28.4, 'Active'),
  },
  {
    id: 'hcu',
    code: 'OAQ:5648',
    name: 'Central University',
    shortName: 'Central Univ.',
    ward: 'Serilingampally',
    zone: 'West Green Belt',
    status: 'Active',
    aqi: 46,
    pm25: 19,
    pm10: 42,
    no2: 12,
    temp: 27.6,
    humidity: 62,
    lastMeasuredIst: '10:00 IST',
    mapX: 215,
    mapY: 232,
    mobileX: 92,
    mobileY: 155,
    coordinates: '17.4569° N, 78.3264° E',
    lat: 17.4569,
    lng: 78.3264,
    labelAnchor: 'left',
    series: buildSeries(46, 19, 42, 27.6, 'Active'),
  },
  {
    id: 'icrisat',
    code: 'OAQ:5651',
    name: 'ICRISAT Patancheru',
    shortName: 'ICRISAT',
    ward: 'Patancheru',
    zone: 'North-West Research Campus',
    status: 'Stale',
    aqi: 49,
    pm25: 21,
    pm10: 45,
    no2: 14,
    temp: 27.8,
    humidity: 61,
    lastMeasuredIst: '08:15 IST',
    mapX: 192,
    mapY: 120,
    mobileX: 92,
    mobileY: 82,
    coordinates: '17.5111° N, 78.2752° E',
    lat: 17.5111,
    lng: 78.2752,
    labelAnchor: 'top',
    series: buildSeries(49, 21, 45, 27.8, 'Stale', [8, 9]),
  },
  {
    id: 'kokapet',
    code: 'OAQ:344120',
    name: 'Kokapet',
    shortName: 'Kokapet',
    ward: 'Rajendranagar',
    zone: 'South-West Expansion',
    status: 'Offline',
    aqi: null,
    pm25: null,
    pm10: null,
    no2: null,
    temp: null,
    humidity: null,
    lastMeasuredIst: '02:15 IST',
    mapX: 228,
    mapY: 285,
    mobileX: 105,
    mobileY: 195,
    coordinates: '17.3850° N, 78.3340° E',
    lat: 17.385,
    lng: 78.334,
    labelAnchor: 'bottom',
    series: buildSeries(null, null, null, null, 'Offline'),
  },
  {
    id: 'kompally',
    code: 'OAQ:344122',
    name: 'Kompally',
    shortName: 'Kompally',
    ward: 'Quthbullapur',
    zone: 'North Residential',
    status: 'Offline',
    aqi: null,
    pm25: null,
    pm10: null,
    no2: null,
    temp: null,
    humidity: null,
    lastMeasuredIst: '01:00 IST',
    mapX: 415,
    mapY: 82,
    mobileX: 190,
    mobileY: 56,
    coordinates: '17.5351° N, 78.4864° E',
    lat: 17.5351,
    lng: 78.4864,
    labelAnchor: 'right',
    series: buildSeries(null, null, null, null, 'Offline'),
  },
  {
    id: 'rcpuram',
    code: 'OAQ:344125',
    name: 'Ramachandrapuram',
    shortName: 'RC Puram',
    ward: 'RC Puram',
    zone: 'West Industrial',
    status: 'Offline',
    aqi: null,
    pm25: null,
    pm10: null,
    no2: null,
    temp: null,
    humidity: null,
    lastMeasuredIst: '00:45 IST',
    mapX: 140,
    mapY: 198,
    mobileX: 60,
    mobileY: 132,
    coordinates: '17.5097° N, 78.2994° E',
    lat: 17.5097,
    lng: 78.2994,
    labelAnchor: 'bottom',
    series: buildSeries(null, null, null, null, 'Offline'),
  },
];

export const WARDS_DATA: WardSummary[] = [
  {
    id: 'w-sanathnagar',
    wardNo: 100,
    name: 'Sanathnagar',
    circle: 'Circle 18 · Kukatpally Zone',
    stationIds: ['sanathnagar'],
    populationEst: '74,200',
    coverageStatus: 'Monitored',
    notes: 'Active public advisory due to sustained Poor band PM2.5 readings.',
  },
  {
    id: 'w-kapra',
    wardNo: 1,
    name: 'Kapra',
    circle: 'Circle 1 · LB Nagar Zone',
    stationIds: ['kapra'],
    populationEst: '68,500',
    coverageStatus: 'Monitored',
    notes: 'Primary assigned ward for operator notifications and DEMO simulation replay.',
  },
  {
    id: 'w-khairatabad',
    wardNo: 91,
    name: 'Khairatabad',
    circle: 'Circle 17 · Khairatabad Zone',
    stationIds: ['somajiguda'],
    populationEst: '59,800',
    coverageStatus: 'Monitored',
    notes: 'High commuter corridor near Hussain Sagar western shoreline.',
  },
  {
    id: 'w-jubileehills',
    wardNo: 95,
    name: 'Jubilee Hills',
    circle: 'Circle 18 · Khairatabad Zone',
    stationIds: ['jubileehills'],
    populationEst: '62,100',
    coverageStatus: 'Monitored',
    notes: 'Consistent Satisfactory readings with low NO₂ variance.',
  },
  {
    id: 'w-malakpet',
    wardNo: 26,
    name: 'Malakpet',
    circle: 'Circle 6 · Charminar Zone',
    stationIds: ['malakpet'],
    populationEst: '54,400',
    coverageStatus: 'Monitored',
    notes: 'Musi river south bank arterial monitoring site.',
  },
  {
    id: 'w-bahadurpura',
    wardNo: 52,
    name: 'Bahadurpura',
    circle: 'Circle 11 · Charminar Zone',
    stationIds: ['zoopark'],
    populationEst: '71,300',
    coverageStatus: 'Monitored',
    notes: 'Intermittent late-night telemetry dropout around 00:00 IST.',
  },
  {
    id: 'w-uppal',
    wardNo: 7,
    name: 'Uppal',
    circle: 'Circle 2 · LB Nagar Zone',
    stationIds: ['nacharam'],
    populationEst: '66,900',
    coverageStatus: 'Partial',
    notes: 'Nacharam feed stale since 07:30 IST; values marked as stale.',
  },
  {
    id: 'w-serilingampally',
    wardNo: 106,
    name: 'Serilingampally',
    circle: 'Circle 20 · Serilingampally Zone',
    stationIds: ['hcu'],
    populationEst: '81,400',
    coverageStatus: 'Monitored',
    notes: 'Green belt campus baseline station consistently in Good band.',
  },
];

export const INITIAL_ALERTS: OperatorAlert[] = [
  {
    id: 'ALT-KAP-2041',
    stationId: 'kapra',
    stationName: 'ECIL Kapra',
    stationCode: 'OAQ:344103',
    ward: 'Kapra',
    severity: 'Critical Breach',
    dataset: 'LIVE',
    status: 'Active',
    metric: 'PM2.5',
    observed: '118 µg/m³',
    threshold: '90 µg/m³',
    detectedIst: '09:42 IST',
    note: 'Acknowledging logs review; environmental condition remains active.',
  },
  {
    id: 'ALT-KAP-2038',
    stationId: 'kapra',
    stationName: 'ECIL Kapra',
    stationCode: 'OAQ:344103',
    ward: 'Kapra',
    severity: 'Elevated Warning',
    dataset: 'LIVE',
    status: 'Active',
    metric: 'PM10 Particulate',
    observed: '158 µg/m³',
    threshold: '150 µg/m³',
    detectedIst: '08:55 IST',
    note: 'Note: Acknowledging this alert logs operator review and does not resolve the underlying environmental condition.',
  },
  {
    id: 'ALT-KAP-1992',
    stationId: 'kapra',
    stationName: 'ECIL Kapra',
    stationCode: 'OAQ:344103',
    ward: 'Kapra',
    severity: 'Elevated Warning',
    dataset: 'LIVE',
    status: 'Resolved',
    metric: 'PM2.5',
    observed: '96 µg/m³',
    threshold: '90 µg/m³',
    detectedIst: '05:10 IST',
    resolvedAtIst: '06:45 IST',
    acknowledgedAtIst: '05:22 IST',
    acknowledgedBy: 'Ward Operator (Kapra)',
    note: 'Reading dropped below 90 µg/m³ for two consecutive hourly intervals.',
  },
  {
    id: 'DEMO-ALT-KAP-902',
    stationId: 'kapra',
    stationName: 'ECIL Kapra',
    stationCode: 'OAQ:344103',
    ward: 'Kapra',
    severity: 'Critical Breach',
    dataset: 'DEMO',
    status: 'Active',
    metric: 'PM2.5 (Synthetic)',
    observed: '142 µg/m³',
    threshold: '90 µg/m³',
    detectedIst: '10:08 IST',
    linkedRunId: 'SIM-20261222-0418',
    note: 'Synthetic replay alert isolated in DEMO store. Does not impact LIVE KPIs.',
  },
];

export const INITIAL_SUBSCRIBERS: Subscriber[] = [
  {
    id: 'sub-1',
    maskedTarget: 'w***r.kapra@ghmc.gov.in',
    channel: 'Email',
    ward: 'Kapra',
    confirmed: true,
    enabled: true,
  },
  {
    id: 'sub-2',
    maskedTarget: '+91 ••••• •4821',
    channel: 'SMS',
    ward: 'Kapra',
    confirmed: true,
    enabled: true,
  },
  {
    id: 'sub-3',
    maskedTarget: 'e***o.zone1@ghmc.gov.in',
    channel: 'Email',
    ward: 'Kapra',
    confirmed: true,
    enabled: false,
  },
];

export const INITIAL_SIMULATION_RUN: SimulationRun = {
  id: 'SIM-20261222-0418',
  scenario: 'POLLUTION_SPIKE',
  stationId: 'kapra',
  stationLabel: 'ECIL Kapra · OAQ:344103',
  metrics: ['PM2.5 (µg/m³)', 'PM10 (µg/m³)'],
  durationMinutes: 5,
  phase: 'COMPLETED',
  windowIst: '10:05 – 10:10 IST',
  samplesIngested: 5,
  totalSamples: 5,
  linkedAlertId: 'DEMO-ALT-KAP-902',
  linkedAlertStation: 'ECIL Kapra',
  snsRequested: false,
  snsStatus: 'NOT_REQUESTED',
  createdAtIst: '10:10 IST',
};

export const CPCB_BREAKPOINTS = [
  {
    band: 'Good' as AqiBand,
    range: '0–50',
    pm25: '0–30',
    pm10: '0–50',
    no2: '0–40',
    impact: 'Minimal impact on public health.',
  },
  {
    band: 'Satisfactory' as AqiBand,
    range: '51–100',
    pm25: '31–60',
    pm10: '51–100',
    no2: '41–80',
    impact: 'Minor breathing discomfort to sensitive people.',
  },
  {
    band: 'Moderate' as AqiBand,
    range: '101–200',
    pm25: '61–90',
    pm10: '101–250',
    no2: '81–180',
    impact: 'Breathing discomfort to people with lung disease, asthma, or heart disease.',
  },
  {
    band: 'Poor' as AqiBand,
    range: '201–300',
    pm25: '91–120',
    pm10: '251–350',
    no2: '181–280',
    impact: 'Breathing discomfort to most people on prolonged exposure.',
  },
  {
    band: 'Very Poor' as AqiBand,
    range: '301–400',
    pm25: '121–250',
    pm10: '351–430',
    no2: '281–400',
    impact: 'Respiratory illness on prolonged exposure; pronounced in sensitive groups.',
  },
  {
    band: 'Severe' as AqiBand,
    range: '401–500+',
    pm25: '250+',
    pm10: '430+',
    no2: '400+',
    impact: 'Affects healthy people and seriously impacts those with existing conditions.',
  },
];

export function formatMetricValue(station: Station, metric: MetricKey): string {
  const val = station[metric];
  if (val === null || val === undefined) return '— Unavailable';
  if (metric === 'aqi') return `${val} AQI`;
  if (metric === 'temp') return `${val.toFixed(1)} °C`;
  return `${val} µg/m³`;
}

export function formatShortMarkerValue(station: Station, metric: MetricKey): string {
  const val = station[metric];
  if (val === null || val === undefined) return '—';
  if (metric === 'temp') return `${val.toFixed(0)}°`;
  return `${val}`;
}

export function getCurrentIstString(): string {
  try {
    const formatted = new Intl.DateTimeFormat('en-IN', {
      timeZone: 'Asia/Kolkata',
      hour: '2-digit',
      minute: '2-digit',
      hour12: false,
    }).format(new Date());
    return `${formatted} IST`;
  } catch {
    return '10:15 IST';
  }
}

export function advanceIstMinutes(baseHour: number, baseMinute: number, addedMinutes: number): string {
  const total = (baseHour * 60 + baseMinute + addedMinutes) % (24 * 60);
  const hh = String(Math.floor(total / 60)).padStart(2, '0');
  const mm = String(total % 60).padStart(2, '0');
  return `${hh}:${mm} IST`;
}

/**
 * Simulates one realistic environmental telemetry tick around each active station's baseline.
 * Stale and Offline stations remain frozen/unavailable for strict data honesty.
 */
export function simulateStationsTick(
  stations: Station[],
  tick: number,
  istTime: string
): Station[] {
  return stations.map((st, idx) => {
    if (st.status !== 'Active' || st.aqi === null) return st;
    const base = INITIAL_STATIONS[idx];
    if (!base || base.aqi === null || base.pm25 === null || base.pm10 === null || base.temp === null || base.humidity === null) {
      return st;
    }

    // Smooth deterministic-feeling wave + gentle jitter so indices visibly move without chaos
    const phase = tick * 0.72 + idx * 1.15;
    const wave = Math.sin(phase) * 0.65 + Math.cos(phase * 0.45) * 0.35;
    const aqiDelta = Math.round(wave * (base.aqi > 180 ? 18 : base.aqi > 90 ? 11 : 6));
    const nextAqi = Math.max(24, Math.min(440, base.aqi + aqiDelta));
    const ratio = nextAqi / base.aqi;
    const nextPm25 = Math.max(10, Math.round(base.pm25 * ratio));
    const nextPm10 = Math.max(20, Math.round(base.pm10 * (0.96 + (ratio - 1) * 0.85 + 0.04)));
    const nextTemp = Number((base.temp + Math.sin(tick * 0.25 + idx) * 0.4).toFixed(1));
    const nextHumidity = Math.max(30, Math.min(90, Math.round(base.humidity - Math.sin(tick * 0.25 + idx) * 2)));

    const updateLatestPoint = (arr: SeriesPoint[]): SeriesPoint[] => {
      if (arr.length === 0) return arr;
      const last = arr[arr.length - 1];
      if (last.status === 'Unavailable') return arr;
      const copy = [...arr];
      copy[copy.length - 1] = {
        ...last,
        aqi: nextAqi,
        pm25: nextPm25,
        pm10: nextPm10,
        temp: nextTemp,
      };
      return copy;
    };

    const nextBand = getAqiBand(nextAqi);
    return {
      ...st,
      aqi: nextAqi,
      pm25: nextPm25,
      pm10: nextPm10,
      temp: nextTemp,
      humidity: nextHumidity,
      lastMeasuredIst: istTime,
      advisoryText: st.hasAdvisory
        ? `${nextBand} air quality (${nextAqi} AQI). Sensitive groups should limit prolonged outdoor exertion.`
        : st.advisoryText,
      series: {
        '1h': updateLatestPoint(st.series['1h']),
        '6h': updateLatestPoint(st.series['6h']),
        '24h': updateLatestPoint(st.series['24h']),
        '7d': updateLatestPoint(st.series['7d']),
      },
    };
  });
}

