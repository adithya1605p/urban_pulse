import { ReactNode, useEffect, useState } from 'react';
import { APIProvider } from '@vis.gl/react-google-maps';
import {
  INITIAL_ALERTS,
  INITIAL_SIMULATION_RUN,
  INITIAL_STATIONS,
  INITIAL_SUBSCRIBERS,
  advanceIstMinutes,
  getCurrentIstString,
  simulateStationsTick,
} from './data/observatoryData';
import {
  MetricKey,
  OperatorAlert,
  RouteKey,
  SimulationRun,
  Station,
  Subscriber,
  TimeWindow,
  UserRole,
} from './types';
import { PublicHeader } from './components/PublicHeader';
import { SignInModal } from './components/SignInModal';
import { OverviewView } from './views/OverviewView';
import { MapView } from './views/MapView';
import { WardsView } from './views/WardsView';
import { CompareView } from './views/CompareView';
import { AdvisoriesView } from './views/AdvisoriesView';
import { MethodologyView } from './views/MethodologyView';
import { WardOperatorAlertsView } from './views/WardOperatorAlertsView';
import { AdminSimulationLabView } from './views/AdminSimulationLabView';
import { TvDisplayView } from './views/TvDisplayView';

const THEME_STORAGE_KEY = 'urbanpulse_theme';
const GOOGLE_MAPS_API_KEY = (import.meta.env.VITE_GOOGLE_MAPS_API_KEY as string | undefined) || '';

