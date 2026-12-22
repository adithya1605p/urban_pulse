import { ShieldCheck, SlidersHorizontal, User, X } from 'lucide-react';
import { UserRole } from '../types';

interface SignInModalProps {
  open: boolean;
  currentRole: UserRole;
  onClose: () => void;
  onSelectRole: (role: UserRole) => void;
}

export function SignInModal({ open, currentRole, onClose, onSelectRole }: SignInModalProps) {
  if (!open) return null;

  const roles: {
    role: UserRole;
    title: string;
    subtitle: string;
    actionLabel: string;
    icon: typeof User;
  }[] = [
    {
      role: 'PUBLIC',
      title: 'Public Citizen',
      subtitle: 'Read-only access to Hyderabad Region Overview, Map, Wards, Compare, and Advisories.',
      actionLabel: 'Continue as Public',
      icon: User,
    },
    {
      role: 'WARD_OPERATOR',
      title: 'Ward Operator (Kapra)',
      subtitle: 'Assigned alerts workspace, alert acknowledgement logging, and SNS notification preferences.',
      actionLabel: 'Open Ward Operator Alerts',
      icon: ShieldCheck,
    },
    {
      role: 'ADMIN',
      title: 'Simulation Lab Admin',
      subtitle: 'Launch isolated synthetic DEMO replay runs without modifying LIVE telemetry or KPIs.',
      actionLabel: 'Open Admin Simulation Lab',
      icon: SlidersHorizontal,
    },
  ];

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center p-4"
      role="dialog"
      aria-modal="true"
      aria-labelledby="signin-title"
    >
      <button
        type="button"
        aria-label="Close sign in dialog"
        onClick={onClose}
        className="fixed inset-0 bg-black/50 backdrop-blur-[1px]"
      />
      <div className="relative z-10 w-full max-w-lg rounded-2xl bg-light-surface dark:bg-dark-surface border border-light-border dark:border-dark-border p-6 shadow-xl flex flex-col gap-5">
        <div className="flex items-start justify-between gap-4">
          <div>
            <h2
              id="signin-title"
              className="font-headline text-[20px] font-semibold text-light-on-surface dark:text-dark-on-surface"
            >
              UrbanPulse Access Mode
            </h2>
            <p className="text-[13px] text-light-on-surface-muted dark:text-dark-on-surface-muted mt-1">
              Select a workspace role to explore the fixture environment.
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close"
            className="p-1.5 rounded-lg text-light-on-surface-muted dark:text-dark-on-surface-muted hover:bg-light-muted dark:hover:bg-dark-muted cursor-pointer"
          >
            <X className="w-5 h-5" />
          </button>
        </div>

        <div className="flex flex-col gap-3">
          {roles.map((r) => {
            const Icon = r.icon;
            const isCurrent = currentRole === r.role;
            return (
              <button
                key={r.role}
                type="button"
                onClick={() => onSelectRole(r.role)}
                className={`text-left p-4 rounded-xl border transition-colors duration-150 flex items-start gap-3.5 cursor-pointer ${
                  isCurrent
                    ? 'bg-light-primary-tint dark:bg-dark-primary-tint border-light-primary dark:border-dark-primary'
                    : 'bg-light-surface dark:bg-dark-surface border-light-border dark:border-dark-border hover:bg-light-muted dark:hover:bg-dark-muted'
                }`}
              >
                <span className="inline-flex items-center justify-center w-10 h-10 rounded-full bg-light-muted dark:bg-dark-muted text-light-primary dark:text-dark-primary shrink-0">
                  <Icon className="w-5 h-5" aria-hidden="true" />
                </span>
                <div className="flex-1 min-w-0">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-[15px] font-semibold text-light-on-surface dark:text-dark-on-surface">
                      {r.title}
                    </span>
                    {isCurrent && (
                      <span className="text-[12px] font-medium text-light-primary dark:text-dark-primary">
                        Current
                      </span>
                    )}
                  </div>
                  <p className="text-[13px] text-light-on-surface-muted dark:text-dark-on-surface-muted mt-0.5">
                    {r.subtitle}
                  </p>
                  <span className="inline-block mt-2 text-[12px] font-semibold text-light-primary dark:text-dark-primary">
                    {r.actionLabel} →
                  </span>
                </div>
              </button>
            );
          })}
        </div>
      </div>
    </div>
  );
}
