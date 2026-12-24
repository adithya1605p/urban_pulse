import { createRoot } from 'react-dom/client';
import PublicObservatory from './views/PublicObservatory';
import './index.css';

// Tier 1 Google Maps quota & auth failure guard (dispatches event handled in App.tsx)
const win = window as Window & { gm_authFailure?: () => void };
win.gm_authFailure = () => {
  window.dispatchEvent(new CustomEvent('gmp-quota-exceeded'));
};

const origConsoleError = console.error;
console.error = (...args: unknown[]) => {
  origConsoleError.apply(console, args);
  const msg = args.map((a) => String(a)).join(' ');
  if (msg.includes('OverQuotaMapError') || msg.includes('QuotaExceededError')) {
    window.dispatchEvent(new CustomEvent('gmp-quota-exceeded'));
  }
};

const root = createRoot(document.getElementById('root')!);
if (import.meta.env.DEV && import.meta.env.VITE_ENABLE_PROTOTYPE === 'true') {
  void import('./App').then(({ default: Prototype }) => root.render(
    <>
      <p className="bg-light-demo-tint p-2 text-center font-semibold text-light-on-demo-tint">
        Local prototype · all measurements and operator actions are simulated
      </p>
      <Prototype />
    </>,
  ));
} else {
  root.render(<PublicObservatory />);
}
