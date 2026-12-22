export type RouteKey =
  | 'overview'
  | 'map'
  | 'wards'
  | 'compare'
  | 'advisories'
  | 'methodology'
  | 'operator'
  | 'admin'
  | 'display';

export type TimeWindow = '1h' | '6h' | '24h' | '7d';

export type MetricKey = 'aqi' | 'pm25' | 'pm10' | 'temp';

export type AqiBand =
  | 'Good'
  | 'Satisfactory'
  | 'Moderate'
  | 'Poor'
  | 'Very Poor'
  | 'Severe'
  | 'Missing';

export type StationStatus = 'Active' | 'Stale' | 'Offline';

export type UserRole = 'PUBLIC' | 'WARD_OPERATOR' | 'ADMIN';

export interface SeriesPoint {
  label: string;
  aqi: number | null;
  pm25: number | null;
  pm10: number | null;
  temp: number | null;
  status: 'Observed' | 'Stale' | 'Unavailable';
}

export interface Station {
  id: string;
  code: string;
  name: string;
  shortName: string;
  ward: string;
  zone: string;
  status: StationStatus;
  aqi: number | null;
  pm25: number | null;
  pm10: number | null;
  no2: number | null;
  temp: number | null;
  humidity: number | null;
  lastMeasuredIst: string;
  /** TV display demonstrates honest missing sensor metric when humidity is unavailable */
  tvHumidityMissing?: boolean;
  mapX: number;
  mapY: number;
  mobileX: number;
  mobileY: number;
  labelOffsetX?: number;
  labelOffsetY?: number;
  hasAdvisory?: boolean;
  advisoryText?: string;
  coordinates: string;
  lat: number;
  lng: number;
  labelAnchor?: 'right' | 'left' | 'top' | 'bottom';
  series: Record<TimeWindow, SeriesPoint[]>;
}

export interface WardSummary {
  id: string;
  wardNo: number;
  name: string;
  circle: string;
  stationIds: string[];
  populationEst: string;
  coverageStatus: 'Monitored' | 'Partial' | 'Offline';
  notes: string;
}

export type AlertStatus = 'Active' | 'Acknowledged' | 'Resolved';
export type AlertSeverity = 'Critical Breach' | 'Elevated Warning';
export type DatasetType = 'LIVE' | 'DEMO';

export interface OperatorAlert {
  id: string;
  stationId: string;
  stationName: string;
  stationCode: string;
  ward: string;
  severity: AlertSeverity;
  dataset: DatasetType;
  status: AlertStatus;
  metric: string;
  observed: string;
  threshold: string;
  detectedIst: string;
  note: string;
  acknowledgedAtIst?: string;
  acknowledgedBy?: string;
  resolvedAtIst?: string;
  linkedRunId?: string;
}

export interface Subscriber {
  id: string;
  maskedTarget: string;
  channel: 'Email' | 'SMS';
  ward: string;
  confirmed: boolean;
  enabled: boolean;
}

export type SimulationScenario = 'POLLUTION_SPIKE' | 'NOISE_BREACH' | 'RECOVERY';
export type SimulationPhase = 'QUEUED' | 'PROCESSING' | 'COMPLETED';

export interface SimulationRun {
  id: string;
  scenario: SimulationScenario;
  stationId: string;
  stationLabel: string;
  metrics: string[];
  durationMinutes: 5 | 10;
  phase: SimulationPhase;
  windowIst: string;
  samplesIngested: number;
  totalSamples: number;
  linkedAlertId: string;
  linkedAlertStation: string;
  snsRequested: boolean;
  snsStatus: 'NOT_REQUESTED' | 'PUBLISHED';
  createdAtIst: string;
}
