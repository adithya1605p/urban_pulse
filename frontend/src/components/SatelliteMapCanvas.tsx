/// <reference types="google.maps" />
import { useEffect, useRef, useState } from 'react';
import { AdvancedMarker, Map as GoogleMap, useMap } from '@vis.gl/react-google-maps';
import { LocateFixed } from 'lucide-react';
import {
  formatMetricValue,
  formatShortMarkerValue,
  getAqiBand,
  getAqiColors,
} from '../data/observatoryData';
import { MetricKey, Station } from '../types';

export type GoogleBaseMapType = 'satellite' | 'hybrid' | 'roadmap';

interface SatelliteMapCanvasProps {
  stations: Station[];
  selectedStationId: string;
  onSelectStation: (stationId: string) => void;
  metric: MetricKey;
  layerMode: 'stations' | 'intensity';
  mapTypeId: GoogleBaseMapType;
  showDemoMarker?: boolean;
  demoMarkerLabel?: string;
  tv?: boolean;
  mobile?: boolean;
  simulating?: boolean;
}

const HYDERABAD_CENTER = { lat: 17.442, lng: 78.415 };
const DEMO_LAT = 17.4725;
const DEMO_LNG = 78.584;

function StationIntensityCircles({
  stations,
  visible,
}: {
  stations: Station[];
  visible: boolean;
}) {
  const map = useMap();
  const circlesRef = useRef<google.maps.Circle[]>([]);

  // Primitive serialized key avoids unnecessary re-creates on object identity changes
  const intensityKey = visible
    ? stations
        .map((s) => `${s.id}:${s.status}:${s.aqi ?? 'na'}:${s.lat}:${s.lng}`)
        .join('|')
    : 'hidden';

  useEffect(() => {
    // Clear existing imperative circles
    circlesRef.current.forEach((circle) => circle.setMap(null));
    circlesRef.current = [];

    if (!map || !visible) return;

    const nextCircles: google.maps.Circle[] = [];
    for (const station of stations) {
      if (station.aqi === null || station.status === 'Offline') continue;
      const band = getAqiBand(station.aqi);
      const hex = getAqiColors(band).hex;
      const radiusMeters = Math.min(4400, 1600 + station.aqi * 10);

      const circle = new google.maps.Circle({
        map,
        center: { lat: station.lat, lng: station.lng },
        radius: radiusMeters,
        fillColor: hex,
        fillOpacity: station.status === 'Stale' ? 0.16 : 0.28,
        strokeColor: hex,
        strokeOpacity: station.status === 'Stale' ? 0.45 : 0.72,
        strokeWeight: 1.5,
        clickable: false,
        zIndex: 1,
      });
      nextCircles.push(circle);
    }

    circlesRef.current = nextCircles;

    return () => {
      nextCircles.forEach((circle) => circle.setMap(null));
      circlesRef.current = [];
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [map, intensityKey]);

  return null;
}

function FitBoundsHelper({
  stations,
  resetSignal,
}: {
  stations: Station[];
  resetSignal: number;
}) {
  const map = useMap();
  const didInitialFitRef = useRef(false);

  useEffect(() => {
    if (!map || stations.length === 0) return;
    if (didInitialFitRef.current && resetSignal === 0) return;

    const bounds = new google.maps.LatLngBounds();
    for (const st of stations) {
      bounds.extend({ lat: st.lat, lng: st.lng });
    }
    map.fitBounds(bounds, { top: 44, right: 48, bottom: 40, left: 48 });
    didInitialFitRef.current = true;
    // Only re-fit when reset button increments resetSignal or on first map load
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [map, resetSignal]);

  return null;
}

export function SatelliteMapCanvas({
  stations,
  selectedStationId,
  onSelectStation,
  metric,
  layerMode,
  mapTypeId,
  showDemoMarker = true,
  demoMarkerLabel = 'DEMO-ALT-KAP-902',
  tv = false,
  mobile = false,
  simulating = false,
}: SatelliteMapCanvasProps) {
  const [hoveredId, setHoveredId] = useState<string | null>(null);
  const [resetSignal, setResetSignal] = useState(0);

  const selectedStation = stations.find((s) => s.id === selectedStationId);
  const hoveredStation = hoveredId ? stations.find((s) => s.id === hoveredId) : null;

  return (
    <div className="relative w-full h-full">
      <GoogleMap
        mapId="DEMO_MAP_ID"
        internalUsageAttributionIds={['gmp_mcp_codeassist_v1_aistudio']}
        defaultCenter={HYDERABAD_CENTER}
        defaultZoom={mobile ? 10 : 11}
        mapTypeId={mapTypeId}
        gestureHandling="greedy"
        disableDefaultUI
        zoomControl={!mobile}
        clickableIcons={false}
        style={{ width: '100%', height: '100%' }}
      >
        <FitBoundsHelper stations={stations} resetSignal={resetSignal} />

        <StationIntensityCircles
          stations={stations}
          visible={layerMode === 'intensity'}
        />

        {stations.map((station) => {
          const isSelected = station.id === selectedStationId;
          const isHovered = station.id === hoveredId;
          const band = getAqiBand(station.aqi);
          const colors = getAqiColors(band);
          const isOffline = station.status === 'Offline' || station.aqi === null;
          const isStale = station.status === 'Stale';
          const valueText = formatShortMarkerValue(station, metric);
          const sizePx = tv
            ? isOffline
              ? 28
              : 34
            : mobile
              ? isOffline
                ? 22
                : 25
              : isOffline
                ? 24
                : 28;

          const bgHex = isOffline ? '#4B5E68' : colors.hex;
          const textHex = isOffline ? '#F2F6F7' : colors.onHex;
          const borderColor = isSelected
            ? '#2DD4BF'
            : isOffline
              ? '#CBD5D9'
              : '#FFFFFF';

          return (
            <AdvancedMarker
              key={station.id}
              position={{ lat: station.lat, lng: station.lng }}
              zIndex={isSelected ? 40 : isHovered ? 30 : 10}
              title={`${station.name} (${station.lat.toFixed(4)}°N, ${station.lng.toFixed(4)}°E): ${formatMetricValue(station, metric)}`}
              onClick={() => onSelectStation(station.id)}
            >
              <div
                onMouseEnter={() => setHoveredId(station.id)}
                onMouseLeave={() => setHoveredId(null)}
                className="relative flex flex-col items-center cursor-pointer select-none"
                style={{ transform: 'translateY(50%)' }}
              >
                {/* Live pulsing halo for active stations when simulating */}
                {simulating && station.status === 'Active' && (
                  <span
                    aria-hidden="true"
                    className="absolute rounded-full animate-ping pointer-events-none"
                    style={{
                      width: sizePx + 8,
                      height: sizePx + 8,
                      top: -4,
                      backgroundColor: bgHex,
                      opacity: 0.42,
                    }}
                  />
                )}

                {/* Selection / hover outer focus ring */}
                {(isSelected || isHovered) && (
                  <span
                    aria-hidden="true"
                    className="absolute rounded-full pointer-events-none"
                    style={{
                      width: sizePx + 10,
                      height: sizePx + 10,
                      top: -5,
                      border: '2px solid #2DD4BF',
                      boxShadow: '0 0 0 2px rgba(10, 20, 24, 0.55)',
                    }}
                  />
                )}

                {/* Value-Index Circle Pin */}
                <div
                  className="relative flex items-center justify-center rounded-full font-mono font-bold tabular-nums shadow-md transition-transform duration-150"
                  style={{
                    width: sizePx,
                    height: sizePx,
                    backgroundColor: bgHex,
                    color: textHex,
                    fontSize: tv ? '11.5px' : mobile ? '8.5px' : '9.5px',
                    border: `${isStale ? '2px dashed' : '2px solid'} ${borderColor}`,
                    boxShadow: '0 2px 6px rgba(0,0,0,0.45)',
                    transform: isSelected || isHovered ? 'scale(1.1)' : 'scale(1)',
                  }}
                >
                  {valueText}
                </div>

                {/* High-contrast station name label for satellite legibility */}
                {!mobile && (
                  <span
                    className="mt-1 px-1.5 py-[1px] rounded text-[9px] font-semibold tracking-[0.01em] whitespace-nowrap shadow-sm"
                    style={{
                      backgroundColor: isSelected
                        ? 'rgba(0, 107, 97, 0.94)'
                        : 'rgba(11, 20, 26, 0.8)',
                      color: '#F5F8F9',
                      border: isSelected
                        ? '1px solid rgba(45, 212, 191, 0.85)'
                        : '1px solid rgba(255, 255, 255, 0.16)',
                    }}
                  >
                    {station.shortName}
                  </span>
                )}
              </div>
            </AdvancedMarker>
          );
        })}

        {/* Isolated Purple DEMO Diamond Marker */}
        {showDemoMarker && !tv && (
          <AdvancedMarker
            position={{ lat: DEMO_LAT, lng: DEMO_LNG }}
            zIndex={25}
            title={`Isolated DEMO Replay Alert: ${demoMarkerLabel} (${DEMO_LAT}°N, ${DEMO_LNG}°E)`}
          >
            <div
              className="w-3.5 h-3.5 rotate-45 shadow-md"
              style={{
                backgroundColor: '#7C4DFF',
                border: '1.8px solid #FFFFFF',
              }}
            />
          </AdvancedMarker>
        )}
      </GoogleMap>

      {/* Top-Left Exact Coordinate Readout */}
      {!mobile && (
        <div className="absolute top-2.5 left-2.5 z-10 pointer-events-none">
          <div className="px-2.5 py-1 rounded-md bg-slate-950/80 backdrop-blur-[2px] border border-white/15 text-[10px] font-mono text-slate-100 tabular-nums shadow-md">
            {hoveredStation ? (
              <>
                <span className="font-semibold text-teal-300">{hoveredStation.shortName}</span>
                <span className="mx-1.5 opacity-45">·</span>
                <span>
                  {hoveredStation.lat.toFixed(4)}°N, {hoveredStation.lng.toFixed(4)}°E
                </span>
                <span className="mx-1.5 opacity-45">·</span>
                <span className="font-semibold">{formatMetricValue(hoveredStation, metric)}</span>
              </>
            ) : selectedStation ? (
              <>
                <span className="font-semibold text-teal-300">{selectedStation.shortName}</span>
                <span className="mx-1.5 opacity-45">·</span>
                <span>
                  {selectedStation.lat.toFixed(4)}°N, {selectedStation.lng.toFixed(4)}°E
                </span>
              </>
            ) : null}
          </div>
        </div>
      )}

      {/* Bottom-Left Reset Fit Bounds Button */}
      {!mobile && !tv && (
        <button
          type="button"
          onClick={() => setResetSignal((n) => n + 1)}
          title="Fit all Hyderabad stations"
          className="absolute bottom-5 left-2.5 z-10 inline-flex items-center gap-1 px-2 py-1 rounded-md bg-slate-950/80 hover:bg-slate-900 border border-white/15 text-[10px] font-medium text-slate-100 shadow-md cursor-pointer transition-colors"
        >
          <LocateFixed className="w-3 h-3 text-teal-300" />
          <span>Reset Bounds</span>
        </button>
      )}
    </div>
  );
}
