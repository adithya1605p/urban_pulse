import { Megaphone, ShieldCheck } from 'lucide-react';
import { OperatorAlert, RouteKey, Station } from '../types';
import { AqiBandBadge } from '../components/AqiLegend';

interface AdvisoriesViewProps {
  stations: Station[];
  alerts: OperatorAlert[];
  onNavigate: (route: RouteKey) => void;
}

export function AdvisoriesView({ stations, alerts, onNavigate }: AdvisoriesViewProps) {
  const advisoryStations = stations.filter((s) => s.hasAdvisory);
  const liveActiveAlerts = alerts.filter((a) => a.dataset === 'LIVE' && a.status === 'Active');

  return (
    <main className="max-w-[1440px] mx-auto px-4 lg:px-6 py-5 lg:py-6 flex flex-col gap-6">
      <section className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="font-headline text-[20px] font-semibold text-light-on-surface dark:text-dark-on-surface">
            Public Advisories
          </h1>
          <p className="text-[12px] text-light-on-surface-muted dark:text-dark-on-surface-muted mt-0.5">
            Active public guidance issued from verified LIVE monitoring stations in Hyderabad.
          </p>
        </div>

        <button
          type="button"
          onClick={() => onNavigate('operator')}
          className="inline-flex items-center gap-2 px-4 py-2.5 rounded-lg bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary text-[14px] font-medium hover:opacity-90 cursor-pointer"
        >
          <ShieldCheck className="w-4 h-4" />
          Open Ward Operator Alerts ({liveActiveAlerts.length})
        </button>
      </section>

      <section className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-stretch">
        <div className="lg:col-span-7 flex flex-col gap-4">
          {advisoryStations.map((st) => (
            <article
              key={st.id}
              className="relative overflow-hidden bg-light-coral-tint dark:bg-dark-coral-tint border border-light-coral dark:border-dark-coral rounded-2xl p-6 shadow-sm flex flex-col gap-3"
            >
              <div className="flex items-start justify-between gap-3">
                <div className="flex items-center gap-2.5 text-light-on-coral-tint dark:text-dark-on-coral-tint">
                  <Megaphone className="w-5 h-5 shrink-0" />
                  <h2 className="font-headline text-[15px] font-semibold">
                    Public Advisory · {st.name} Corridor
                  </h2>
                </div>
                <AqiBandBadge aqi={st.aqi} />
              </div>

              <p className="text-[13px] text-light-on-coral-tint dark:text-dark-on-coral-tint leading-relaxed">
                {st.advisoryText}
              </p>

              <div className="flex flex-wrap items-center gap-3 text-[11.5px] text-light-on-coral-tint/85 dark:text-dark-on-coral-tint/85 tabular-nums pt-2 border-t border-light-coral/30 dark:border-dark-coral/30">
                <span>Station: {st.code}</span>
                <span>·</span>
                <span>Observed PM2.5: {st.pm25} µg/m³</span>
                <span>·</span>
                <span>Updated {st.lastMeasuredIst}</span>
              </div>
            </article>
          ))}
        </div>

        <aside className="lg:col-span-5 bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-2xl p-6 shadow-sm flex flex-col gap-4">
          <h2 className="font-headline text-[18px] font-semibold text-light-on-surface dark:text-dark-on-surface">
            Guidance by Exposure Group
          </h2>
          <div className="divide-y divide-light-border dark:divide-dark-border text-[14px]">
            <div className="py-3">
              <p className="font-semibold text-light-on-surface dark:text-dark-on-surface">
                Sensitive Groups
              </p>
              <p className="text-light-on-surface-muted dark:text-dark-on-surface-muted mt-0.5">
                Children, older adults, and people with asthma or heart disease should reduce prolonged outdoor exertion near Sanathnagar and Bollaram Industrial.
              </p>
            </div>
            <div className="py-3">
              <p className="font-semibold text-light-on-surface dark:text-dark-on-surface">
                General Public
              </p>
              <p className="text-light-on-surface-muted dark:text-dark-on-surface-muted mt-0.5">
                Conditions across eastern and western green belts (Central University, Jubilee Hills, ECIL Kapra) remain Good to Satisfactory.
              </p>
            </div>
            <div className="py-3">
              <p className="font-semibold text-light-on-surface dark:text-dark-on-surface">
                DEMO Alert Isolation
              </p>
              <p className="text-light-on-surface-muted dark:text-dark-on-surface-muted mt-0.5">
                Synthetic replay alerts generated in the Admin Simulation Lab never appear as public health advisories.
              </p>
            </div>
          </div>
        </aside>
      </section>
    </main>
  );
}
