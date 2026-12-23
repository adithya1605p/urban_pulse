import L from 'leaflet';

// Free basemaps that need no API key. Each provider's attribution is shown on
// the map, as their terms require.
const OSM = '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors';
const CARTO = `${OSM} &copy; <a href="https://carto.com/attributions">CARTO</a>`;
const ESRI = 'Imagery &copy; Esri, Maxar, Earthstar Geographics, and the GIS User Community';

export const BASEMAPS = ['Road', 'Light', 'Dark', 'Satellite', 'Hybrid', 'Terrain'] as const;
export type BasemapName = typeof BASEMAPS[number];

const STORAGE_KEY = 'urbanpulse_basemap';

function carto(style: string) {
  return L.tileLayer(`https://{s}.basemaps.cartocdn.com/${style}/{z}/{x}/{y}{r}.png`, {
    subdomains: 'abcd', maxZoom: 19, attribution: CARTO,
  });
}

function imagery() {
  return L.tileLayer('https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}', {
    maxZoom: 19, attribution: ESRI,
  });
}

export function createBasemaps(): Record<BasemapName, L.Layer> {
  return {
    Road: L.tileLayer('https://tile.openstreetmap.org/{z}/{x}/{y}.png', { maxZoom: 19, attribution: OSM }),
    Light: carto('light_all'),
    Dark: carto('dark_all'),
    Satellite: imagery(),
    // Imagery with CARTO's label-only layer (place names, roads) on top.
    Hybrid: L.layerGroup([imagery(), carto('light_only_labels')]),
    Terrain: L.tileLayer('https://{s}.tile.opentopomap.org/{z}/{x}/{y}.png', {
      subdomains: 'abc', maxZoom: 17,
      attribution: `${OSM}, SRTM | Style &copy; <a href="https://opentopomap.org">OpenTopoMap</a> (CC-BY-SA)`,
    }),
  };
}

/** The saved choice, else Dark in dark mode and Road otherwise. */
export function initialBasemap(dark: boolean): BasemapName {
  try {
    const saved = localStorage.getItem(STORAGE_KEY);
    if (saved && (BASEMAPS as readonly string[]).includes(saved)) return saved as BasemapName;
  } catch { /* Storage may be unavailable; fall back to the theme. */ }
  return dark ? 'Dark' : 'Road';
}

export function saveBasemap(name: string) {
  try {
    if ((BASEMAPS as readonly string[]).includes(name)) localStorage.setItem(STORAGE_KEY, name);
  } catch { /* The choice still applies for this page. */ }
}
