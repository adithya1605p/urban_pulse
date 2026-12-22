import { useEffect, useRef, useState, type FormEvent } from 'react';
import { LogIn, LogOut, UserRound, X } from 'lucide-react';
import { SignInError, type AccountRole } from '../api/session';
import type { SessionState } from '../api/useSession';

const control = 'inline-flex items-center gap-2 rounded-lg border border-light-border bg-light-surface px-3 py-2 font-medium dark:border-dark-border dark:bg-dark-muted';
const field = 'w-full rounded-lg border border-light-border bg-light-surface px-3 py-2 dark:border-dark-border dark:bg-dark-muted';
const muted = 'text-light-on-surface-muted dark:text-dark-on-surface-muted';
const alert = 'rounded-lg bg-light-coral-tint px-3 py-2 text-light-on-coral-tint dark:bg-dark-coral-tint dark:text-dark-on-coral-tint';

export const roleLabel: Record<AccountRole, string> = { ADMIN: 'Administrator', WARD_OPERATOR: 'Ward operator' };

interface AccountControlProps {
  state: SessionState;
  onSignIn: (username: string, password: string) => Promise<unknown>;
  onSignOut: () => Promise<void>;
}

/** Header control: a sign-in dialog when signed out, an account menu when signed in. */
export function AccountControl({ state, onSignIn, onSignOut }: AccountControlProps) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [menuOpen, setMenuOpen] = useState(false);

  const menu = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (state.status === 'signedIn') dialog.current?.close();
  }, [state.status]);

  useEffect(() => {
    if (!menuOpen) return;
    const close = (event: Event) => {
      if (event instanceof KeyboardEvent ? event.key === 'Escape' : !menu.current?.contains(event.target as Node)) setMenuOpen(false);
    };
    document.addEventListener('pointerdown', close);
    document.addEventListener('keydown', close);
    return () => {
      document.removeEventListener('pointerdown', close);
      document.removeEventListener('keydown', close);
    };
  }, [menuOpen]);

  const open = () => {
    setError('');
    dialog.current?.showModal();
  };

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    const username = String(data.get('username') ?? '').trim();
    const password = String(data.get('password') ?? '');
    if (!username || !password) {
      setError('Enter your username and password.');
      return;
    }
    setBusy(true);
    setError('');
    try {
      await onSignIn(username, password);
      form.reset();
    } catch (failure) {
      setError(failure instanceof SignInError || failure instanceof Error ? failure.message : 'Sign-in failed.');
      const passwordInput = form.elements.namedItem('password');
      if (passwordInput instanceof HTMLInputElement) {
        passwordInput.value = '';
        passwordInput.focus();
      }
    } finally {
      setBusy(false);
    }
  };

  const signOut = async () => {
    setBusy(true);
    try {
      await onSignOut();
      setMenuOpen(false);
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : 'Sign-out failed.');
    } finally {
      setBusy(false);
    }
  };

  if (state.status === 'loading') {
    return <span className={`${control} opacity-60`} aria-live="polite"><UserRound size={18} aria-hidden="true" /><span className="sr-only">Checking sign-in</span></span>;
  }

  if (state.status === 'signedIn') {
    const { user } = state;
    return (
      <div className="relative" ref={menu}>
        <button type="button" className={control} aria-haspopup="true" aria-expanded={menuOpen} onClick={() => setMenuOpen(value => !value)}>
          <UserRound size={18} aria-hidden="true" />
          <span className="max-w-[10rem] truncate">{user.username}</span>
        </button>
        {menuOpen && (
          <div className="absolute right-0 z-20 mt-2 w-64 rounded-xl border border-light-border bg-light-surface p-4 shadow-lg dark:border-dark-border dark:bg-dark-surface">
            <p className="font-semibold">{user.username}</p>
            <p className={muted}>{roleLabel[user.role]}{user.assignedWardId ? ` · Ward ${user.assignedWardId}` : ''}</p>
            {error && <p role="alert" className={`${alert} mt-2`}>{error}</p>}
            <button type="button" className={`${control} mt-3 w-full justify-center`} onClick={signOut} disabled={busy}>
              <LogOut size={18} aria-hidden="true" /> {busy ? 'Signing out…' : 'Sign out'}
            </button>
          </div>
        )}
      </div>
    );
  }

  return (
    <>
      <button type="button" className={control} onClick={open} disabled={state.status === 'unavailable'}
        title={state.status === 'unavailable' ? state.message : undefined}>
        <LogIn size={18} aria-hidden="true" /> Sign in
      </button>
      <dialog ref={dialog} aria-labelledby="sign-in-title"
        className="m-auto w-[min(24rem,calc(100vw-2rem))] rounded-2xl border border-light-border bg-light-surface p-0 text-light-on-surface backdrop:bg-black/40 dark:border-dark-border dark:bg-dark-surface dark:text-dark-on-surface">
        <form method="dialog" onSubmit={submit} className="grid gap-4 p-6" noValidate>
          <div className="flex items-start justify-between gap-3">
            <div>
              <h2 id="sign-in-title" className="font-headline text-xl font-bold">Sign in</h2>
              <p className={muted}>For ward operators and administrators. Public data needs no account.</p>
            </div>
            <button type="button" aria-label="Close" className="rounded-lg p-1" onClick={() => dialog.current?.close()}><X size={18} /></button>
          </div>
          <label className="grid gap-1 font-medium">
            Username
            <input name="username" autoComplete="username" autoCapitalize="none" spellCheck={false} required maxLength={64} className={field} />
          </label>
          <label className="grid gap-1 font-medium">
            Password
            <input name="password" type="password" autoComplete="current-password" required maxLength={128} className={field} />
          </label>
          {error && <p role="alert" className={alert}>{error}</p>}
          <button type="submit" disabled={busy}
            className="rounded-lg bg-light-primary px-4 py-2 font-semibold text-light-on-primary disabled:opacity-60 dark:bg-dark-primary dark:text-dark-on-primary">
            {busy ? 'Signing in…' : 'Sign in'}
          </button>
        </form>
      </dialog>
    </>
  );
}
