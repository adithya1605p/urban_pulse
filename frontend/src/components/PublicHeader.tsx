import { useState } from 'react';
import { Menu, Moon, Sun, X } from 'lucide-react';
import { RouteKey, UserRole } from '../types';

interface PublicHeaderProps {
  activeRoute: RouteKey;
  onNavigate: (route: RouteKey) => void;
  isDark: boolean;
  onToggleTheme: () => void;
  role: UserRole;
  onOpenSignIn: () => void;
  compareCount: number;
}

const NAV_ITEMS: { key: RouteKey; label: string }[] = [
  { key: 'overview', label: 'Overview' },
  { key: 'map', label: 'Map' },
  { key: 'wards', label: 'Wards' },
  { key: 'compare', label: 'Compare' },
  { key: 'advisories', label: 'Advisories' },
  { key: 'methodology', label: 'Methodology' },
  { key: 'admin', label: 'Demo' },
  { key: 'display', label: 'TV Display' },
];

export function BrandMark({ size = 'md' }: { size?: 'sm' | 'md' | 'lg' }) {
  const boxClass =
    size === 'lg'
      ? 'w-14 h-14 rounded-md'
      : size === 'sm'
        ? 'w-7 h-7 rounded-sm'
        : 'w-9 h-9 rounded-md';
  const iconSize = size === 'lg' ? 30 : size === 'sm' ? 16 : 20;

  return (
    <span
      className={`inline-flex items-center justify-center shrink-0 bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary ${boxClass}`}
      aria-hidden="true"
    >
      <svg
        width={iconSize}
        height={iconSize}
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="2.4"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <polyline points="2 12 6 12 9 4 14 20 17 12 22 12" />
      </svg>
    </span>
  );
}

