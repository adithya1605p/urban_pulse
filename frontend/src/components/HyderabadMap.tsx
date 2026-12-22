import { useState } from 'react';
import {
  formatMetricValue,
  formatShortMarkerValue,
  getAqiBand,
  getAqiColors,
} from '../data/observatoryData';
import { MetricKey, Station } from '../types';
import { GoogleBaseMapType, SatelliteMapCanvas } from './SatelliteMapCanvas';

export type BasemapMode = GoogleBaseMapType | 'sketch';

const HAS_MAPS_KEY = Boolean(import.meta.env.VITE_GOOGLE_MAPS_API_KEY);

interface HyderabadMapProps {
  stations: Station[];
  selectedStationId: string;
  onSelectStation: (stationId: string) => void;
  metric: MetricKey;
  layerMode: 'stations' | 'intensity';
  showDemoMarker?: boolean;
  demoMarkerLabel?: string;
  isDark: boolean;
  heightClass?: string;
  tv?: boolean;
  mobile?: boolean;
  simulating?: boolean;
}

// Geographic bounding box covering Greater Hyderabad & outer industrial stations
const BOUNDS = {
  latMin: 17.302,
  latMax: 17.578,
  lngMin: 78.182,
  lngMax: 78.608,
};

function createProjector(width: number, height: number, padX: number, padY: number) {
  const usableW = width - padX * 2;
  const usableH = height - padY * 2;
  const lngSpan = BOUNDS.lngMax - BOUNDS.lngMin;
  const latSpan = BOUNDS.latMax - BOUNDS.latMin;

  // Cosine latitude correction keeps Hyderabad's real east-west vs north-south proportions
  const cosLat = Math.cos((17.44 * Math.PI) / 180);
  const geoAspect = (lngSpan * cosLat) / latSpan;
  const boxAspect = usableW / usableH;

  let drawW = usableW;
  let drawH = usableH;
  let offsetX = padX;
  let offsetY = padY;

  if (geoAspect > boxAspect) {
    drawH = usableW / geoAspect;
    offsetY = padY + (usableH - drawH) / 2;
  } else {
    drawW = usableH * geoAspect;
    offsetX = padX + (usableW - drawW) / 2;
  }

  return (lat: number, lng: number): [number, number] => {
    const x = offsetX + ((lng - BOUNDS.lngMin) / lngSpan) * drawW;
    const y = offsetY + ((BOUNDS.latMax - lat) / latSpan) * drawH;
    return [Number(x.toFixed(1)), Number(y.toFixed(1))];
  };
}

function toPath(
  points: [number, number][],
  project: (lat: number, lng: number) => [number, number],
  close = false
): string {
  if (points.length === 0) return '';
  const d = points
    .map(([lat, lng], i) => {
      const [x, y] = project(lat, lng);
      return `${i === 0 ? 'M' : 'L'} ${x} ${y}`;
    })
    .join(' ');
  return close ? `${d} Z` : d;
}

// Smooth quadratic curve helper for natural rivers and lakes
function toSmoothPath(
  points: [number, number][],
  project: (lat: number, lng: number) => [number, number],
  close = false
): string {
  if (points.length < 3) return toPath(points, project, close);
  const pts = points.map(([lat, lng]) => project(lat, lng));
  if (!close) {
    let d = `M ${pts[0][0]} ${pts[0][1]}`;
    for (let i = 1; i < pts.length - 1; i++) {
      const xc = ((pts[i][0] + pts[i + 1][0]) / 2).toFixed(1);
      const yc = ((pts[i][1] + pts[i + 1][1]) / 2).toFixed(1);
      d += ` Q ${pts[i][0]} ${pts[i][1]} ${xc} ${yc}`;
    }
    const last = pts[pts.length - 1];
    return `${d} L ${last[0]} ${last[1]}`;
  }
  const startX = ((pts[pts.length - 1][0] + pts[0][0]) / 2).toFixed(1);
  const startY = ((pts[pts.length - 1][1] + pts[0][1]) / 2).toFixed(1);
  let d = `M ${startX} ${startY}`;
  for (let i = 0; i < pts.length; i++) {
    const next = pts[(i + 1) % pts.length];
    const xc = ((pts[i][0] + next[0]) / 2).toFixed(1);
    const yc = ((pts[i][1] + next[1]) / 2).toFixed(1);
    d += ` Q ${pts[i][0]} ${pts[i][1]} ${xc} ${yc}`;
  }
  return `${d} Z`;
}

// GHMC Core Built-Up Boundary Sketch
const GHMC_BOUNDARY: [number, number][] = [
  [17.526, 78.316],
  [17.548, 78.402],
  [17.545, 78.498],
  [17.515, 78.572],
  [17.458, 78.584],
  [17.392, 78.582],
  [17.338, 78.548],
  [17.326, 78.462],
  [17.336, 78.382],
  [17.376, 78.326],
  [17.438, 78.312],
  [17.495, 78.294],
];

