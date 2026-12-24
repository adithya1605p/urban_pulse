import { useCallback, useEffect, useMemo, useState } from 'react';
import { ArrowLeft, Moon, Sun } from 'lucide-react';
import { BrandMark } from '../components/PublicHeader';
import {
  formatReading, formatTime, getHistory, getOverview, METRICS, reasonLabel,
  type PublicMetric, type PublicWindow,
} from '../api/public';
import { usePublicQuery } from '../api/usePublicQuery';
import { useSession } from '../api/useSession';
import { AccountControl, roleLabel } from '../components/AccountControl';
import StationMap, { type StationValue } from '../components/StationMap';

const panel = 'rounded-2xl border border-light-border bg-light-surface p-5 dark:border-dark-border dark:bg-dark-surface';
const muted = 'text-light-on-surface-muted dark:text-dark-on-surface-muted';
const control = 'rounded-lg border border-light-border bg-light-surface px-3 py-2 dark:border-dark-border dark:bg-dark-muted';
const windows: PublicWindow[] = ['1h', '6h', '24h', '7d'];
const routes = { overview: 'Overview', map: 'Map', compare: 'Compare', methodology: 'Methodology' };
type Route = keyof typeof routes;

function currentRoute(): Route | null {
  const hash = window.location.hash.slice(1);
  return !hash ? 'overview' : Object.hasOwn(routes, hash) ? hash as Route : null;
}

