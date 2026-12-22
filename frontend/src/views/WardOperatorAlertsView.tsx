import { useMemo, useState } from 'react';
import {
  AlertTriangle,
  ArrowLeft,
  BellRing,
  CheckCircle2,
  LayoutDashboard,
  Mail,
  Moon,
  Settings,
  ShieldCheck,
  Sun,
  Wind,
} from 'lucide-react';
import {
  AlertSeverity,
  AlertStatus,
  DatasetType,
  OperatorAlert,
  RouteKey,
  Subscriber,
} from '../types';
import { BrandMark } from '../components/PublicHeader';

interface WardOperatorAlertsViewProps {
  alerts: OperatorAlert[];
  onAcknowledgeAlert: (alertId: string) => void;
  onResolveAlert: (alertId: string) => void;
  subscribers: Subscriber[];
  onToggleSubscriber: (subId: string) => void;
  onNavigate: (route: RouteKey) => void;
  isDark: boolean;
  onToggleTheme: () => void;
  lastSnsDispatchIst: string;
}

export function WardOperatorAlertsView({
  alerts,
  onAcknowledgeAlert,
  onResolveAlert,
  subscribers,
  onToggleSubscriber,
  onNavigate,
  isDark,
  onToggleTheme,
  lastSnsDispatchIst,
}: WardOperatorAlertsViewProps) {
  const [sidebarTab, setSidebarTab] = useState<'alerts' | 'settings'>('alerts');
  const [statusFilter, setStatusFilter] = useState<AlertStatus>('Active');
  const [severityFilter, setSeverityFilter] = useState<'ALL' | AlertSeverity>('ALL');
  const [datasetFilter, setDatasetFilter] = useState<DatasetType>('LIVE');
  const [pm25Threshold, setPm25Threshold] = useState(90);
  const [pm10Threshold, setPm10Threshold] = useState(150);

  const filteredAlerts = useMemo(() => {
    return alerts.filter((a) => {
      if (a.dataset !== datasetFilter) return false;
      if (a.status !== statusFilter) return false;
      if (severityFilter !== 'ALL' && a.severity !== severityFilter) return false;
      return true;
    });
  }, [alerts, datasetFilter, statusFilter, severityFilter]);

  const counts = useMemo(() => {
    const scoped = alerts.filter((a) => a.dataset === datasetFilter);
    return {
      Active: scoped.filter((a) => a.status === 'Active').length,
      Acknowledged: scoped.filter((a) => a.status === 'Acknowledged').length,
      Resolved: scoped.filter((a) => a.status === 'Resolved').length,
    };
  }, [alerts, datasetFilter]);

  return (
    <div className="min-h-screen max-w-[1440px] mx-auto flex flex-col lg:flex-row">
      {/* Left Compact Sidebar (220px) */}
      <aside
        aria-label="Operator workspace navigation"
        className="w-full lg:w-[228px] shrink-0 lg:min-h-screen bg-light-surface dark:bg-dark-surface border-b lg:border-b-0 lg:border-r border-light-border dark:border-dark-border p-4 flex flex-col justify-between gap-4"
      >
        <div className="flex flex-col gap-5">
          <div className="flex items-center justify-between">
            <button
              type="button"
              onClick={() => onNavigate('overview')}
              className="flex items-center gap-2.5 px-1 cursor-pointer"
            >
              <BrandMark size="sm" />
              <span className="font-headline text-[18px] font-semibold text-light-on-surface dark:text-dark-on-surface">
                UrbanPulse
              </span>
            </button>
            <button
              type="button"
              onClick={onToggleTheme}
              aria-label="Toggle theme"
              className="lg:hidden p-2 rounded-lg bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border"
            >
              {isDark ? <Moon className="w-4 h-4" /> : <Sun className="w-4 h-4" />}
            </button>
          </div>

          <nav className="flex lg:flex-col gap-1 overflow-x-auto">
            <button
              type="button"
              onClick={() => onNavigate('overview')}
              className="flex items-center gap-2.5 px-3 py-2 rounded-lg text-light-on-surface-muted dark:text-dark-on-surface-muted hover:bg-light-muted dark:hover:bg-dark-muted text-[14px] font-medium whitespace-nowrap cursor-pointer"
            >
              <LayoutDashboard className="w-4 h-4 shrink-0" />
              <span>Overview</span>
            </button>
            <button
              type="button"
              onClick={() => setSidebarTab('alerts')}
              aria-current={sidebarTab === 'alerts' ? 'page' : undefined}
              className={`flex items-center gap-2.5 px-3 py-2 rounded-lg text-[14px] font-medium whitespace-nowrap cursor-pointer ${
                sidebarTab === 'alerts'
                  ? 'bg-light-primary-tint text-light-on-primary-tint dark:bg-dark-primary-tint dark:text-dark-on-primary-tint'
                  : 'text-light-on-surface-muted dark:text-dark-on-surface-muted hover:bg-light-muted dark:hover:bg-dark-muted'
              }`}
            >
              <BellRing className="w-4 h-4 shrink-0" />
              <span>Assigned Alerts</span>
            </button>
            <button
              type="button"
              onClick={() => setSidebarTab('settings')}
              aria-current={sidebarTab === 'settings' ? 'page' : undefined}
              className={`flex items-center gap-2.5 px-3 py-2 rounded-lg text-[14px] font-medium whitespace-nowrap cursor-pointer ${
                sidebarTab === 'settings'
                  ? 'bg-light-primary-tint text-light-on-primary-tint dark:bg-dark-primary-tint dark:text-dark-on-primary-tint'
                  : 'text-light-on-surface-muted dark:text-dark-on-surface-muted hover:bg-light-muted dark:hover:bg-dark-muted'
              }`}
            >
              <Settings className="w-4 h-4 shrink-0" />
              <span>Notification Settings</span>
            </button>
            <button
              type="button"
              onClick={() => onNavigate('map')}
              className="flex items-center gap-2.5 px-3 py-2 rounded-lg text-light-on-surface-muted dark:text-dark-on-surface-muted hover:bg-light-muted dark:hover:bg-dark-muted text-[14px] font-medium whitespace-nowrap cursor-pointer"
            >
              <ArrowLeft className="w-4 h-4 shrink-0" />
              <span>Back to Public Map</span>
            </button>
          </nav>
        </div>

        <div className="hidden lg:flex flex-col gap-3">
          <div className="p-3 rounded-xl bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border">
            <span className="text-[12px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted block">
              Shift Status
            </span>
            <span className="text-[13px] text-light-on-surface dark:text-dark-on-surface tabular-nums block mt-0.5 font-medium">
              Active · 10:15 IST
            </span>
          </div>
          <button
            type="button"
            onClick={onToggleTheme}
            className="inline-flex items-center justify-center gap-2 py-2 px-3 rounded-lg bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border text-[12px] font-medium cursor-pointer"
          >
            {isDark ? <Moon className="w-3.5 h-3.5" /> : <Sun className="w-3.5 h-3.5" />}
            <span>{isDark ? 'Dark Theme' : 'Light Theme'}</span>
          </button>
        </div>
      </aside>

      {/* Main Operator Area */}
      <div className="flex-1 flex flex-col min-w-0">
        {/* Top Bar */}
        <header className="min-h-[68px] bg-light-surface dark:bg-dark-surface border-b border-light-border dark:border-dark-border px-4 lg:px-6 py-3 flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="font-headline text-[17px] font-semibold text-light-on-surface dark:text-dark-on-surface">
              {sidebarTab === 'alerts' ? 'Assigned Alerts' : 'Notification Settings'}
            </h1>
            <span className="px-2.5 py-0.5 rounded-full bg-light-blue-tint text-light-on-blue-tint dark:bg-dark-blue-tint dark:text-dark-on-blue-tint text-[11px] font-medium">
              Assigned Ward: Kapra
            </span>
          </div>

          <div className="flex flex-wrap items-center gap-3">
            <span className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full bg-light-primary-tint text-light-on-primary-tint dark:bg-dark-primary-tint dark:text-dark-on-primary-tint text-[12px] font-medium">
              <ShieldCheck className="w-3.5 h-3.5" aria-hidden="true" />
              WARD_OPERATOR
            </span>
            <span className="text-[13px] text-light-on-surface-muted dark:text-dark-on-surface-muted tabular-nums">
              10:15 IST
            </span>
          </div>
        </header>

        <main className="p-4 lg:p-6 flex flex-col gap-5">
          {sidebarTab === 'settings' ? (
            <section className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
              <div className="lg:col-span-7 bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-2xl p-6 shadow-sm flex flex-col gap-5">
                <div>
                  <h2 className="font-headline text-[18px] font-semibold text-light-on-surface dark:text-dark-on-surface">
                    Kapra Ward Alert Thresholds
                  </h2>
                  <p className="text-[13px] text-light-on-surface-muted dark:text-dark-on-surface-muted mt-1">
                    Configure trigger thresholds for ECIL Kapra (OAQ:344103).
                  </p>
                </div>

                <div className="flex flex-col gap-5">
                  <label className="flex flex-col gap-2">
                    <div className="flex items-center justify-between text-[13px]">
                      <span className="font-medium">PM2.5 Critical Breach Threshold</span>
                      <span className="font-mono font-semibold tabular-nums">{pm25Threshold} µg/m³</span>
                    </div>
                    <input
                      type="range"
                      min={60}
                      max={150}
                      step={5}
                      value={pm25Threshold}
                      onChange={(e) => setPm25Threshold(Number(e.target.value))}
                      className="accent-light-primary dark:accent-dark-primary"
                    />
                  </label>

                  <label className="flex flex-col gap-2">
                    <div className="flex items-center justify-between text-[13px]">
                      <span className="font-medium">PM10 Elevated Warning Threshold</span>
                      <span className="font-mono font-semibold tabular-nums">{pm10Threshold} µg/m³</span>
                    </div>
                    <input
                      type="range"
                      min={100}
                      max={250}
                      step={10}
                      value={pm10Threshold}
                      onChange={(e) => setPm10Threshold(Number(e.target.value))}
                      className="accent-light-amber dark:accent-dark-amber"
                    />
                  </label>
                </div>
              </div>

              <div className="lg:col-span-5 bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-2xl p-6 shadow-sm flex flex-col gap-4">
                <div>
                  <h2 className="font-headline text-[18px] font-semibold text-light-on-surface dark:text-dark-on-surface">
                    Confirmed Ward Subscribers
                  </h2>
                  <p className="text-[13px] text-light-on-surface-muted dark:text-dark-on-surface-muted mt-0.5">
                    Masked contact endpoints subscribed to topic kapra-ward-ops.
                  </p>
                </div>
                <div className="flex flex-col gap-2.5">
                  {subscribers.map((sub) => (
                    <label
                      key={sub.id}
                      className="flex items-center justify-between p-3 rounded-xl border border-light-border dark:border-dark-border cursor-pointer hover:bg-light-muted/50 dark:hover:bg-dark-muted/50"
                    >
                      <div className="flex flex-col">
                        <span className="text-[13px] font-mono font-medium text-light-on-surface dark:text-dark-on-surface">
                          {sub.maskedTarget}
                        </span>
                        <span className="text-[12px] text-light-on-surface-muted dark:text-dark-on-surface-muted">
                          {sub.channel} · Confirmed
                        </span>
                      </div>
                      <input
                        type="checkbox"
                        checked={sub.enabled}
                        onChange={() => onToggleSubscriber(sub.id)}
                        className="w-4 h-4 rounded border-light-border text-light-primary focus:ring-light-primary"
                      />
                    </label>
                  ))}
                </div>
              </div>
            </section>
          ) : (
            <>
              {/* Filter Bar */}
              <section
                aria-label="Alert filters"
                className="bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-2xl p-4 shadow-sm flex flex-wrap items-center justify-between gap-3"
              >
                <div className="flex flex-wrap items-center gap-3">
                  <div
                    role="group"
                    aria-label="Alert status filter"
                    className="inline-flex items-center p-1 rounded-lg bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border"
                  >
                    {(['Active', 'Acknowledged', 'Resolved'] as AlertStatus[]).map((st) => {
                      const active = statusFilter === st;
                      return (
                        <button
                          key={st}
                          type="button"
                          aria-pressed={active}
                          onClick={() => setStatusFilter(st)}
                          className={`px-3 py-1 rounded-md text-[12px] font-medium whitespace-nowrap transition-colors cursor-pointer ${
                            active
                              ? 'bg-light-surface dark:bg-dark-surface text-light-primary dark:text-dark-primary shadow-sm'
                              : 'text-light-on-surface-muted dark:text-dark-on-surface-muted'
                          }`}
                        >
                          {st} ({counts[st]})
                        </button>
                      );
                    })}
                  </div>

                  <label className="inline-flex items-center gap-2">
                    <span className="text-[12px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted">
                      Severity
                    </span>
                    <select
                      aria-label="Filter by severity"
                      value={severityFilter}
                      onChange={(e) => setSeverityFilter(e.target.value as 'ALL' | AlertSeverity)}
                      className="px-3 py-1.5 rounded-lg bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border text-[12px] font-medium"
                    >
                      <option value="ALL">All Severities</option>
                      <option value="Critical Breach">Critical</option>
                      <option value="Elevated Warning">Elevated Warning</option>
                    </select>
                  </label>
                </div>

                <div
                  role="group"
                  aria-label="Dataset filter"
                  className="inline-flex items-center p-1 rounded-lg bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border"
                >
                  <button
                    type="button"
                    aria-pressed={datasetFilter === 'LIVE'}
                    onClick={() => setDatasetFilter('LIVE')}
                    className={`px-3 py-1 rounded-md text-[12px] font-medium cursor-pointer ${
                      datasetFilter === 'LIVE'
                        ? 'bg-light-surface dark:bg-dark-surface text-light-primary dark:text-dark-primary shadow-sm'
                        : 'text-light-on-surface-muted dark:text-dark-on-surface-muted'
                    }`}
                  >
                    LIVE
                  </button>
                  <button
                    type="button"
                    aria-pressed={datasetFilter === 'DEMO'}
                    onClick={() => setDatasetFilter('DEMO')}
                    className={`px-3 py-1 rounded-md text-[12px] font-medium cursor-pointer ${
                      datasetFilter === 'DEMO'
                        ? 'bg-light-surface dark:bg-dark-surface text-light-demo dark:text-dark-demo shadow-sm'
                        : 'text-light-demo dark:text-dark-demo'
                    }`}
                  >
                    DEMO
                  </button>
                </div>
              </section>

              {/* Alert Cards + SNS Status Panel Grid */}
              <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
                <section aria-label="Filtered ward alerts" className="lg:col-span-8 flex flex-col gap-4">
                  {filteredAlerts.length === 0 ? (
                    <div className="bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-2xl p-10 text-center">
                      <CheckCircle2 className="w-8 h-8 mx-auto text-light-primary dark:text-dark-primary mb-2" />
                      <p className="text-[15px] font-semibold text-light-on-surface dark:text-dark-on-surface">
                        No {statusFilter.toLowerCase()} {datasetFilter} alerts
                      </p>
                      <p className="text-[13px] text-light-on-surface-muted dark:text-dark-on-surface-muted mt-1">
                        Switch status tabs or toggle between LIVE and DEMO datasets.
                      </p>
                    </div>
                  ) : (
                    filteredAlerts.map((alert) => {
                      const isCritical = alert.severity === 'Critical Breach';
                      const isDemo = alert.dataset === 'DEMO';
                      return (
                        <article
                          key={alert.id}
                          className="relative overflow-hidden bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-2xl p-5 shadow-sm flex flex-col gap-4"
                        >
                          <div
                            className={`absolute inset-x-0 top-0 h-0.5 ${
                              isDemo
                                ? 'bg-light-demo dark:bg-dark-demo'
                                : isCritical
                                  ? 'bg-light-coral dark:bg-dark-coral'
                                  : 'bg-light-amber dark:bg-dark-amber'
                            }`}
                            aria-hidden="true"
                          />

                          <header className="flex flex-wrap items-start justify-between gap-3 pt-0.5">
                            <div className="flex items-start gap-3">
                              <span
                                className={`inline-flex items-center justify-center w-10 h-10 rounded-full shrink-0 ${
                                  isDemo
                                    ? 'bg-light-demo-tint text-light-on-demo-tint dark:bg-dark-demo-tint dark:text-dark-on-demo-tint'
                                    : isCritical
                                      ? 'bg-light-coral-tint text-light-on-coral-tint dark:bg-dark-coral-tint dark:text-dark-on-coral-tint'
                                      : 'bg-light-amber-tint text-light-on-amber-tint dark:bg-dark-amber-tint dark:text-dark-on-amber-tint'
                                }`}
                                aria-hidden="true"
                              >
                                {isCritical ? (
                                  <AlertTriangle className="w-5 h-5" />
                                ) : (
                                  <Wind className="w-5 h-5" />
                                )}
                              </span>
                              <div>
                                <div className="flex flex-wrap items-center gap-2">
                                  <h2 className="font-headline text-[15px] font-semibold text-light-on-surface dark:text-dark-on-surface">
                                    {alert.stationName} · {alert.stationCode}
                                  </h2>
                                  <span
                                    className={`px-2.5 py-0.5 rounded-full text-[12px] font-medium ${
                                      isCritical
                                        ? 'bg-light-coral-tint text-light-on-coral-tint dark:bg-dark-coral-tint dark:text-dark-on-coral-tint'
                                        : 'bg-light-amber-tint text-light-on-amber-tint dark:bg-dark-amber-tint dark:text-dark-on-amber-tint'
                                    }`}
                                  >
                                    {alert.severity}
                                  </span>
                                </div>
                                <p className="text-[13px] text-light-on-surface-muted dark:text-dark-on-surface-muted tabular-nums mt-0.5">
                                  Detected: {alert.detectedIst} · Alert ID: {alert.id}
                                  {alert.linkedRunId ? ` · Run: ${alert.linkedRunId}` : ''}
                                </p>
                              </div>
                            </div>

                            <span
                              className={`px-2.5 py-1 rounded-full text-[12px] font-medium ${
                                isDemo
                                  ? 'bg-light-demo text-light-on-demo dark:bg-dark-demo dark:text-dark-on-demo'
                                  : 'bg-aqi-good text-on-aqi-good'
                              }`}
                            >
                              {alert.dataset}
                            </span>
                          </header>

                          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 p-3.5 rounded-xl bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border">
                            <div>
                              <span className="text-[12px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted block">
                                Metric
                              </span>
                              <span className="text-[15px] font-semibold block mt-0.5">
                                {alert.metric}
                              </span>
                            </div>
                            <div>
                              <span className="text-[12px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted block">
                                Observed
                              </span>
                              <span
                                className={`font-headline text-[18px] font-semibold tabular-nums block mt-0.5 ${
                                  isCritical
                                    ? 'text-light-on-coral-tint dark:text-dark-coral'
                                    : 'text-light-on-amber-tint dark:text-dark-amber'
                                }`}
                              >
                                {alert.observed}
                              </span>
                            </div>
                            <div>
                              <span className="text-[12px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted block">
                                Threshold
                              </span>
                              <span className="font-headline text-[18px] font-semibold tabular-nums block mt-0.5">
                                {alert.threshold}
                              </span>
                            </div>
                          </div>

                          <footer className="flex flex-wrap items-center justify-between gap-3 pt-3 border-t border-light-border dark:border-dark-border">
                            <p className="text-[13px] text-light-on-surface-muted dark:text-dark-on-surface-muted max-w-md">
                              {alert.status === 'Acknowledged' && alert.acknowledgedAtIst
                                ? `Acknowledged at ${alert.acknowledgedAtIst} by ${alert.acknowledgedBy}. Environmental condition remains monitored.`
                                : alert.status === 'Resolved' && alert.resolvedAtIst
                                  ? `Resolved at ${alert.resolvedAtIst}. ${alert.note}`
                                  : alert.note}
                            </p>

                            <div className="flex items-center gap-2">
                              {alert.status === 'Active' && (
                                <button
                                  type="button"
                                  onClick={() => onAcknowledgeAlert(alert.id)}
                                  className="px-5 py-2 rounded-lg bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary text-[14px] font-medium hover:opacity-90 transition-opacity cursor-pointer whitespace-nowrap"
                                >
                                  Acknowledge
                                </button>
                              )}
                              {alert.status === 'Acknowledged' && (
                                <button
                                  type="button"
                                  onClick={() => onResolveAlert(alert.id)}
                                  className="px-4 py-2 rounded-lg border border-light-border dark:border-dark-border text-[13px] font-medium hover:bg-light-muted dark:hover:bg-dark-muted cursor-pointer whitespace-nowrap"
                                >
                                  Mark Resolved
                                </button>
                              )}
                            </div>
                          </footer>
                        </article>
                      );
                    })
                  )}
                </section>

                {/* Masked SNS Notification Status Panel (4 cols) */}
                <aside
                  aria-label="SNS notification delivery status"
                  className="lg:col-span-4 relative overflow-hidden bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-2xl p-5 shadow-sm flex flex-col gap-4"
                >
                  <div className="absolute inset-x-0 top-0 h-1 bg-light-blue dark:bg-dark-blue" aria-hidden="true" />
                  <div className="flex items-center justify-between gap-2 pt-0.5">
                    <h2 className="font-headline text-[18px] font-semibold text-light-on-surface dark:text-dark-on-surface">
                      SNS Notification Status
                    </h2>
                    <span
                      className="inline-flex items-center justify-center w-8 h-8 rounded-full bg-light-blue-tint text-light-on-blue-tint dark:bg-dark-blue-tint dark:text-dark-on-blue-tint shrink-0"
                      aria-hidden="true"
                    >
                      <Mail className="w-4 h-4" />
                    </span>
                  </div>

                  <div className="p-3.5 rounded-xl bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border flex flex-col gap-1">
                    <span className="text-[12px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted">
                      Dispatch State
                    </span>
                    <p className="text-[15px] font-semibold text-light-on-surface dark:text-dark-on-surface leading-snug">
                      PUBLISHED to SNS — not guaranteed mailbox receipt
                    </p>
                    <p className="text-[12px] text-light-on-surface-muted dark:text-dark-on-surface-muted tabular-nums">
                      Published at {lastSnsDispatchIst} · Topic: kapra-ward-ops
                    </p>
                  </div>

                  <div className="flex flex-col gap-2">
                    <span className="text-[12px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted">
                      Confirmed Ward Subscribers (Masked)
                    </span>
                    {subscribers
                      .filter((s) => s.enabled)
                      .map((sub) => (
                        <div
                          key={sub.id}
                          className="flex items-center justify-between p-2.5 rounded-lg border border-light-border dark:border-dark-border text-[13px]"
                        >
                          <span className="font-mono text-[12px]">{sub.maskedTarget}</span>
                          <span className="px-2 py-0.5 rounded-full bg-light-primary-tint text-light-on-primary-tint dark:bg-dark-primary-tint dark:text-dark-on-primary-tint text-[11px] font-medium">
                            Confirmed
                          </span>
                        </div>
                      ))}
                  </div>
                </aside>
              </div>
            </>
          )}
        </main>
      </div>
    </div>
  );
}