// Industrial corridor sketch zones (subtle diagonal hatching)
const INDUSTRIAL_ZONES: [number, number][][] = [
  // Bollaram / Patancheru / Pashamylaram belt
  [
    [17.556, 78.206],
    [17.560, 78.368],
    [17.520, 78.368],
    [17.502, 78.210],
  ],
  // Sanathnagar / Balanagar corridor
  [
    [17.476, 78.426],
    [17.476, 78.460],
    [17.442, 78.458],
    [17.442, 78.426],
  ],
  // Nacharam / Cherlapally corridor
  [
    [17.452, 78.538],
    [17.452, 78.576],
    [17.418, 78.574],
    [17.418, 78.536],
  ],
];

// Major green belts & parks
const GREEN_PARKS: { name: string; poly: [number, number][] }[] = [
  {
    name: 'HCU Campus',
    poly: [
      [17.472, 78.312],
      [17.472, 78.348],
      [17.442, 78.344],
      [17.442, 78.314],
    ],
  },
  {
    name: 'ICRISAT',
    poly: [
      [17.522, 78.258],
      [17.522, 78.288],
      [17.496, 78.286],
      [17.496, 78.258],
    ],
  },
  {
    name: 'KBR Park',
    poly: [
      [17.434, 78.414],
      [17.432, 78.428],
      [17.416, 78.426],
      [17.417, 78.413],
    ],
  },
  {
    name: 'Zoo Park',
    poly: [
      [17.358, 78.442],
      [17.358, 78.462],
      [17.340, 78.460],
      [17.340, 78.440],
    ],
  },
  {
    name: 'Mrugavani',
    poly: [
      [17.362, 78.332],
      [17.362, 78.356],
      [17.344, 78.352],
      [17.344, 78.332],
    ],
  },
];

// Outer Ring Road (ORR) Expressway
const ORR_LOOP: [number, number][] = [
  [17.528, 78.222],
  [17.558, 78.295],
  [17.571, 78.395],
  [17.561, 78.492],
  [17.532, 78.575],
  [17.472, 78.602],
  [17.392, 78.598],
  [17.326, 78.545],
  [17.310, 78.455],
  [17.322, 78.368],
  [17.368, 78.305],
  [17.432, 78.282],
  [17.492, 78.245],
];

// Water bodies
const HUSSAIN_SAGAR: [number, number][] = [
  [17.436, 78.467],
  [17.438, 78.479],
  [17.428, 78.485],
  [17.412, 78.482],
  [17.410, 78.468],
  [17.422, 78.463],
];

const OSMAN_SAGAR: [number, number][] = [
  [17.386, 78.278],
  [17.391, 78.305],
  [17.376, 78.318],
  [17.360, 78.303],
  [17.363, 78.276],
];

const HIMAYAT_SAGAR: [number, number][] = [
  [17.340, 78.347],
  [17.344, 78.369],
  [17.327, 78.376],
  [17.316, 78.356],
];

const MIR_ALAM_TANK: [number, number][] = [
  [17.349, 78.429],
  [17.353, 78.442],
  [17.341, 78.445],
  [17.338, 78.431],
];

const DURGAM_CHERUVU: [number, number][] = [
  [17.439, 78.384],
  [17.441, 78.395],
  [17.430, 78.395],
  [17.428, 78.384],
];

const KAPRA_LAKE: [number, number][] = [
  [17.489, 78.558],
  [17.491, 78.569],
  [17.481, 78.569],
  [17.480, 78.559],
];

const MUSI_RIVER: [number, number][] = [
  [17.374, 78.314],
  [17.369, 78.370],
  [17.366, 78.422],
  [17.372, 78.468],
  [17.373, 78.498],
  [17.379, 78.545],
  [17.388, 78.604],
];

// Highways & Radial Arterial Sketch Corridors
const ROADS_MAJOR: [number, number][][] = [
  // NH-65 West-East (Mumbai Hwy -> Vijayawada Hwy)
  [
    [17.535, 78.202],
    [17.508, 78.305],
    [17.482, 78.395],
    [17.456, 78.443],
    [17.425, 78.458],
    [17.392, 78.500],
    [17.366, 78.555],
    [17.344, 78.602],
  ],
  // NH-44 North-South (Nizamabad -> Bangalore)
  [
    [17.574, 78.485],
    [17.535, 78.486],
    [17.468, 78.475],
    [17.424, 78.457],
    [17.376, 78.458],
    [17.345, 78.452],
    [17.306, 78.436],
  ],
  // NH-163 East (Secunderabad -> Uppal -> Warangal)
  [
    [17.442, 78.498],
    [17.422, 78.532],
    [17.402, 78.562],
    [17.420, 78.604],
  ],
  // Old Mumbai Hwy / HITEC City Corridor
  [
    [17.448, 78.332],
    [17.444, 78.378],
    [17.432, 78.409],
    [17.412, 78.438],
    [17.392, 78.448],
  ],
  // PVNR Expressway / Mehdipatnam -> Airport
  [
    [17.395, 78.440],
    [17.365, 78.422],
    [17.335, 78.412],
    [17.305, 78.408],
  ],
];

