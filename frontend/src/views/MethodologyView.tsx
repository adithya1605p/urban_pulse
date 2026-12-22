import { CPCB_BREAKPOINTS, getAqiColors } from '../data/observatoryData';

export function MethodologyView() {
  return (
    <main className="max-w-[1440px] mx-auto px-4 lg:px-6 py-5 lg:py-6 flex flex-col gap-6">
      <section className="max-w-3xl">
        <h1 className="font-headline text-[20px] font-semibold text-light-on-surface dark:text-dark-on-surface">
          Methodology &amp; Data Integrity
        </h1>
        <p className="text-[12.5px] text-light-on-surface-muted dark:text-dark-on-surface-muted mt-1 leading-relaxed">
          UrbanPulse follows Indian CPCB National Air Quality Index (NAQI) breakpoints and enforces strict visual honesty when station feeds are stale, offline, or synthetic.
        </p>
      </section>

      <section className="bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-2xl overflow-hidden shadow-sm">
        <div className="px-4 py-3 border-b border-light-border dark:border-dark-border">
          <h2 className="font-headline text-[15px] font-semibold text-light-on-surface dark:text-dark-on-surface">
            Indian National AQI 6-Band Breakpoints
          </h2>
        </div>
        <div className="overflow-x-auto">
          <table className="w-full text-left border-collapse">
            <thead className="bg-light-muted dark:bg-dark-muted border-b border-light-border dark:border-dark-border">
              <tr>
                <th className="px-4 py-2 text-[11px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted">Category</th>
                <th className="px-4 py-2 text-[11px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted">AQI Range</th>
                <th className="px-4 py-2 text-[11px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted">PM2.5 (µg/m³)</th>
                <th className="px-4 py-2 text-[11px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted">PM10 (µg/m³)</th>
                <th className="px-4 py-2 text-[11px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted">NO₂ (µg/m³)</th>
                <th className="px-4 py-2 text-[11px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted">Associated Health Impact</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-light-border dark:divide-dark-border text-[12px]">
              {CPCB_BREAKPOINTS.map((row) => {
                const colors = getAqiColors(row.band);
                return (
                  <tr key={row.band}>
                    <td className="px-4 py-3">
                      <span className={`inline-flex px-2.5 py-0.5 rounded-full text-[12px] font-medium ${colors.bg} ${colors.text}`}>
                        {row.band}
                      </span>
                    </td>
                    <td className="px-4 py-3 font-semibold tabular-nums">{row.range}</td>
                    <td className="px-4 py-3 tabular-nums">{row.pm25}</td>
                    <td className="px-4 py-3 tabular-nums">{row.pm10}</td>
                    <td className="px-4 py-3 tabular-nums">{row.no2}</td>
                    <td className="px-4 py-3 text-[13px] text-light-on-surface-muted dark:text-dark-on-surface-muted">{row.impact}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </section>

      <section className="grid grid-cols-1 md:grid-cols-3 gap-4 items-stretch">
        <article className="bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-2xl p-5 shadow-sm">
          <h3 className="font-headline text-[16px] font-semibold text-light-on-surface dark:text-dark-on-surface">
            Honest Missing Data
          </h3>
          <p className="text-[13px] text-light-on-surface-muted dark:text-dark-on-surface-muted mt-2 leading-relaxed">
            Offline stations render as hollow grey markers and display <span className="font-semibold">— Unavailable</span>. Time-series charts leave telemetry gaps strictly unbridged instead of interpolating missing intervals.
          </p>
        </article>

        <article className="bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-2xl p-5 shadow-sm">
          <h3 className="font-headline text-[16px] font-semibold text-light-on-surface dark:text-dark-on-surface">
            Station Intensity Only
          </h3>
          <p className="text-[13px] text-light-on-surface-muted dark:text-dark-on-surface-muted mt-2 leading-relaxed">
            Optional radial intensity halos on the regional map visualize individual station readings only. UrbanPulse never implies continuous street-level measurements between monitoring stations.
          </p>
        </article>

        <article className="bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-2xl p-5 shadow-sm">
          <h3 className="font-headline text-[16px] font-semibold text-light-demo dark:text-dark-demo">
            DEMO Partition Isolation
          </h3>
          <p className="text-[13px] text-light-on-surface-muted dark:text-dark-on-surface-muted mt-2 leading-relaxed">
            Synthetic replays run in the Admin Simulation Lab are flagged in violet-purple with diamond markers. They are excluded from LIVE public advisories and regional KPI counts.
          </p>
        </article>
      </section>
    </main>
  );
}