export default function PublicObservatory() {
  const [route, setRoute] = useState(currentRoute);
  const [dark, setDark] = useState(() => {
    try { return localStorage.getItem('urbanpulse_theme') === 'dark'; } catch { return false; }
  });
  const [metric, setMetric] = useState<PublicMetric>('pm25');
  const [windowSize, setWindowSize] = useState<PublicWindow>('1h');
  const [selected, setSelected] = useState('');
  const [compare, setCompare] = useState<string[]>([]);
  const session = useSession();

  useEffect(() => {
    const readRoute = () => setRoute(currentRoute());
    window.addEventListener('hashchange', readRoute);
    return () => window.removeEventListener('hashchange', readRoute);
  }, []);

  useEffect(() => {
    document.documentElement.classList.toggle('dark', dark);
    try { localStorage.setItem('urbanpulse_theme', dark ? 'dark' : 'light'); } catch { /* Theme still applies for this page. */ }
  }, [dark]);

  const overviewRequest = useCallback((signal: AbortSignal) => getOverview(metric, windowSize, signal), [metric, windowSize]);
  const overview = usePublicQuery(overviewRequest, 30_000);
  const data = overview.data;
  const stations = data?.stations ?? [];
  const station = stations.find(station => station.id === selected);
  const selection = overview.data?.stationMetrics.find(item => item.stationId === selected);
  const { windowStart, windowEnd } = overview.data?.coverage ?? {};
  const latestView = windowSize === '1h';
  // The 1h view shows each station's latest published hour, so its history
  // spans the six hours the API searches rather than the single nominal hour.
  const historyStart = latestView && windowEnd
    ? new Date(Date.parse(windowEnd) - 6 * 3600_000).toISOString().replace('.000Z', 'Z') : windowStart;
  const historyRequest = useCallback((signal: AbortSignal) => {
    if (!station || metric === 'aqi' || !historyStart || !windowEnd) return Promise.resolve([]);
    return getHistory(station.id, metric, historyStart, windowEnd, signal);
  }, [station?.id, metric, historyStart, windowEnd]);
  const values = useMemo(() => Object.fromEntries((data?.stationMetrics ?? []).map(item =>
    [item.stationId, { reading: item.reading, reason: item.reason } satisfies StationValue])), [data]);
  const showHistory = Boolean(station && metric !== 'aqi' && windowStart && windowEnd && route !== 'compare');
  const history = usePublicQuery(showHistory ? historyRequest : null);
  const tableStations = route === 'compare' ? stations.filter(item => compare.includes(item.id)) : stations;

  return (
    <>
      <header className="border-b border-light-border bg-light-surface dark:border-dark-border dark:bg-dark-surface">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-3 px-4 py-3 md:px-6">
          <a href="#overview" className="flex items-center gap-2.5 font-headline text-lg font-bold"><BrandMark /> UrbanPulse</a>
          <nav aria-label="Primary navigation" className="order-last flex w-full flex-wrap gap-1 sm:order-none sm:w-auto">
            {(Object.entries(routes) as [Route, string][]).map(([key, label]) => (
              <a key={key} href={`#${key}`} aria-current={route === key ? 'page' : undefined}
                className="rounded-lg px-3 py-2 font-medium aria-[current=page]:bg-light-primary-tint aria-[current=page]:text-light-primary dark:aria-[current=page]:bg-dark-primary-tint dark:aria-[current=page]:text-dark-on-primary-tint">
                {label}
              </a>
            ))}
          </nav>
          <div className="flex items-center gap-2">
            <button type="button" className={control} onClick={() => setDark(!dark)} aria-label={dark ? 'Use light theme' : 'Use dark theme'}>
              {dark ? <Sun size={18} /> : <Moon size={18} />}
            </button>
            <AccountControl state={session.state} onSignIn={session.signIn} onSignOut={session.signOut} />
          </div>
        </div>
      </header>
      {session.state.status === 'signedIn' && (
        <p className="border-b border-light-border bg-light-primary-tint px-4 py-2 text-center text-light-on-primary-tint dark:border-dark-border dark:bg-dark-primary-tint dark:text-dark-on-primary-tint">
          Signed in as {session.state.user.username} ({roleLabel[session.state.user.role]}
          {session.state.user.assignedWardId ? `, ward ${session.state.user.assignedWardId}` : ''}).
          Operator tools are not part of this release yet; you see the same public data as everyone else.
        </p>
      )}
      <main className="mx-auto grid max-w-7xl gap-5 px-4 py-6 md:px-6">
        <h1 className="font-headline text-2xl font-bold md:text-3xl">{route === 'methodology' ? 'Methodology' :
          route === 'compare' ? 'Compare station readings' : 'Hyderabad Environmental Monitor'}</h1>
        {route === null ? (
          <section className={panel}>
            <h2 className="font-semibold">This page is unavailable</h2>
            <a href="#overview" className="mt-2 inline-flex items-center gap-1 underline"><ArrowLeft size={16} /> Overview</a>
          </section>
        ) : route === 'methodology' ? (
          <section className={`${panel} grid gap-3`}>
            <h2 className="text-lg font-semibold">How to read the data</h2>
            <p>Station values summarize original OpenAQ observations over completed hours in India Standard Time.</p>
            <p>Reference stations may lack verified metadata, sensor coverage, or a ward assignment. Compare readings over the same metric and window.</p>
            <p>Missing values, stale readings and partial coverage are marked in the station table.</p>
            <p>The 1h view shows each station's latest published hour, at most six hours old. Sources publish about 90 minutes late, and readings older than three hours are marked stale.</p>
            <p>AQI follows the CPCB National Air Quality Index: 24-hour averages for PM₂.₅, PM₁₀, NO₂ and SO₂ (at least 16 hours), the highest 8-hour average for CO and O₃ (at least 6 of 8 hours), and the worst sub-index once three pollutants including PM₂.₅ or PM₁₀ are available. NH₃ and lead are not measured at these stations.</p>
            <p>Map colours for single pollutants are indicative bands from the same breakpoints. Basemaps © OpenStreetMap contributors, CARTO, Esri and OpenTopoMap.</p>
          </section>
        ) : (
          <>
            <div className="flex flex-wrap gap-3">
              <div className="grid gap-1">
                <label htmlFor="public-metric">Metric</label>
                <select id="public-metric" className={control} value={metric} onChange={event => setMetric(event.target.value as PublicMetric)}>
                  {Object.entries(METRICS).map(([key, label]) => <option key={key} value={key}>{label}</option>)}
                </select>
              </div>
              <div className="grid gap-1">
                <label htmlFor="public-window">Completed window</label>
                <select id="public-window" className={control} value={windowSize} onChange={event => setWindowSize(event.target.value as PublicWindow)}>
                  {windows.map(value => <option key={value} value={value}>{value}</option>)}
                </select>
              </div>
              <div className="grid gap-1">
                <label htmlFor="public-station">Station</label>
                <select id="public-station" className={control} value={station?.id ?? ''} onChange={event => setSelected(event.target.value)}>
                  <option value="">Choose a station</option>
                  {stations.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}
                </select>
              </div>
            </div>
            {overview.error ? (
              <section role="alert" className={panel}><p>{overview.error}</p>
                <button className={`${control} mt-3`} onClick={overview.retry}>Retry</button>
              </section>
            ) : !data ? <p role="status">Loading station data…</p> : (
              <>
                <section className={panel} aria-label="Collection coverage">
                  <p><strong>{data.coverage.seedStationCount}</strong> reference stations · {data.coverage.enabledStationCount === null
                    ? 'Sensor verification pending'
                    : <><strong>{data.coverage.enabledStationCount}</strong> enabled</>}</p>
                  <p className={muted}>{data.coverage.t0 ? `LIVE start time: ${formatTime(data.coverage.t0)}`
                    : 'The map shows reference locations. Live readings will appear after sensor verification and collection begin.'}</p>
                  {metric === 'aqi' ? <p className={muted}>CPCB National AQI for the 24 hours to {windowEnd ? formatTime(windowEnd) : 'now'}: 24-hour averages for PM₂.₅, PM₁₀, NO₂ and SO₂, the highest 8-hour average for CO and O₃. It needs 16 hours of data, at least three pollutants and one of PM₂.₅ or PM₁₀; the window selector does not apply.</p>
                    : windowStart && windowEnd && (latestView
                    ? <p className={muted}>Latest published hour for each station, up to six hours before {formatTime(windowEnd)}. Sources publish about 90 minutes late; each reading shows its own hour.</p>
                    : <p className={muted}>{formatTime(windowStart)} to {formatTime(windowEnd)}</p>)}
                </section>
                {(route === 'overview' || route === 'map') && <StationMap stations={stations} values={values} metric={metric}
                  selected={selected} onSelect={setSelected} className={panel} mutedClass={muted} />}
                {station && (
                  <section className={panel} aria-labelledby="selected-station">
                    <h2 id="selected-station" className="text-xl font-semibold">{station.name}</h2>
                    <p className={muted}>{station.id} · {station.wardId ? `Ward ${station.wardId}` : 'Ward assignment unavailable'}</p>
                    <p className="mt-3 text-2xl font-semibold">{formatReading(selection?.reading)}</p>
                    {selection?.reading?.category && <p>{selection.reading.category}{selection.reading.dominantPollutant
                      ? ` · dominant pollutant ${METRICS[selection.reading.dominantPollutant as PublicMetric] ?? selection.reading.dominantPollutant}` : ''}</p>}
                    <p>{reasonLabel(selection?.reason || selection?.reading?.reason)}</p>
                    {selection?.reading?.periodStart && selection.reading.periodEnd &&
                      <p className={muted}>Hour {formatTime(selection.reading.periodStart)} to {formatTime(selection.reading.periodEnd)}</p>}
                    {selection?.reading?.measuredAt && <p className={muted}>Last contribution {formatTime(selection.reading.measuredAt)}</p>}
                    {selection?.reading?.coverageFraction != null && <p className={muted}>{Math.round(selection.reading.coverageFraction * 100)}% covered</p>}
                  </section>
                )}
                {showHistory && (
                  <section className={panel} aria-labelledby="station-history">
                    <h2 id="station-history" className="text-lg font-semibold">Hourly history</h2>
                    {history.error ? <div role="alert"><p>{history.error}</p><button className={control} onClick={history.retry}>Retry</button></div>
                      : !history.data ? <p role="status">Loading hourly history…</p>
                        : <div className="mt-3 max-h-80 overflow-auto"><table className="w-full text-left">
                          <thead><tr><th scope="col">Hour ending</th><th scope="col">{METRICS[metric]}</th><th scope="col">Status</th></tr></thead>
                          <tbody>{history.data.map(point => <tr className="border-t border-light-border dark:border-dark-border" key={point.periodEnd}>
                            <td className="py-2 pr-2">{formatTime(point.periodEnd)}</td>
                            <td className="pr-2">{formatReading(point.reading)}</td>
                            <td>{reasonLabel(point.reason || point.reading?.reason) || point.reading?.quality || 'Unavailable'}</td>
                          </tr>)}</tbody>
                        </table></div>}
                  </section>
                )}
                {route === 'compare' && (
                  <fieldset className={panel}>
                    <legend className="font-semibold">Choose up to four stations</legend>
                    <div className="grid gap-2 sm:grid-cols-2">
                      {stations.map(item => <label key={item.id} className="flex items-center gap-2">
                        <input type="checkbox" checked={compare.includes(item.id)} disabled={compare.length === 4 && !compare.includes(item.id)}
                          onChange={event => setCompare(event.target.checked ? [...compare, item.id] : compare.filter(id => id !== item.id))} />
                        {item.name}
                      </label>)}
                    </div>
                  </fieldset>
                )}
                {tableStations.length > 0 && (
                  <section className={panel} aria-labelledby="station-list">
                    <h2 id="station-list" className="text-lg font-semibold">{route === 'compare' ? 'Common-window readings' : 'Station readings'}</h2>
                    <div className="mt-3 overflow-x-auto"><table className="w-full text-left">
                      <thead><tr><th scope="col">Station</th><th scope="col">{METRICS[metric]}</th>{latestView && <th scope="col">Hour ending</th>}<th scope="col">Status</th></tr></thead>
                      <tbody>{tableStations.map(item => {
                        const summary = data.stationMetrics.find(value => value.stationId === item.id);
                        return <tr key={item.id} className="border-t border-light-border dark:border-dark-border">
                          <th scope="row" className="py-2 pr-3 font-medium"><button className="text-left underline" type="button" onClick={() => setSelected(item.id)}>{item.name}</button></th>
                          <td className="pr-3">{formatReading(summary?.reading)}</td>
                          {latestView && <td className="pr-3">{summary?.reading?.periodEnd ? formatTime(summary.reading.periodEnd) : '—'}</td>}
                          <td>{reasonLabel(summary?.reason || summary?.reading?.reason) || (summary?.reading?.quality === 'VALID' ? 'Valid' : 'Unavailable')}</td>
                        </tr>;
                      })}</tbody>
                    </table></div>
                  </section>
                )}
              </>
            )}
          </>
        )}
      </main>
    </>
  );
}
