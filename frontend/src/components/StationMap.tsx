import { useEffect, useRef } from 'react';
import L from 'leaflet';
import 'leaflet/dist/leaflet.css';
import { bandFor, hasBands, legendFor, legendUnit, NO_DATA_COLOUR } from '../api/bands';
import { createBasemaps, initialBasemap, saveBasemap } from './basemaps';
import { formatReading, formatTime, METRICS, reasonLabel, type PublicMetric, type Reading, type Station } from '../api/public';

export interface StationValue {
  reading: Reading | null;
  reason?: string;
}

interface Props {
  stations: Station[];
  values: Record<string, StationValue | undefined>;
  metric: PublicMetric;
  selected: string;
  onSelect: (id: string) => void;
  className: string;
  mutedClass: string;
}

const HYDERABAD: L.LatLngTuple = [17.385, 78.4867];

function line(parent: HTMLElement, text: string, strong = false) {
  const element = document.createElement(strong ? 'strong' : 'div');
  element.textContent = text;
  parent.append(element);
  if (strong) parent.append(document.createElement('br'));
}

// Built with textContent so station names from the API are never parsed as HTML.
function tooltip(station: Station, value: StationValue | undefined, metric: PublicMetric) {
  const box = document.createElement('div');
  line(box, station.name, true);
  const reading = value?.reading;
  const band = bandFor(metric, reading);
  line(box, `${METRICS[metric]}: ${formatReading(reading)}${band && hasBands(metric) ? ` · ${band.label}` : ''}`);
  if (reading?.dominantPollutant) {
    line(box, `Dominant pollutant: ${METRICS[reading.dominantPollutant as PublicMetric] ?? reading.dominantPollutant}`);
  }
  if (reading?.periodStart && reading.periodEnd) {
    line(box, `Hour: ${formatTime(reading.periodStart)} – ${formatTime(reading.periodEnd).replace(/^.*, /, '')}`);
  }
  const reason = reasonLabel(value?.reason || reading?.reason);
  if (reason) line(box, reason);
  return box;
}

export default function StationMap({ stations, values, metric, selected, onSelect, className, mutedClass }: Props) {
  const container = useRef<HTMLDivElement>(null);
  const map = useRef<L.Map | null>(null);
  const layer = useRef<L.LayerGroup | null>(null);
  const labels = useRef<L.LayerGroup | null>(null);
  const fitted = useRef(false);
  const select = useRef(onSelect);
  select.current = onSelect;

  useEffect(() => {
    if (!container.current || map.current) return;
    map.current = L.map(container.current, { center: HYDERABAD, zoom: 11, scrollWheelZoom: true, wheelPxPerZoomLevel: 120, zoomSnap: 0.5 });
    const basemaps = createBasemaps();
    basemaps[initialBasemap(document.documentElement.classList.contains('dark'))].addTo(map.current);
    layer.current = L.layerGroup().addTo(map.current);
    labels.current = L.layerGroup().addTo(map.current);
    L.control.layers(basemaps, { 'Station values': labels.current }, { position: 'topright' }).addTo(map.current);
    map.current.on('baselayerchange', event => saveBasemap(event.name));
    L.control.scale({ imperial: false }).addTo(map.current);
    return () => {
      map.current?.remove();
      map.current = null;
      layer.current = null;
      labels.current = null;
      fitted.current = false;
    };
  }, []);

  useEffect(() => {
    const group = layer.current;
    const valueLabels = labels.current;
    if (!map.current || !group || !valueLabels) return;
    group.clearLayers();
    valueLabels.clearLayers();
    const points: L.LatLngTuple[] = [];
    for (const station of stations) {
      if (station.latitude === null || station.longitude === null) continue;
      const position: L.LatLngTuple = [station.latitude, station.longitude];
      points.push(position);
      const value = values[station.id];
      const band = bandFor(metric, value?.reading);
      const isSelected = station.id === selected;
      L.circleMarker(position, {
        radius: isSelected ? 13 : 10,
        color: isSelected ? '#111' : '#333',
        weight: isSelected ? 3 : 1.5,
        dashArray: value?.reading?.quality === 'STALE' ? '4 3' : undefined,
        fillColor: band?.colour ?? NO_DATA_COLOUR,
        fillOpacity: band ? 0.85 : 0.5,
      })
        .bindTooltip(tooltip(station, value, metric), { direction: 'top', offset: [0, -8] })
        .on('click', () => select.current(station.id))
        .addTo(group);
      if (value?.reading?.value != null && band) {
        L.tooltip({ permanent: true, direction: 'right', offset: [10, 0], className: 'urbanpulse-value-label' })
          .setLatLng(position)
          .setContent(new Intl.NumberFormat('en-IN', { maximumFractionDigits: 1 }).format(value.reading.value))
          .addTo(valueLabels);
      }
    }
    if (!fitted.current && points.length > 0) {
      map.current.fitBounds(L.latLngBounds(points), { padding: [30, 30], maxZoom: 12 });
      fitted.current = true;
    }
  }, [stations, values, metric, selected]);

  const legend = legendFor(metric);
  return (
    <section className={className} aria-labelledby="station-map">
      <h2 id="station-map" className="text-lg font-semibold">Station map</h2>
      <p className={mutedClass}>Each circle is a monitoring station, coloured by its latest {METRICS[metric]} value. Hover or tap for details; use the layer button at the top right for Road, Satellite, Hybrid, Terrain, Light or Dark maps. The table below lists the same data.</p>
      <div ref={container} role="region" aria-label="Map of Hyderabad monitoring stations"
        className="relative z-0 mt-4 h-80 overflow-hidden rounded-xl border border-light-border dark:border-dark-border sm:h-[28rem]" />
      <ul className="mt-3 flex flex-wrap gap-x-4 gap-y-1 text-sm" aria-label="Map legend">
        {legend.map(row => (
          <li key={row.label} className="flex items-center gap-1.5">
            <span aria-hidden className="inline-block h-3 w-3 rounded-full border border-black/30" style={{ background: row.colour }} />
            {row.label} <span className={mutedClass}>({row.range}{legendUnit(metric)})</span>
          </li>
        ))}
        <li className="flex items-center gap-1.5">
          <span aria-hidden className="inline-block h-3 w-3 rounded-full border border-black/30" style={{ background: NO_DATA_COLOUR }} />
          No reading
        </li>
        <li className="flex items-center gap-1.5">
          <span aria-hidden className="inline-block h-3 w-3 rounded-full border border-dashed border-black" />
          Stale (over 3 hours old)
        </li>
      </ul>
      {legend.length > 0 && <p className={`mt-1 text-sm ${mutedClass}`}>{metric === 'aqi'
        ? 'CPCB National AQI categories: the worst pollutant sub-index over the last 24 hours.'
        : 'Colours are indicative single-pollutant bands from the CPCB National AQI breakpoints; choose AQI for the official index.'}</p>}
    </section>
  );
}