const INNER_RING_ARTERIAL: [number, number][] = [
  [17.432, 78.409],
  [17.424, 78.457],
  [17.442, 78.508],
  [17.433, 78.554],
  [17.398, 78.548],
  [17.373, 78.499],
  [17.388, 78.425],
];

const SECONDARY_STREETS: [number, number][][] = [
  // Kukatpally -> Bowenpally -> Secunderabad -> ECIL
  [
    [17.493, 78.400],
    [17.478, 78.472],
    [17.456, 78.506],
    [17.479, 78.572],
  ],
  // Gachibowli -> Kokapet -> Rajendranagar
  [
    [17.440, 78.348],
    [17.385, 78.334],
    [17.345, 78.392],
  ],
  // ECIL -> Nacharam -> Uppal -> LB Nagar
  [
    [17.479, 78.572],
    [17.433, 78.554],
    [17.398, 78.558],
    [17.348, 78.552],
  ],
  // Necklace Road around Hussain Sagar
  [
    [17.438, 78.468],
    [17.438, 78.481],
    [17.410, 78.482],
    [17.411, 78.466],
    [17.438, 78.468],
  ],
];

// Subtle cartographic neighborhood labels (placed away from station pin names)
const NEIGHBORHOOD_LABELS: { name: string; lat: number; lng: number; size?: number }[] = [
  { name: 'SECUNDERABAD', lat: 17.446, lng: 78.506, size: 8.5 },
  { name: 'KUKATPALLY', lat: 17.494, lng: 78.398, size: 8 },
  { name: 'HITEC CITY', lat: 17.452, lng: 78.378, size: 7.5 },
  { name: 'CHARMINAR', lat: 17.362, lng: 78.475, size: 7.5 },
  { name: 'LB NAGAR', lat: 17.346, lng: 78.556, size: 7.5 },
  { name: 'MEHDIPATNAM', lat: 17.396, lng: 78.436, size: 7 },
  { name: 'UPPAL', lat: 17.402, lng: 78.562, size: 7.5 },
  { name: 'BEGUMPET', lat: 17.445, lng: 78.467, size: 7 },
];

const DEMO_LAT = 17.4725;
const DEMO_LNG = 78.584;

const GRATICULE_LATS = [17.35, 17.4, 17.45, 17.5, 17.55];
const GRATICULE_LNGS = [78.25, 78.3, 78.35, 78.4, 78.45, 78.5, 78.55];

