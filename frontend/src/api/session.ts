// Session client for the private auth routes. The session itself is an
// HttpOnly cookie the browser never exposes; the CSRF token is kept only
// in memory and re-read from /auth/me after a reload.

export type AccountRole = 'ADMIN' | 'WARD_OPERATOR';

export interface SessionUser {
  id: string;
  username: string;
  role: AccountRole;
  assignedWardId: string | null;
  csrfToken: string;
}

export class SignInError extends Error {
  constructor(message: string, readonly retryAfterSeconds?: number) {
    super(message);
    this.name = 'SignInError';
  }
}

const timeoutMs = 10_000;

function decodeUser(value: unknown): SessionUser {
  const v = value as Record<string, unknown> | null;
  const ok = typeof v === 'object' && v !== null &&
    typeof v.id === 'string' && v.id !== '' &&
    typeof v.username === 'string' && v.username !== '' &&
    (v.role === 'ADMIN' || v.role === 'WARD_OPERATOR') &&
    (v.role === 'ADMIN' ? v.assignedWardId === null : typeof v.assignedWardId === 'string' && v.assignedWardId !== '') &&
    typeof v.csrfToken === 'string' && v.csrfToken.length >= 16;
  if (!ok) throw new Error('The API returned an invalid session.');
  return v as unknown as SessionUser;
}

function requestID(response: Response) {
  const id = response.headers.get('X-Request-ID');
  return id ? ` Request ID: ${id}` : '';
}

/** Returns the current user, or null when signed out. */
export async function getSession(signal?: AbortSignal): Promise<SessionUser | null> {
  const response = await fetch('/api/v1/auth/me', {
    credentials: 'same-origin',
    headers: { Accept: 'application/json' },
    signal: signal ? AbortSignal.any([signal, AbortSignal.timeout(timeoutMs)]) : AbortSignal.timeout(timeoutMs),
  });
  if (response.status === 401) return null;
  if (!response.ok) throw new Error(`Sign-in status is unavailable (HTTP ${response.status}).${requestID(response)}`);
  return decodeUser(await response.json());
}

export async function signIn(username: string, password: string): Promise<SessionUser> {
  let response: Response;
  try {
    response = await fetch('/api/v1/auth/login', {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({ username, password }),
      signal: AbortSignal.timeout(timeoutMs),
    });
  } catch {
    throw new SignInError('Sign-in could not reach the server. Check your connection and try again.');
  }
  if (response.ok) return decodeUser(await response.json());
  switch (response.status) {
    case 400:
    case 401:
      throw new SignInError('Invalid username or password.');
    case 429: {
      const seconds = Number(response.headers.get('Retry-After'));
      const wait = Number.isFinite(seconds) && seconds > 0 ? seconds : undefined;
      const minutes = wait ? Math.max(1, Math.ceil(wait / 60)) : undefined;
      throw new SignInError(minutes ? `Too many attempts. Try again in ${minutes} minute${minutes === 1 ? '' : 's'}.` : 'Too many attempts. Try again later.', wait);
    }
    case 503:
      throw new SignInError(`Sign-in is not available right now.${requestID(response)}`);
    default:
      throw new SignInError(`Sign-in failed (HTTP ${response.status}).${requestID(response)}`);
  }
}

/** Ends the session. A session that is already gone counts as signed out. */
export async function signOut(csrfToken: string): Promise<void> {
  const response = await fetch('/api/v1/auth/logout', {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'X-CSRF-Token': csrfToken, Accept: 'application/json' },
    signal: AbortSignal.timeout(timeoutMs),
  });
  if (response.ok || response.status === 401) return;
  throw new Error(`Sign-out failed (HTTP ${response.status}).${requestID(response)}`);
}