export function PublicHeader({
  activeRoute,
  onNavigate,
  isDark,
  onToggleTheme,
  role,
  onOpenSignIn,
  compareCount,
}: PublicHeaderProps) {
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false);

  const handleNav = (route: RouteKey) => {
    setMobileMenuOpen(false);
    onNavigate(route);
  };

  return (
    <>
      <header className="sticky top-0 z-30 h-[54px] lg:h-[58px] bg-light-surface dark:bg-dark-surface border-b border-light-border dark:border-dark-border transition-colors duration-150">
        <div className="max-w-[1440px] mx-auto h-full px-4 lg:px-6 flex items-center justify-between gap-3">
          {/* Left: Mobile menu button + Brand */}
          <div className="flex items-center gap-2 shrink-0">
            <button
              type="button"
              onClick={() => setMobileMenuOpen((v) => !v)}
              aria-label={mobileMenuOpen ? 'Close navigation menu' : 'Open navigation menu'}
              aria-expanded={mobileMenuOpen}
              className="lg:hidden inline-flex items-center justify-center w-9 h-9 rounded-lg bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border text-light-on-surface dark:text-dark-on-surface hover:opacity-90"
            >
              {mobileMenuOpen ? <X className="w-5 h-5" /> : <Menu className="w-5 h-5" />}
            </button>

            <button
              type="button"
              onClick={() => handleNav('overview')}
              className="flex items-center gap-2.5 text-left shrink-0 cursor-pointer"
            >
              <span className="hidden sm:inline-flex">
                <BrandMark size="md" />
              </span>
              <span className="sm:hidden inline-flex">
                <BrandMark size="sm" />
              </span>
              <span className="flex flex-col leading-tight">
                <span className="font-headline text-[15px] font-semibold tracking-[-0.01em] text-light-on-surface dark:text-dark-on-surface whitespace-nowrap">
                  UrbanPulse
                </span>
                <span className="hidden sm:block text-[10.5px] font-medium text-light-on-surface-muted dark:text-dark-on-surface-muted whitespace-nowrap">
                  Hyderabad, Telangana
                </span>
              </span>
            </button>
          </div>

          {/* Center Nav (Desktop) */}
          <nav
            aria-label="Primary navigation"
            className="hidden lg:flex items-center gap-1 overflow-x-auto"
          >
            {NAV_ITEMS.map((item) => {
              const isActive =
                activeRoute === item.key ||
                (item.key === 'advisories' && activeRoute === 'operator');
              return (
                <button
                  key={item.key}
                  type="button"
                  onClick={() => handleNav(item.key)}
                  aria-current={isActive ? 'page' : undefined}
                  className={`px-2.5 py-1.5 rounded-lg text-[12.5px] font-medium whitespace-nowrap shrink-0 transition-colors duration-150 cursor-pointer ${
                    isActive
                      ? 'bg-light-primary-tint text-light-on-primary-tint dark:bg-dark-primary-tint dark:text-dark-on-primary-tint'
                      : 'text-light-on-surface-muted dark:text-dark-on-surface-muted hover:bg-light-muted dark:hover:bg-dark-muted hover:text-light-on-surface dark:hover:text-dark-on-surface'
                  }`}
                >
                  {item.label}
                  {item.key === 'compare' && compareCount > 0 ? (
                    <span className="ml-1 text-[11px] tabular-nums opacity-80">
                      ({compareCount})
                    </span>
                  ) : null}
                </button>
              );
            })}
          </nav>

          {/* Right Actions */}
          <div className="flex items-center gap-2 sm:gap-3 shrink-0">
            <button
              type="button"
              onClick={onToggleTheme}
              aria-label={isDark ? 'Switch to light theme' : 'Switch to dark theme'}
              className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full bg-light-muted dark:bg-dark-muted border border-light-border dark:border-dark-border text-light-on-surface dark:text-dark-on-surface text-[11px] font-medium whitespace-nowrap shrink-0 hover:opacity-90 transition-opacity duration-150 cursor-pointer"
            >
              {isDark ? (
                <>
                  <Moon className="w-3 h-3" aria-hidden="true" />
                  <span>Dark</span>
                </>
              ) : (
                <>
                  <Sun className="w-3 h-3" aria-hidden="true" />
                  <span>Light</span>
                </>
              )}
            </button>

            <button
              type="button"
              onClick={onOpenSignIn}
              className="hidden sm:inline-flex items-center justify-center px-3 py-1.5 rounded-lg bg-light-surface dark:bg-dark-surface text-light-on-surface dark:text-dark-on-surface border border-light-border dark:border-dark-border text-[12.5px] font-medium whitespace-nowrap shrink-0 hover:bg-light-muted dark:hover:bg-dark-muted transition-colors duration-150 cursor-pointer"
            >
              {role === 'WARD_OPERATOR'
                ? 'Operator'
                : role === 'ADMIN'
                  ? 'Admin'
                  : 'Sign in'}
            </button>
          </div>
        </div>
      </header>

      {/* Mobile Navigation Drawer */}
      {mobileMenuOpen && (
        <div className="lg:hidden fixed inset-0 z-40 flex">
          <button
            type="button"
            aria-label="Close menu backdrop"
            onClick={() => setMobileMenuOpen(false)}
            className="fixed inset-0 bg-black/40"
          />
          <nav
            aria-label="Mobile navigation"
            className="relative z-10 w-72 max-w-[82vw] h-full bg-light-surface dark:bg-dark-surface border-r border-light-border dark:border-dark-border p-4 flex flex-col justify-between shadow-lg"
          >
            <div className="flex flex-col gap-4">
              <div className="flex items-center justify-between pb-3 border-b border-light-border dark:border-dark-border">
                <div className="flex items-center gap-2">
                  <BrandMark size="sm" />
                  <span className="font-headline text-[16px] font-semibold">UrbanPulse</span>
                </div>
                <button
                  type="button"
                  onClick={() => setMobileMenuOpen(false)}
                  aria-label="Close menu"
                  className="p-1.5 rounded-lg hover:bg-light-muted dark:hover:bg-dark-muted"
                >
                  <X className="w-5 h-5" />
                </button>
              </div>

              <div className="flex flex-col gap-1">
                {NAV_ITEMS.map((item) => {
                  const isActive = activeRoute === item.key;
                  return (
                    <button
                      key={item.key}
                      type="button"
                      onClick={() => handleNav(item.key)}
                      className={`w-full text-left px-3 py-2.5 rounded-lg text-[14px] font-medium transition-colors ${
                        isActive
                          ? 'bg-light-primary-tint text-light-on-primary-tint dark:bg-dark-primary-tint dark:text-dark-on-primary-tint'
                          : 'text-light-on-surface-muted dark:text-dark-on-surface-muted hover:bg-light-muted dark:hover:bg-dark-muted'
                      }`}
                    >
                      {item.label}
                      {item.key === 'compare' && compareCount > 0
                        ? ` (${compareCount})`
                        : ''}
                    </button>
                  );
                })}
                <button
                  type="button"
                  onClick={() => handleNav('operator')}
                  className={`w-full text-left px-3 py-2.5 rounded-lg text-[14px] font-medium transition-colors ${
                    activeRoute === 'operator'
                      ? 'bg-light-primary-tint text-light-on-primary-tint dark:bg-dark-primary-tint dark:text-dark-on-primary-tint'
                      : 'text-light-on-surface-muted dark:text-dark-on-surface-muted hover:bg-light-muted dark:hover:bg-dark-muted'
                  }`}
                >
                  Operator Alerts
                </button>
              </div>
            </div>

            <div className="pt-3 border-t border-light-border dark:border-dark-border">
              <button
                type="button"
                onClick={() => {
                  setMobileMenuOpen(false);
                  onOpenSignIn();
                }}
                className="w-full py-2.5 px-4 rounded-lg bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary text-[14px] font-medium"
              >
                {role === 'PUBLIC' ? 'Sign in / Switch Role' : `Role: ${role}`}
              </button>
            </div>
          </nav>
        </div>
      )}
    </>
  );
}