export function HyderabadMap({
  stations,
  selectedStationId,
  onSelectStation,
  metric,
  layerMode,
  showDemoMarker = true,
  demoMarkerLabel = 'DEMO-ALT-KAP-902',
  isDark,
  heightClass = 'h-[370px]',
  tv = false,
  mobile = false,
  simulating = false,
}: HyderabadMapProps) {
  const [hoveredId, setHoveredId] = useState<string | null>(null);
  const [mapMode, setMapMode] = useState<BasemapMode>(HAS_MAPS_KEY ? 'satellite' : 'sketch');

  const isGoogleMode = HAS_MAPS_KEY && mapMode !== 'sketch';

  const width = mobile ? 360 : 800;
  const height = mobile ? 270 : 410;
  const padX = mobile ? 14 : 30;
  const padY = mobile ? 14 : 20;
  const project = createProjector(width, height, padX, padY);

  // Drafting sketch palette synced to Light / Dark modes
  const paperBg = tv || !isDark ? '#F3F6F4' : '#0D1419';
  const gridStroke = tv || !isDark ? '#DDE5E4' : '#18242C';
  const ghmcFill = tv || !isDark ? '#EBF0EE' : '#131D24';
  const ghmcStroke = tv || !isDark ? '#B7C6C4' : '#263844';
  const industrialStroke = tv || !isDark ? '#B89E82' : '#5F4B36';
  const parkFill = tv || !isDark ? '#D5E8D4' : '#163026';
  const parkStroke = tv || !isDark ? '#A5CBA5' : '#244C3D';
  const lakeFill = tv || !isDark ? '#C5E2F5' : '#0E334E';
  const lakeStroke = tv || !isDark ? '#69A8D6' : '#2B79AA';
  const riverColor = tv || !isDark ? '#78B4DC' : '#1E618C';
  const roadCasing = tv || !isDark ? '#FFFFFF' : '#0D1419';
  const roadMain = tv || !isDark ? '#C7D2D6' : '#2E4350';
  const roadSecondary = tv || !isDark ? '#D5DFE2' : '#21313B';
  const orrCasing = tv || !isDark ? '#E5ECEB' : '#0B1115';
  const orrMain = tv || !isDark ? '#8CA4AD' : '#3C5868';
  const textMuted = tv || !isDark ? '#587179' : '#7D9AA6';
  const neighborhoodColor = tv || !isDark ? '#6A8189' : '#5E7A87';
  const activeRingColor = tv || !isDark ? '#006B61' : '#2DD4BF';
  const stationLabelFill = tv || !isDark ? '#102C35' : '#EDF4F7';
  const labelBg = tv || !isDark ? 'rgba(243,246,244,0.92)' : 'rgba(13,20,25,0.88)';
  const offlineFill = tv || !isDark ? '#D3DCDE' : '#1F2D36';
  const offlineStroke = tv || !isDark ? '#5D757E' : '#8BA7B3';
  const demoFill = tv || !isDark ? '#6540A2' : '#A78BFA';
  const demoStroke = tv || !isDark ? '#FFFFFF' : '#0D1419';

  const getMarkerStyle = (station: Station) => {
    const band = getAqiBand(station.aqi);
    const colors = getAqiColors(band);
    if (station.status === 'Offline' || station.aqi === null) {
      return {
        fill: offlineFill,
        fillOpacity: tv || !isDark ? 0.85 : 0.92,
        stroke: offlineStroke,
        textColor: stationLabelFill,
        dashed: false,
      };
    }
    return {
      fill: colors.hex,
      fillOpacity: 1,
      stroke: band === 'Good' || band === 'Very Poor' || band === 'Severe' ? '#FFFFFF' : '#102C35',
      textColor: colors.onHex,
      dashed: station.status === 'Stale',
    };
  };

  const selectedStation = stations.find((s) => s.id === selectedStationId);
  const hoveredStation = hoveredId ? stations.find((s) => s.id === hoveredId) : null;
  const [demoX, demoY] = project(DEMO_LAT, DEMO_LNG);

  const getLabelCoords = (anchor: Station['labelAnchor'], radius: number) => {
    switch (anchor) {
      case 'left':
        return { x: -(radius + 5), y: 3, textAnchor: 'end' as const };
      case 'top':
        return { x: 0, y: -(radius + 5), textAnchor: 'middle' as const };
      case 'bottom':
        return { x: 0, y: radius + 11, textAnchor: 'middle' as const };
      case 'right':
      default:
        return { x: radius + 5, y: 3, textAnchor: 'start' as const };
    }
  };

  // Compute approximate 10km scale bar length in SVG units
  const [sx0] = project(17.44, 78.30);
  const [sx10] = project(17.44, 78.394); // ~10 km east at 17.44°N
  const scale10KmPx = Math.max(40, Math.round(sx10 - sx0));

  return (
    <div
      className={`relative w-full ${mobile ? 'h-[270px]' : heightClass} rounded-xl border overflow-hidden transition-colors duration-150 ${
        tv
          ? 'border-light-border'
          : isDark
            ? 'border-dark-border'
            : 'border-light-border'
      }`}
      style={{ backgroundColor: isGoogleMode ? '#0B141A' : paperBg }}
    >
      {/* Compact Basemap Switcher (Satellite default when API key is configured) */}
      {HAS_MAPS_KEY && !tv && (
        <div
          role="group"
          aria-label="Basemap layer"
          className={`absolute z-20 inline-flex items-center p-0.5 rounded-lg border shadow-md ${
            mobile ? 'top-2 left-2' : 'top-2.5 right-2.5'
          } ${
            isGoogleMode
              ? 'bg-slate-950/82 border-white/15 backdrop-blur-[3px]'
              : 'bg-light-surface/94 dark:bg-dark-surface/94 border-light-border dark:border-dark-border backdrop-blur-[2px]'
          }`}
        >
          {(
            [
              { id: 'satellite', label: mobile ? 'Sat' : 'Satellite' },
              { id: 'hybrid', label: mobile ? 'Hyb' : 'Hybrid' },
              { id: 'roadmap', label: 'Road' },
              { id: 'sketch', label: 'Sketch' },
            ] as { id: BasemapMode; label: string }[]
          ).map((opt) => {
            const active = mapMode === opt.id;
            return (
              <button
                key={opt.id}
                type="button"
                aria-pressed={active}
                onClick={() => setMapMode(opt.id)}
                className={`px-2 py-0.5 rounded-md text-[10px] font-semibold transition-colors cursor-pointer whitespace-nowrap ${
                  active
                    ? isGoogleMode
                      ? 'bg-teal-600 text-white shadow-sm'
                      : 'bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary shadow-sm'
                    : isGoogleMode
                      ? 'text-slate-200 hover:text-white'
                      : 'text-light-on-surface-muted dark:text-dark-on-surface-muted hover:text-light-on-surface dark:hover:text-dark-on-surface'
                }`}
              >
                {opt.label}
              </button>
            );
          })}
        </div>
      )}

      {isGoogleMode ? (
        <SatelliteMapCanvas
          stations={stations}
          selectedStationId={selectedStationId}
          onSelectStation={onSelectStation}
          metric={metric}
          layerMode={layerMode}
          mapTypeId={mapMode as GoogleBaseMapType}
          showDemoMarker={showDemoMarker}
          demoMarkerLabel={demoMarkerLabel}
          tv={tv}
          mobile={mobile}
          simulating={simulating}
        />
      ) : (
        <>
      <svg
        viewBox={`0 0 ${width} ${height}`}
        className="w-full h-full"
        role="img"
        aria-label="Cartographic map sketch of Greater Hyderabad with GHMC boundary, green belts, lakes, Musi River, ORR, major highways, and 14 station value indices at exact coordinates"
      >
        <defs>
          {/* Subtle industrial corridor sketch hatch */}
          <pattern
            id="industrial-hatch"
            width="6"
            height="6"
            patternUnits="userSpaceOnUse"
            patternTransform="rotate(45)"
          >
            <line
              x1="0"
              y1="0"
              x2="0"
              y2="6"
              stroke={industrialStroke}
              strokeWidth="1.2"
              strokeOpacity="0.28"
            />
          </pattern>

          {/* Subtle paper grain/dot grid for architectural sketch look */}
          <pattern id="sketch-dots" width="18" height="18" patternUnits="userSpaceOnUse">
            <circle
              cx="1"
              cy="1"
              r="0.65"
              fill={tv || !isDark ? '#B7C5C4' : '#243440'}
              fillOpacity="0.45"
            />
          </pattern>

          {/* Radial gradients for localized intensity mode */}
          {stations.map((st) => {
            const band = getAqiBand(st.aqi);
            const hex = getAqiColors(band).hex;
            return (
              <radialGradient key={`grad-${st.id}`} id={`intensity-${st.id}`}>
                <stop offset="0%" stopColor={hex} stopOpacity="0.52" />
                <stop offset="60%" stopColor={hex} stopOpacity="0.18" />
                <stop offset="100%" stopColor={hex} stopOpacity="0" />
              </radialGradient>
            );
          })}
        </defs>

        {/* Drafting dot canvas */}
        <rect x="0" y="0" width={width} height={height} fill="url(#sketch-dots)" />

        {/* Coordinate Graticule (WGS84 lat/lng lines) */}
        {GRATICULE_LATS.map((lat) => {
          const [, y] = project(lat, BOUNDS.lngMin);
          return (
            <g key={`lat-${lat}`}>
              <line x1={0} y1={y} x2={width} y2={y} stroke={gridStroke} strokeWidth="0.9" />
              {!mobile && (
                <text
                  x="6"
                  y={y - 3}
                  fill={textMuted}
                  fontSize="8"
                  fontFamily="IBM Plex Mono, monospace"
                  opacity="0.85"
                >
                  {lat.toFixed(2)}°N
                </text>
              )}
            </g>
          );
        })}
        {GRATICULE_LNGS.map((lng) => {
          const [x] = project(BOUNDS.latMin, lng);
          return (
            <g key={`lng-${lng}`}>
              <line x1={x} y1={0} x2={x} y2={height} stroke={gridStroke} strokeWidth="0.9" />
              {!mobile && (
                <text
                  x={x + 3}
                  y={height - 6}
                  fill={textMuted}
                  fontSize="8"
                  fontFamily="IBM Plex Mono, monospace"
                  opacity="0.85"
                >
                  {lng.toFixed(2)}°E
                </text>
              )}
            </g>
          );
        })}

        {/* GHMC Core Urban Footprint Sketch */}
        <path
          d={toSmoothPath(GHMC_BOUNDARY, project, true)}
          fill={ghmcFill}
          fillOpacity="0.72"
          stroke={ghmcStroke}
          strokeWidth="1.2"
          strokeDasharray="4 3"
        />

        {/* Industrial Corridor Hatched Zones */}
        {INDUSTRIAL_ZONES.map((poly, i) => (
          <path
            key={`ind-${i}`}
            d={toPath(poly, project, true)}
            fill="url(#industrial-hatch)"
            stroke={industrialStroke}
            strokeOpacity="0.3"
            strokeWidth="0.8"
          />
        ))}

        {/* Major Green Belts & Parks */}
        {GREEN_PARKS.map((park) => (
          <path
            key={park.name}
            d={toSmoothPath(park.poly, project, true)}
            fill={parkFill}
            stroke={parkStroke}
            strokeWidth="0.8"
          />
        ))}

        {/* Outer Ring Road (Double-Cased Expressway Sketch) */}
        <path
          d={toSmoothPath(ORR_LOOP, project, true)}
          fill="none"
          stroke={orrCasing}
          strokeWidth={mobile ? 3.8 : 5.5}
        />
        <path
          d={toSmoothPath(ORR_LOOP, project, true)}
          fill="none"
          stroke={orrMain}
          strokeWidth={mobile ? 1.5 : 2.1}
          strokeDasharray="6 3.5"
        />

        {/* Secondary Arterial Street Sketch */}
        {SECONDARY_STREETS.map((road, idx) => (
          <path
            key={`sec-${idx}`}
            d={toPath(road, project)}
            fill="none"
            stroke={roadSecondary}
            strokeWidth={mobile ? 1 : 1.4}
            strokeLinecap="round"
          />
        ))}

        {/* Inner Ring Road */}
        <path
          d={toSmoothPath(INNER_RING_ARTERIAL, project, true)}
          fill="none"
          stroke={roadCasing}
          strokeWidth={mobile ? 2.4 : 3.4}
        />
        <path
          d={toSmoothPath(INNER_RING_ARTERIAL, project, true)}
          fill="none"
          stroke={roadMain}
          strokeWidth={mobile ? 1.1 : 1.5}
        />

        {/* Major National Highways (Cased Double-Line Sketch) */}
        {ROADS_MAJOR.map((road, idx) => (
          <g key={`hw-${idx}`}>
            <path
              d={toSmoothPath(road, project)}
              fill="none"
              stroke={roadCasing}
              strokeWidth={mobile ? 2.8 : 4.2}
              strokeLinecap="round"
            />
            <path
              d={toSmoothPath(road, project)}
              fill="none"
              stroke={roadMain}
              strokeWidth={mobile ? 1.5 : 2.1}
              strokeLinecap="round"
            />
          </g>
        ))}

        {/* Musi River (Bank glow + centerline water) */}
        <path
          d={toSmoothPath(MUSI_RIVER, project)}
          fill="none"
          stroke={lakeFill}
          strokeWidth={mobile ? 6 : 9}
          strokeLinecap="round"
        />
        <path
          d={toSmoothPath(MUSI_RIVER, project)}
          fill="none"
          stroke={riverColor}
          strokeOpacity="0.62"
          strokeWidth={mobile ? 2.2 : 3.2}
          strokeLinecap="round"
        />

        {/* Lakes & Tanks */}
        {[HUSSAIN_SAGAR, OSMAN_SAGAR, HIMAYAT_SAGAR, MIR_ALAM_TANK, DURGAM_CHERUVU, KAPRA_LAKE].map(
          (lake, idx) => (
            <path
              key={`lake-${idx}`}
              d={toSmoothPath(lake, project, true)}
              fill={lakeFill}
              stroke={lakeStroke}
              strokeWidth="0.9"
            />
          )
        )}

        {/* Water & District Cartographic Labels */}
        {!mobile && (
          <>
            {NEIGHBORHOOD_LABELS.map((lbl) => {
              const [nx, ny] = project(lbl.lat, lbl.lng);
              return (
                <text
                  key={lbl.name}
                  x={nx}
                  y={ny}
                  textAnchor="middle"
                  fill={neighborhoodColor}
                  fontSize={lbl.size || 7.5}
                  fontWeight="600"
                  letterSpacing="0.06em"
                  opacity="0.72"
                  className="pointer-events-none select-none"
                >
                  {lbl.name}
                </text>
              );
            })}
            {(() => {
              const [hx, hy] = project(17.423, 78.474);
              return (
                <text
                  x={hx}
                  y={hy + 2}
                  textAnchor="middle"
                  fill={lakeStroke}
                  fontSize="6.8"
                  fontWeight="600"
                  fontStyle="italic"
                  className="pointer-events-none"
                >
                  Hussain Sagar
                </text>
              );
            })()}
            {(() => {
              const [gx, gy] = project(17.375, 78.296);
              return (
                <text
                  x={gx}
                  y={gy + 2}
                  textAnchor="middle"
                  fill={lakeStroke}
                  fontSize="6.8"
                  fontWeight="600"
                  fontStyle="italic"
                  className="pointer-events-none"
                >
                  Osman Sagar
                </text>
              );
            })()}
            {(() => {
              const [mx, my] = project(17.376, 78.546);
              return (
                <text
                  x={mx}
                  y={my - 5}
                  textAnchor="middle"
                  fill={lakeStroke}
                  fontSize="7"
                  fontWeight="600"
                  fontStyle="italic"
                  className="pointer-events-none"
                >
                  Musi River
                </text>
              );
            })()}
            {(() => {
              const [ox, oy] = project(17.568, 78.395);
              return (
                <text
                  x={ox}
                  y={oy - 6}
                  textAnchor="middle"
                  fill={orrMain}
                  fontSize="7.5"
                  fontWeight="700"
                  letterSpacing="0.09em"
                  className="pointer-events-none"
                >
                  OUTER RING ROAD (ORR)
                </text>
              );
            })()}
          </>
        )}

        {/* Localized Intensity Halos (Station intensity only — never interpolated between stations) */}
        {layerMode === 'intensity' &&
          stations.map((station) => {
            if (station.aqi === null) return null;
            const [sx, sy] = project(station.lat, station.lng);
            const radius = Math.min(
              mobile ? 38 : 66,
              (mobile ? 16 : 26) + station.aqi * (mobile ? 0.065 : 0.13)
            );
            return (
              <circle
                key={`halo-${station.id}`}
                cx={sx}
                cy={sy}
                r={radius}
                fill={`url(#intensity-${station.id})`}
                className="pointer-events-none"
              />
            );
          })}

        {/* Exact Lat/Lng Station Markers with Value Indices */}
        {stations.map((station) => {
          const [sx, sy] = project(station.lat, station.lng);
          const isSelected = station.id === selectedStationId;
          const isHovered = station.id === hoveredId;
          const style = getMarkerStyle(station);
          const valueText = formatShortMarkerValue(station, metric);
          const radius = tv
            ? station.status === 'Offline'
              ? 13
              : 16
            : mobile
              ? station.status === 'Offline'
                ? 8.5
                : 10
              : station.status === 'Offline'
                ? 9.5
                : 11.5;

          const labelPos = getLabelCoords(station.labelAnchor, radius);

          return (
            <g
              key={station.id}
              transform={`translate(${sx}, ${sy})`}
              onClick={() => onSelectStation(station.id)}
              onMouseEnter={() => setHoveredId(station.id)}
              onMouseLeave={() => setHoveredId(null)}
              onKeyDown={(e) => {
                if (e.key === 'Enter' || e.key === ' ') {
                  e.preventDefault();
                  onSelectStation(station.id);
                }
              }}
              role="button"
              tabIndex={0}
              aria-label={`${station.name} (${station.lat.toFixed(4)}°N, ${station.lng.toFixed(4)}°E): ${valueText} ${station.status}`}
              className="cursor-pointer outline-none"
            >
              {/* Animated live pulse ring when simulation is active */}
              {simulating && station.status === 'Active' && (
                <circle
                  r={radius + 3}
                  fill="none"
                  stroke={style.fill}
                  strokeWidth="1.4"
                  opacity="0.6"
                >
                  <animate
                    attributeName="r"
                    from={radius}
                    to={radius + (mobile ? 10 : 15)}
                    dur="2.4s"
                    repeatCount="indefinite"
                  />
                  <animate
                    attributeName="opacity"
                    from="0.6"
                    to="0"
                    dur="2.4s"
                    repeatCount="indefinite"
                  />
                </circle>
              )}

              {/* Selection / Hover precision crosshair & outer ring */}
              {(isSelected || isHovered) && (
                <g>
                  <circle
                    r={radius + (tv ? 7 : 5.5)}
                    fill="none"
                    stroke={activeRingColor}
                    strokeWidth={tv ? 2.4 : 1.9}
                  />
                  <line
                    x1={-(radius + 10)}
                    y1="0"
                    x2={-(radius + 4)}
                    y2="0"
                    stroke={activeRingColor}
                    strokeWidth="1.2"
                  />
                  <line
                    x1={radius + 4}
                    y1="0"
                    x2={radius + 10}
                    y2="0"
                    stroke={activeRingColor}
                    strokeWidth="1.2"
                  />
                  <line
                    x1="0"
                    y1={-(radius + 10)}
                    x2="0"
                    y2={-(radius + 4)}
                    stroke={activeRingColor}
                    strokeWidth="1.2"
                  />
                  <line
                    x1="0"
                    y1={radius + 4}
                    x2="0"
                    y2={radius + 10}
                    stroke={activeRingColor}
                    strokeWidth="1.2"
                  />
                </g>
              )}

              {/* Marker Circle */}
              <circle
                r={radius}
                fill={style.fill}
                fillOpacity={style.fillOpacity}
                stroke={isSelected && !isDark ? '#102C35' : style.stroke}
                strokeWidth={style.dashed ? 1.8 : 1.3}
                strokeDasharray={style.dashed ? '3 2' : undefined}
              />

              {/* Value Index */}
              <text
                x="0"
                y={tv ? 4 : 3.2}
                textAnchor="middle"
                fill={style.textColor}
                fontSize={tv ? 11 : mobile ? 7.5 : 8.6}
                fontWeight="700"
                fontFamily="IBM Plex Mono, monospace"
                className="tabular-nums pointer-events-none"
              >
                {valueText}
              </text>

              {/* Station Name */}
              {!mobile && (
                <g transform={`translate(${labelPos.x}, ${labelPos.y})`} className="pointer-events-none">
                  <text
                    textAnchor={labelPos.textAnchor}
                    fill={station.status === 'Offline' ? textMuted : stationLabelFill}
                    fontSize={tv ? 10.5 : 9.2}
                    fontWeight={isSelected ? '700' : '600'}
                    stroke={labelBg}
                    strokeWidth="3.5"
                    strokeLinejoin="round"
                    paintOrder="stroke fill"
                  >
                    {station.shortName}
                  </text>
                </g>
              )}
            </g>
          );
        })}

        {/* Isolated Purple DEMO Diamond Marker */}
        {showDemoMarker && !tv && (
          <g transform={`translate(${demoX}, ${demoY})`} className="cursor-pointer">
            <title>
              Isolated DEMO Replay Alert: {demoMarkerLabel} ({DEMO_LAT}°N, {DEMO_LNG}°E)
            </title>
            <polygon
              points="0,-7.5 7.5,0 0,7.5 -7.5,0"
              fill={demoFill}
              stroke={demoStroke}
              strokeWidth="1.4"
            />
          </g>
        )}
      </svg>

      {/* Top-Left Exact Coordinate Readout */}
      {!mobile && (
        <div className="absolute top-2.5 left-2.5 z-10 pointer-events-none">
          <div className="px-2.5 py-1 rounded-md bg-light-surface/92 dark:bg-dark-surface/92 backdrop-blur-[2px] border border-light-border dark:border-dark-border text-[10px] font-mono text-light-on-surface dark:text-dark-on-surface tabular-nums shadow-sm">
            {hoveredStation ? (
              <>
                <span className="font-semibold">{hoveredStation.shortName}</span>
                <span className="mx-1.5 opacity-45">·</span>
                <span>
                  {hoveredStation.lat.toFixed(4)}°N, {hoveredStation.lng.toFixed(4)}°E
                </span>
                <span className="mx-1.5 opacity-45">·</span>
                <span className="font-semibold">{formatMetricValue(hoveredStation, metric)}</span>
              </>
            ) : selectedStation ? (
              <>
                <span className="font-semibold">{selectedStation.shortName}</span>
                <span className="mx-1.5 opacity-45">·</span>
                <span>
                  {selectedStation.lat.toFixed(4)}°N, {selectedStation.lng.toFixed(4)}°E
                </span>
              </>
            ) : null}
          </div>
        </div>
      )}

      {/* Top-Right Compact Compass Rose & Projection Label */}
      {!mobile && (
        <div
          className={`absolute right-2.5 z-10 pointer-events-none px-2 py-1 rounded-md bg-light-surface/90 dark:bg-dark-surface/90 border border-light-border dark:border-dark-border text-[9.5px] font-mono text-light-on-surface-muted dark:text-dark-on-surface-muted flex items-center gap-1.5 shadow-sm ${
            HAS_MAPS_KEY && !tv ? 'top-11' : 'top-2.5'
          }`}
        >
          <svg width="12" height="12" viewBox="0 0 16 16" aria-hidden="true">
            <polygon points="8,1 11,13 8,10.5 5,13" fill="currentColor" />
          </svg>
          <span>N</span>
          <span className="opacity-35">|</span>
          <span>GHMC Map Sketch · WGS84</span>
        </div>
      )}

      {/* Bottom-Right Map Sketch Scale Bar & Key */}
      {!mobile && (
        <div className="absolute bottom-2.5 right-2.5 z-10 pointer-events-none px-2.5 py-1.5 rounded-md bg-light-surface/90 dark:bg-dark-surface/90 border border-light-border dark:border-dark-border flex items-center gap-3 text-[9.5px] text-light-on-surface-muted dark:text-dark-on-surface-muted shadow-sm">
          <span className="inline-flex items-center gap-1">
            <span
              className="w-2.5 h-2 rounded-[2px] border"
              style={{ backgroundColor: parkFill, borderColor: parkStroke }}
            />
            Green Belt
          </span>
          <span className="inline-flex items-center gap-1">
            <span
              className="w-2.5 h-2 rounded-[2px] border"
              style={{ backgroundColor: lakeFill, borderColor: lakeStroke }}
            />
            Water
          </span>
          <span className="inline-flex items-center gap-1">
            <span
              className="w-2.5 h-2 rounded-[2px] border"
              style={{
                borderColor: industrialStroke,
                backgroundImage:
                  'repeating-linear-gradient(45deg, transparent, transparent 2px, rgba(184,158,130,0.45) 2px, rgba(184,158,130,0.45) 3px)',
              }}
            />
            Industrial
          </span>
          <span className="inline-flex items-center gap-1 font-mono tabular-nums pl-1 border-l border-light-border dark:border-dark-border">
            <span
              className="inline-block h-[4px] border-b border-l border-r border-current"
              style={{ width: `${Math.min(68, Math.round(scale10KmPx * 0.55))}px` }}
            />
            <span>10 km</span>
          </span>
        </div>
      )}
        </>
      )}
    </div>
  );
}
