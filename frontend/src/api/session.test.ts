import { afterEach, describe, expect, test } from 'bun:test';
import { getSession, signIn, SignInError, signOut } from './session';

const realFetch = globalThis.fetch;
const calls: { url: string; init?: RequestInit }[] = [];
function respond(status: number, body?: unknown, headers: Record<string, string> = {}) {
  globalThis.fetch = (async (url: string, init?: RequestInit) => {
    calls.push({ url, init });
    return new Response(body === undefined ? null : JSON.stringify(body), { status, headers });
  }) as typeof fetch;
}
afterEach(() => {
  globalThis.fetch = realFetch;
  calls.length = 0;
});

const admin = { id: 'usr_1', username: 'ops.admin', role: 'ADMIN', assignedWardId: null, csrfToken: 'c'.repeat(43) };
const operator = { id: 'usr_2', username: 'ward.op', role: 'WARD_OPERATOR', assignedWardId: 'GHMC-1', csrfToken: 'd'.repeat(43) };

describe('getSession', () => {
  test('401 means signed out', async () => {
    respond(401, { code: 'UNAUTHENTICATED' });
    expect(await getSession()).toBeNull();
    expect(calls[0].url).toBe('/api/v1/auth/me');
    expect(calls[0].init?.credentials).toBe('same-origin');
  });
  test('valid users decode', async () => {
    respond(200, operator);
    expect(await getSession()).toEqual(operator as never);
  });
  test('invalid role scope is rejected', async () => {
    for (const bad of [{ ...admin, assignedWardId: 'W' }, { ...operator, assignedWardId: null }, { ...admin, role: 'PUBLIC' }, { ...admin, csrfToken: '' }]) {
      respond(200, bad);
      await expect(getSession()).rejects.toThrow('invalid session');
    }
  });
  test('server errors are reported with the request ID', async () => {
    respond(503, {}, { 'X-Request-ID': 'req-1' });
    await expect(getSession()).rejects.toThrow('req-1');
  });
});

describe('signIn', () => {
  test('posts JSON and never sends the password anywhere else', async () => {
    respond(200, admin);
    expect((await signIn('ops.admin', 'a long passphrase')).username).toBe('ops.admin');
    expect(calls[0].url).toBe('/api/v1/auth/login');
    expect(calls[0].init?.method).toBe('POST');
    expect(JSON.parse(String(calls[0].init?.body))).toEqual({ username: 'ops.admin', password: 'a long passphrase' });
  });
  test('failures map to generic messages', async () => {
    respond(401, { code: 'INVALID_CREDENTIALS' });
    await expect(signIn('x', 'y')).rejects.toThrow('Invalid username or password.');
    respond(429, {}, { 'Retry-After': '61' });
    const limited = await signIn('x', 'y').catch((error: unknown) => error);
    expect(limited).toBeInstanceOf(SignInError);
    expect((limited as SignInError).message).toBe('Too many attempts. Try again in 2 minutes.');
    expect((limited as SignInError).retryAfterSeconds).toBe(61);
    respond(503, {});
    await expect(signIn('x', 'y')).rejects.toThrow('not available');
  });
  test('network failure is reported without details', async () => {
    globalThis.fetch = (async () => { throw new TypeError('boom'); }) as unknown as typeof fetch;
    await expect(signIn('x', 'y')).rejects.toThrow('could not reach the server');
  });
});

describe('signOut', () => {
  test('sends the CSRF header; 401 counts as signed out', async () => {
    respond(204);
    await signOut('token-123');
    expect(new Headers(calls[0].init?.headers).get('X-CSRF-Token')).toBe('token-123');
    respond(401, {});
    await signOut('token-123');
    respond(403, {});
    await expect(signOut('bad')).rejects.toThrow('HTTP 403');
  });
});