export default function App() {
  const [activeRoute, setActiveRoute] = useState<RouteKey>('overview');
  const [isDark, setIsDark] = useState<boolean>(() => {
    try {
      const saved = window.localStorage.getItem(THEME_STORAGE_KEY);
      return saved === 'dark';
    } catch {
      return false;
    }
  });
  const [role, setRole] = useState<UserRole>('PUBLIC');
  const [signInOpen, setSignInOpen] = useState(false);

  const [selectedStationId, setSelectedStationId] = useState<string>('sanathnagar');
  const [timeWindow, setTimeWindow] = useState<TimeWindow>('24h');
  const [metric, setMetric] = useState<MetricKey>('aqi');
  const [compareIds, setCompareIds] = useState<string[]>(['sanathnagar', 'kapra']);

  const [stations, setStations] = useState<Station[]>(INITIAL_STATIONS);
  const [isSimulating, setIsSimulating] = useState<boolean>(true);
  const [simTick, setSimTick] = useState<number>(0);
  const [simIstTime, setSimIstTime] = useState<string>('10:15 IST');

  const [alerts, setAlerts] = useState<OperatorAlert[]>(INITIAL_ALERTS);
  const [subscribers, setSubscribers] = useState<Subscriber[]>(INITIAL_SUBSCRIBERS);
  const [latestRun, setLatestRun] = useState<SimulationRun>(INITIAL_SIMULATION_RUN);
  const [lastSnsDispatchIst, setLastSnsDispatchIst] = useState<string>('09:42 IST');
  const [gmpQuotaExceeded, setGmpQuotaExceeded] = useState(false);

  // Listen for Google Maps auth/quota events dispatched from main.tsx
  useEffect(() => {
    const onQuota = () => setGmpQuotaExceeded(true);
    window.addEventListener('gmp-quota-exceeded', onQuota);
    return () => window.removeEventListener('gmp-quota-exceeded', onQuota);
  }, []);

  // Run smooth live environmental index simulation every 2.5s when enabled
  useEffect(() => {
    if (!isSimulating) return;
    const id = window.setInterval(() => {
      setSimTick((prev) => {
        const nextTick = prev + 1;
        const nextIst = advanceIstMinutes(10, 15, nextTick);
        setSimIstTime(nextIst);
        setStations((cur) => simulateStationsTick(cur, nextTick, nextIst));
        return nextTick;
      });
    }, 2500);
    return () => window.clearInterval(id);
  }, [isSimulating]);

  const handleStepSimulate = () => {
    const nextTick = simTick + 1;
    const nextIst = advanceIstMinutes(10, 15, nextTick);
    setSimTick(nextTick);
    setSimIstTime(nextIst);
    setStations((cur) => simulateStationsTick(cur, nextTick, nextIst));
  };

  const handleResetSimulate = () => {
    setSimTick(0);
    setSimIstTime('10:15 IST');
    setStations(INITIAL_STATIONS);
  };

  // Sync Tailwind v4 `.dark` class on <html>
  useEffect(() => {
    const root = document.documentElement;
    if (isDark) {
      root.classList.add('dark');
    } else {
      root.classList.remove('dark');
    }
    try {
      window.localStorage.setItem(THEME_STORAGE_KEY, isDark ? 'dark' : 'light');
    } catch {
      // ignore storage errors
    }
  }, [isDark]);

  // Support simple hash navigation so deep links like #display work
  useEffect(() => {
    const applyHash = () => {
      const hash = window.location.hash.replace('#', '').toLowerCase();
      const map: Record<string, RouteKey> = {
        overview: 'overview',
        map: 'map',
        wards: 'wards',
        compare: 'compare',
        advisories: 'advisories',
        methodology: 'methodology',
        operator: 'operator',
        alerts: 'operator',
        demo: 'admin',
        admin: 'admin',
        display: 'display',
      };
      if (hash && map[hash]) {
        setActiveRoute(map[hash]);
      }
    };
    applyHash();
    window.addEventListener('hashchange', applyHash);
    return () => window.removeEventListener('hashchange', applyHash);
  }, []);

  const handleNavigate = (route: RouteKey) => {
    setActiveRoute(route);
    window.scrollTo({ top: 0, behavior: 'auto' });
    try {
      window.history.replaceState(null, '', `#${route}`);
    } catch {
      // ignore history errors in sandboxed iframes
    }
  };

  const handleToggleCompare = (stationId: string) => {
    setCompareIds((prev) => {
      if (prev.includes(stationId)) {
        return prev.filter((id) => id !== stationId);
      }
      if (prev.length >= 4) {
        return [...prev.slice(1), stationId];
      }
      return [...prev, stationId];
    });
  };

  const handleAcknowledgeAlert = (alertId: string) => {
    const now = getCurrentIstString();
    setAlerts((prev) =>
      prev.map((a) =>
        a.id === alertId
          ? {
              ...a,
              status: 'Acknowledged',
              acknowledgedAtIst: now,
              acknowledgedBy: 'Ward Operator (Kapra)',
            }
          : a
      )
    );
  };

  const handleResolveAlert = (alertId: string) => {
    const now = getCurrentIstString();
    setAlerts((prev) =>
      prev.map((a) =>
        a.id === alertId
          ? {
              ...a,
              status: 'Resolved',
              resolvedAtIst: now,
            }
          : a
      )
    );
  };

  const handleToggleSubscriber = (subId: string) => {
    setSubscribers((prev) =>
      prev.map((s) => (s.id === subId ? { ...s, enabled: !s.enabled } : s))
    );
  };

  const handleStartSimulationRun = (run: SimulationRun) => {
    setLatestRun(run);
    if (run.snsRequested) {
      setLastSnsDispatchIst(run.createdAtIst);
    }
  };

  const handleUpdateSimulationRun = (run: SimulationRun) => {
    setLatestRun(run);
    if (run.phase === 'COMPLETED') {
      const observedValue =
        run.scenario === 'RECOVERY'
          ? '44 µg/m³'
          : run.scenario === 'NOISE_BREACH'
            ? '82 dBA'
            : '146 µg/m³';
      const newAlert: OperatorAlert = {
        id: run.linkedAlertId,
        stationId: run.stationId,
        stationName: 'ECIL Kapra',
        stationCode: 'OAQ:344103',
        ward: 'Kapra',
        severity: run.scenario === 'RECOVERY' ? 'Elevated Warning' : 'Critical Breach',
        dataset: 'DEMO',
        status: 'Active',
        metric: `${run.metrics[0].split(' ')[0]} (Synthetic)`,
        observed: observedValue,
        threshold: run.scenario === 'NOISE_BREACH' ? '65 dBA' : '90 µg/m³',
        detectedIst: run.createdAtIst,
        linkedRunId: run.id,
        note: `Synthetic ${run.scenario} replay alert isolated in DEMO store. Does not affect LIVE statistics.`,
      };
      setAlerts((prev) => {
        if (prev.some((a) => a.id === newAlert.id)) return prev;
        return [newAlert, ...prev];
      });
    }
  };

  const handleSelectRole = (nextRole: UserRole) => {
    setRole(nextRole);
    setSignInOpen(false);
    if (nextRole === 'WARD_OPERATOR') {
      handleNavigate('operator');
    } else if (nextRole === 'ADMIN') {
      handleNavigate('admin');
    } else {
      handleNavigate('overview');
    }
  };

  const quotaBanner = gmpQuotaExceeded ? (
    <div className="bg-amber-50 border-b border-amber-200 text-amber-900 px-4 py-2.5 text-xs md:text-sm text-center sticky top-0 z-50 shadow-sm">
      <span>
        Google Maps Platform quota reached. If you are the app owner, visit{' '}
        <a
          href="https://developers.google.com/maps/ai/ai-studio?utm_campaign=gmp_mcp_codeassist_v1_aistudio#quota_exceeded_errors"
          target="_blank"
          rel="noopener noreferrer"
          className="underline font-semibold text-amber-950 hover:text-amber-800"
        >
          maps developer site
        </a>{' '}
        for instructions to update your account.
      </span>
    </div>
  ) : null;

  const wrapWithMaps = (content: ReactNode) => {
    if (!GOOGLE_MAPS_API_KEY) {
      return (
        <>
          {quotaBanner}
          {content}
        </>
      );
    }
    return (
      <APIProvider
        apiKey={GOOGLE_MAPS_API_KEY}
        libraries={['marker']}
        language="en"
        region="IN"
      >
        {quotaBanner}
        {content}
      </APIProvider>
    );
  };

  // Dedicated standalone full-viewport screens (match Stitch exports)
  if (activeRoute === 'display') {
    return wrapWithMaps(
      <TvDisplayView
        stations={stations}
        selectedStationId={selectedStationId}
        onSelectStation={setSelectedStationId}
        onNavigate={handleNavigate}
        simulating={isSimulating}
        istTime={simIstTime}
      />
    );
  }

  if (activeRoute === 'operator') {
    return (
      <>
        {quotaBanner}
        <WardOperatorAlertsView
          alerts={alerts}
          onAcknowledgeAlert={handleAcknowledgeAlert}
          onResolveAlert={handleResolveAlert}
          subscribers={subscribers}
          onToggleSubscriber={handleToggleSubscriber}
          onNavigate={handleNavigate}
          isDark={isDark}
          onToggleTheme={() => setIsDark((v) => !v)}
          lastSnsDispatchIst={lastSnsDispatchIst}
        />
        <SignInModal
          open={signInOpen}
          currentRole={role}
          onClose={() => setSignInOpen(false)}
          onSelectRole={handleSelectRole}
        />
      </>
    );
  }

  if (activeRoute === 'admin') {
    return (
      <>
        {quotaBanner}
        <AdminSimulationLabView
          latestRun={latestRun}
          onStartRun={handleStartSimulationRun}
          onUpdateRun={handleUpdateSimulationRun}
          onNavigate={handleNavigate}
        />
        <SignInModal
          open={signInOpen}
          currentRole={role}
          onClose={() => setSignInOpen(false)}
          onSelectRole={handleSelectRole}
        />
      </>
    );
  }

  // Standard Public Observatory Shell
  return wrapWithMaps(
    <div className="min-h-screen bg-light-canvas dark:bg-dark-canvas text-light-on-surface dark:text-dark-on-surface transition-colors duration-150">
      <PublicHeader
        activeRoute={activeRoute}
        onNavigate={handleNavigate}
        isDark={isDark}
        onToggleTheme={() => setIsDark((v) => !v)}
        role={role}
        onOpenSignIn={() => setSignInOpen(true)}
        compareCount={compareIds.length}
      />

      {activeRoute === 'overview' && (
        <OverviewView
          stations={stations}
          selectedStationId={selectedStationId}
          onSelectStation={setSelectedStationId}
          timeWindow={timeWindow}
          onChangeTimeWindow={setTimeWindow}
          metric={metric}
          onChangeMetric={setMetric}
          compareIds={compareIds}
          onToggleCompare={handleToggleCompare}
          onNavigate={handleNavigate}
          isDark={isDark}
          demoAlertId={latestRun.linkedAlertId}
          simulating={isSimulating}
          onToggleSimulate={() => setIsSimulating((v) => !v)}
          onStepSimulate={handleStepSimulate}
          onResetSimulate={handleResetSimulate}
          istTime={simIstTime}
        />
      )}

      {activeRoute === 'map' && (
        <MapView
          stations={stations}
          selectedStationId={selectedStationId}
          onSelectStation={setSelectedStationId}
          metric={metric}
          onChangeMetric={setMetric}
          isDark={isDark}
          onToggleCompare={handleToggleCompare}
          compareIds={compareIds}
          demoAlertId={latestRun.linkedAlertId}
          simulating={isSimulating}
          onToggleSimulate={() => setIsSimulating((v) => !v)}
          onStepSimulate={handleStepSimulate}
          onResetSimulate={handleResetSimulate}
          istTime={simIstTime}
        />
      )}

      {activeRoute === 'wards' && (
        <WardsView
          stations={stations}
          onSelectStation={setSelectedStationId}
          onNavigate={handleNavigate}
        />
      )}

      {activeRoute === 'compare' && (
        <CompareView
          stations={stations}
          compareIds={compareIds}
          onToggleCompare={handleToggleCompare}
          metric={metric}
          onChangeMetric={setMetric}
          timeWindow={timeWindow}
          onChangeTimeWindow={setTimeWindow}
          isDark={isDark}
        />
      )}

      {activeRoute === 'advisories' && (
        <AdvisoriesView
          stations={stations}
          alerts={alerts}
          onNavigate={handleNavigate}
        />
      )}

      {activeRoute === 'methodology' && <MethodologyView />}

      <SignInModal
        open={signInOpen}
        currentRole={role}
        onClose={() => setSignInOpen(false)}
        onSelectRole={handleSelectRole}
      />
    </div>
  );
}
