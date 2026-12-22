import { useCallback, useEffect, useState } from 'react';
import { getSession, signIn as requestSignIn, signOut as requestSignOut, type SessionUser } from './session';

export type SessionState =
  | { status: 'loading' }
  | { status: 'signedOut' }
  | { status: 'unavailable'; message: string }
  | { status: 'signedIn'; user: SessionUser };

export function useSession() {
  const [state, setState] = useState<SessionState>({ status: 'loading' });

  useEffect(() => {
    const controller = new AbortController();
    getSession(controller.signal)
      .then(user => setState(user ? { status: 'signedIn', user } : { status: 'signedOut' }))
      .catch((error: unknown) => {
        if (!controller.signal.aborted) {
          setState({ status: 'unavailable', message: error instanceof Error ? error.message : 'Sign-in status is unavailable.' });
        }
      });
    return () => controller.abort();
  }, []);

  const signIn = useCallback(async (username: string, password: string) => {
    const user = await requestSignIn(username, password);
    setState({ status: 'signedIn', user });
    return user;
  }, []);

  const signOut = useCallback(async () => {
    if (state.status !== 'signedIn') return;
    await requestSignOut(state.user.csrfToken);
    setState({ status: 'signedOut' });
  }, [state]);

  return { state, signIn, signOut };
}
