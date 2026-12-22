import { useEffect, useRef, useState } from 'react';
import { CheckCircle2, Diamond, Loader2 } from 'lucide-react';
import { getCurrentIstString } from '../data/observatoryData';
import {
  RouteKey,
  SimulationPhase,
  SimulationRun,
  SimulationScenario,
} from '../types';
import { BrandMark } from '../components/PublicHeader';

interface AdminSimulationLabViewProps {
  latestRun: SimulationRun;
  onStartRun: (run: SimulationRun) => void;
  onUpdateRun: (run: SimulationRun) => void;
  onNavigate: (route: RouteKey) => void;
}

const METRIC_OPTIONS = ['PM2.5 (µg/m³)', 'PM10 (µg/m³)', 'NO₂ (ppb)'];

export function AdminSimulationLabView({
  latestRun,
  onStartRun,
  onUpdateRun,
  onNavigate,
}: AdminSimulationLabViewProps) {
  const [scenario, setScenario] = useState<SimulationScenario>('POLLUTION_SPIKE');
  const [selectedMetrics, setSelectedMetrics] = useState<string[]>([
    'PM2.5 (µg/m³)',
    'PM10 (µg/m³)',
  ]);
  const [duration, setDuration] = useState<5 | 10>(5);
  const [snsOptIn, setSnsOptIn] = useState(false);
  const [isRunning, setIsRunning] = useState(false);
  const timersRef = useRef<number[]>([]);

  useEffect(() => {
    return () => {
      timersRef.current.forEach((id) => window.clearTimeout(id));
    };
  }, []);

  const toggleMetric = (m: string) => {
    setSelectedMetrics((prev) => {
      if (prev.includes(m)) {
        if (prev.length === 1) return prev; // Keep at least 1 metric
        return prev.filter((item) => item !== m);
      }
      if (prev.length >= 3) return prev;
      return [...prev, m];
    });
  };

  const handleRunSimulation = () => {
    if (isRunning) return;
    timersRef.current.forEach((id) => window.clearTimeout(id));
    timersRef.current = [];
    setIsRunning(true);

    const suffix = String(Math.floor(1000 + Math.random() * 8999));
    const alertSuffix = String(Math.floor(910 + Math.random() * 85));
    const nowIst = getCurrentIstString();
    const runId = `SIM-20261222-${suffix}`;
    const alertId = `DEMO-ALT-KAP-${alertSuffix}`;

    const baseRun: SimulationRun = {
      id: runId,
      scenario,
      stationId: 'kapra',
      stationLabel: 'ECIL Kapra · OAQ:344103',
      metrics: [...selectedMetrics],
      durationMinutes: duration,
      phase: 'QUEUED',
      windowIst: `${nowIst.replace(' IST', '')} (+${duration}m) IST`,
      samplesIngested: 0,
      totalSamples: duration,
      linkedAlertId: alertId,
      linkedAlertStation: 'ECIL Kapra',
      snsRequested: snsOptIn,
      snsStatus: snsOptIn ? 'PUBLISHED' : 'NOT_REQUESTED',
      createdAtIst: nowIst,
    };

    onStartRun(baseRun);

    const t1 = window.setTimeout(() => {
      onUpdateRun({
        ...baseRun,
        phase: 'PROCESSING',
        samplesIngested: Math.max(1, Math.floor(duration / 3)),
      });
    }, 650);

    const t2 = window.setTimeout(() => {
      onUpdateRun({
        ...baseRun,
        phase: 'PROCESSING',
        samplesIngested: Math.max(2, Math.floor((duration * 2) / 3)),
      });
    }, 1500);

    const t3 = window.setTimeout(() => {
      onUpdateRun({
        ...baseRun,
        phase: 'COMPLETED',
        samplesIngested: duration,
      });
      setIsRunning(false);
    }, 2400);

    timersRef.current = [t1, t2, t3];
  };

  const phases: SimulationPhase[] = ['QUEUED', 'PROCESSING', 'COMPLETED'];
  const currentPhaseIdx = phases.indexOf(latestRun.phase);

  return (
    <div className="min-h-screen bg-light-canvas dark:bg-dark-canvas">
      {/* Slim Violet-Purple DEMO Isolation Banner */}
      <div
        role="status"
        className="w-full bg-light-demo text-light-on-demo dark:bg-dark-demo dark:text-dark-on-demo py-2 px-4 lg:px-6"
      >
        <div className="max-w-[1440px] mx-auto flex items-center justify-center gap-2 text-center">
          <Diamond className="w-3.5 h-3.5 fill-current shrink-0" aria-hidden="true" />
          <span className="text-[12px] font-medium">
            DEMO ENVIRONMENT — Isolated synthetic replay, does not affect LIVE statistics
          </span>
        </div>
      </div>

      {/* Header */}
      <header className="min-h-[68px] bg-light-surface dark:bg-dark-surface border-b border-light-border dark:border-dark-border py-2.5">
        <div className="max-w-[1440px] mx-auto h-full px-4 lg:px-6 flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-3">
            <button
              type="button"
              onClick={() => onNavigate('overview')}
              className="flex items-center gap-2.5 cursor-pointer"
            >
              <BrandMark size="md" />
              <span className="font-headline text-[18px] font-semibold text-light-on-surface dark:text-dark-on-surface">
                UrbanPulse
              </span>
            </button>
            <span className="text-light-on-surface-muted dark:text-dark-on-surface-muted">/</span>
            <h1 className="font-headline text-[15px] font-semibold text-light-on-surface dark:text-dark-on-surface">
              Admin Simulation Lab
            </h1>
          </div>

          <div className="flex flex-wrap items-center gap-3">
            <span className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full bg-light-demo-tint text-light-on-demo-tint dark:bg-dark-demo-tint dark:text-dark-on-demo-tint text-[12px] font-medium">
              <Diamond className="w-3 h-3 fill-current" aria-hidden="true" />
              DEMO ISOLATED
            </span>
            <button
              type="button"
              onClick={() => onNavigate('overview')}
              className="px-3.5 py-1.5 rounded-lg border border-light-border dark:border-dark-border text-[13px] font-medium text-light-on-surface dark:text-dark-on-surface hover:bg-light-muted dark:hover:bg-dark-muted cursor-pointer"
            >
              Back to Public Overview
            </button>
          </div>
        </div>
      </header>

      <main className="max-w-[1440px] mx-auto px-4 lg:px-6 py-6">
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-stretch">
          {/* Left: Simulation Form Card (6 cols) */}
          <section
            aria-label="Configure synthetic simulation"
            className="lg:col-span-6 relative overflow-hidden bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-2xl p-6 shadow-sm flex flex-col justify-between gap-6"
          >
            <div className="absolute inset-x-0 top-0 h-0.5 bg-light-demo dark:bg-dark-demo" aria-hidden="true" />

            <div className="flex flex-col gap-5 pt-0.5">
              <div>
                <h2 className="font-headline text-[17px] font-semibold text-light-on-surface dark:text-dark-on-surface">
                  Synthetic Replay Configuration
                </h2>
                <p className="text-[13px] text-light-on-surface-muted dark:text-dark-on-surface-muted mt-0.5">
                  Isolated DEMO partition replay.
                </p>
              </div>

              <div className="flex flex-col gap-4">
                <label className="flex flex-col gap-1.5">
                  <span className="text-[12px] font-medium text-light-on-surface dark:text-dark-on-surface">
                    Scenario
                  </span>
                  <select
                    value={scenario}
                    onChange={(e) => setScenario(e.target.value as SimulationScenario)}
                    className="w-full px-3 py-2 rounded-lg bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border text-[14px]"
                  >
                    <option value="POLLUTION_SPIKE">POLLUTION_SPIKE</option>
                    <option value="NOISE_BREACH">NOISE_BREACH</option>
                    <option value="RECOVERY">RECOVERY</option>
                  </select>
                </label>

                <label className="flex flex-col gap-1.5">
                  <span className="text-[12px] font-medium text-light-on-surface dark:text-dark-on-surface">
                    Target Station
                  </span>
                  <input
                    type="text"
                    value="ECIL Kapra · OAQ:344103"
                    readOnly
                    className="w-full px-3 py-2 rounded-lg bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border text-[14px] tabular-nums"
                  />
                </label>

                <div className="flex flex-col gap-1.5">
                  <span className="text-[12px] font-medium text-light-on-surface dark:text-dark-on-surface">
                    Target Metrics (1–3)
                  </span>
                  <div className="flex flex-wrap gap-2">
                    {METRIC_OPTIONS.map((m) => {
                      const active = selectedMetrics.includes(m);
                      return (
                        <button
                          key={m}
                          type="button"
                          aria-pressed={active}
                          onClick={() => toggleMetric(m)}
                          className={`inline-flex items-center px-3 py-1.5 rounded-full border text-[12px] font-medium transition-colors cursor-pointer ${
                            active
                              ? 'bg-light-amber-tint text-light-on-amber-tint border-light-amber dark:bg-dark-amber-tint dark:text-dark-on-amber-tint dark:border-dark-amber'
                              : 'bg-light-muted text-light-on-surface-muted border-light-border dark:bg-dark-muted dark:text-dark-on-surface-muted dark:border-dark-border'
                          }`}
                        >
                          {m}
                        </button>
                      );
                    })}
                  </div>
                </div>

                <div className="flex flex-col gap-1.5">
                  <span className="text-[12px] font-medium text-light-on-surface dark:text-dark-on-surface">
                    Duration (60s interval)
                  </span>
                  <div className="grid grid-cols-2 gap-3">
                    {([5, 10] as const).map((d) => {
                      const active = duration === d;
                      return (
                        <button
                          key={d}
                          type="button"
                          aria-pressed={active}
                          onClick={() => setDuration(d)}
                          className={`py-2.5 px-3 rounded-lg border text-[14px] font-medium tabular-nums transition-colors cursor-pointer ${
                            active
                              ? 'bg-light-primary-tint text-light-on-primary-tint border-light-primary dark:bg-dark-primary-tint dark:text-dark-on-primary-tint dark:border-dark-primary'
                              : 'bg-light-surface text-light-on-surface-muted border-light-border dark:bg-dark-surface dark:text-dark-on-surface-muted dark:border-dark-border'
                          }`}
                        >
                          {d} min ({d} samples)
                        </button>
                      );
                    })}
                  </div>
                </div>

                <label className="flex items-center gap-3 p-3 rounded-xl bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border cursor-pointer">
                  <input
                    type="checkbox"
                    checked={snsOptIn}
                    onChange={(e) => setSnsOptIn(e.target.checked)}
                    className="w-4 h-4 rounded border-light-border text-light-primary focus:ring-light-primary"
                  />
                  <span className="text-[13px] text-light-on-surface dark:text-dark-on-surface">
                    Request test SNS notification to confirmed subscribers
                  </span>
                </label>
              </div>
            </div>

            <footer className="pt-4 border-t border-light-border dark:border-dark-border flex flex-wrap items-center justify-between gap-3">
              <span className="text-[13px] text-light-on-surface-muted dark:text-dark-on-surface-muted">
                60s interval · DEMO store
              </span>
              <button
                type="button"
                onClick={handleRunSimulation}
                disabled={isRunning}
                className="shrink-0 inline-flex items-center gap-2 px-6 py-2.5 rounded-lg bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary text-[14px] font-medium hover:opacity-90 disabled:opacity-60 transition-opacity cursor-pointer"
              >
                {isRunning && <Loader2 className="w-4 h-4 animate-spin" />}
                <span>{isRunning ? 'Running Replay...' : 'Run Simulation'}</span>
              </button>
            </footer>
          </section>

          {/* Right: Live Run Tracker Card (6 cols) */}
          <section
            aria-label="Live simulation run tracker"
            className="lg:col-span-6 relative overflow-hidden bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border rounded-2xl p-6 shadow-sm flex flex-col justify-between gap-6"
          >
            <div className="absolute inset-x-0 top-0 h-0.5 bg-light-primary dark:bg-dark-primary" aria-hidden="true" />

            <div className="flex flex-col gap-5 pt-0.5">
              <div className="flex items-start justify-between gap-3">
                <div>
                  <h2 className="font-headline text-[17px] font-semibold text-light-on-surface dark:text-dark-on-surface">
                    Live Run Tracker
                  </h2>
                  <p className="text-[13px] text-light-on-surface-muted dark:text-dark-on-surface-muted tabular-nums mt-0.5">
                    Run ID: {latestRun.id}
                  </p>
                </div>
                <span className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full bg-light-demo-tint text-light-on-demo-tint dark:bg-dark-demo-tint dark:text-dark-on-demo-tint text-[12px] font-medium">
                  <Diamond className="w-3 h-3 fill-current" aria-hidden="true" />
                  DEMO RUN
                </span>
              </div>

              {/* Phase Stepper: QUEUED -> PROCESSING -> COMPLETED */}
              <div aria-label="Simulation phase progress" className="grid grid-cols-3 gap-2.5">
                {phases.map((p, idx) => {
                  const isActivePhase = idx === currentPhaseIdx;
                  const isDonePhase = idx < currentPhaseIdx || latestRun.phase === 'COMPLETED';
                  return (
                    <div
                      key={p}
                      className={`p-3 rounded-xl border flex items-center gap-1.5 text-[12px] font-semibold ${
                        isActivePhase && latestRun.phase === 'COMPLETED'
                          ? 'bg-light-primary text-light-on-primary border-light-primary dark:bg-dark-primary dark:text-dark-on-primary dark:border-dark-primary'
                          : isActivePhase
                            ? 'bg-light-demo-tint text-light-on-demo-tint border-light-demo dark:bg-dark-demo-tint dark:text-dark-on-demo-tint dark:border-dark-demo'
                            : isDonePhase
                              ? 'bg-light-primary-tint text-light-on-primary-tint border-light-primary dark:bg-dark-primary-tint dark:text-dark-on-primary-tint dark:border-dark-primary'
                              : 'bg-light-muted text-light-on-surface-muted border-light-border dark:bg-dark-muted dark:text-dark-on-surface-muted dark:border-dark-border'
                      }`}
                    >
                      {isActivePhase && latestRun.phase === 'PROCESSING' ? (
                        <Loader2 className="w-4 h-4 animate-spin shrink-0" />
                      ) : (
                        <CheckCircle2 className="w-4 h-4 shrink-0" />
                      )}
                      <span className="truncate">{p}</span>
                    </div>
                  );
                })}
              </div>

              {/* Telemetry Summary Grid */}
              <div className="grid grid-cols-2 gap-3">
                <div className="p-3.5 rounded-xl bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border">
                  <span className="text-[12px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted block">
                    IST Replay Window
                  </span>
                  <span className="text-[15px] font-semibold tabular-nums block mt-0.5">
                    {latestRun.windowIst}
                  </span>
                </div>
                <div className="p-3.5 rounded-xl bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border">
                  <span className="text-[12px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted block">
                    Sample Counts
                  </span>
                  <span className="text-[15px] font-semibold tabular-nums block mt-0.5">
                    {latestRun.samplesIngested} / {latestRun.totalSamples} Ingested
                  </span>
                </div>
              </div>

              {/* Linked DEMO Alert */}
              <div className="p-3.5 rounded-xl border border-light-demo bg-light-demo-tint text-light-on-demo-tint dark:border-dark-demo dark:bg-dark-demo-tint dark:text-dark-on-demo-tint flex items-center justify-between gap-3">
                <div className="flex items-center gap-2.5 min-w-0">
                  <Diamond className="w-4 h-4 fill-current shrink-0" aria-hidden="true" />
                  <div className="min-w-0">
                    <span className="text-[12px] font-medium block">Linked DEMO Alert</span>
                    <span className="text-[15px] font-semibold tabular-nums block truncate">
                      {latestRun.linkedAlertId} · {latestRun.linkedAlertStation}
                    </span>
                  </div>
                </div>
                <button
                  type="button"
                  onClick={() => onNavigate('operator')}
                  className="px-3 py-1 rounded-full bg-light-demo text-light-on-demo dark:bg-dark-demo dark:text-dark-on-demo text-[12px] font-medium whitespace-nowrap cursor-pointer hover:opacity-90"
                >
                  Isolated · View
                </button>
              </div>

              {/* Independent SNS Notification Status */}
              <div className="p-3.5 rounded-xl bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border flex items-center justify-between gap-3">
                <div>
                  <span className="text-[12px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted block">
                    SNS Notification Status
                  </span>
                  <span className="text-[13px] text-light-on-surface dark:text-dark-on-surface block mt-0.5">
                    {latestRun.snsRequested
                      ? 'Test notification published to confirmed subscribers'
                      : 'Opt-in toggle was unchecked for this run'}
                  </span>
                </div>
                <span className="px-3 py-1 rounded-full bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border text-[12px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted whitespace-nowrap">
                  {latestRun.snsStatus}
                </span>
              </div>
            </div>
          </section>
        </div>
      </main>
    </div>
  );
}
