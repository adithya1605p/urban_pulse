import { afterAll, beforeAll, describe, expect, test } from 'bun:test';
import { mkdir, mkdtemp, rm, symlink, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { createStaticHandler } from './handler.ts';

let base: string;
let handle: (request: Request) => Promise<Response>;
const get = (p: string, method = 'GET') => handle(new Request('http://127.0.0.1:3000' + p, { method }));

beforeAll(async () => {
  base = await mkdtemp(path.join(tmpdir(), 'up-web-'));
  const dist = path.join(base, 'dist');
  await mkdir(path.join(dist, 'assets'), { recursive: true });
  await writeFile(path.join(dist, 'index.html'), '<!doctype html><div id="root"></div>');
  await writeFile(path.join(dist, 'assets', 'index-abc.js'), 'console.log(1)');
  await writeFile(path.join(dist, 'favicon.svg'), '<svg/>');
  await writeFile(path.join(dist, '.env'), 'SECRET=1');
  await writeFile(path.join(base, 'outside.txt'), 'outside');
  await symlink(path.join(base, 'outside.txt'), path.join(dist, 'escape.txt'));
  handle = await createStaticHandler({ distDir: dist });
});

afterAll(async () => {
  await rm(base, { recursive: true, force: true });
});

describe('static handler', () => {
  test('healthz', async () => {
    const response = await get('/healthz');
    expect(response.status).toBe(200);
    expect(await response.text()).toBe('ok\n');
    expect(response.headers.get('cache-control')).toBe('no-store');
  });

  test('api paths are JSON 404s, never the SPA shell', async () => {
    for (const p of ['/api', '/api/v1/public/stations', '/api/v2/x', '/api/v1/auth/login']) {
      for (const method of ['GET', 'POST']) {
        const response = await get(p, method);
        expect(response.status).toBe(404);
        expect(response.headers.get('content-type')).toContain('application/json');
        expect(await response.text()).not.toContain('<!doctype');
      }
    }
  });

  test('hashed assets are immutable', async () => {
    const response = await get('/assets/index-abc.js');
    expect(response.status).toBe(200);
    expect(response.headers.get('content-type')).toContain('text/javascript');
    expect(response.headers.get('cache-control')).toContain('immutable');
  });

  test('SPA fallback revalidates', async () => {
    for (const p of ['/', '/index.html', '/operator/wards/GHMC-1', '/login']) {
      const response = await get(p);
      expect(response.status).toBe(200);
      expect(response.headers.get('content-type')).toContain('text/html');
      expect(response.headers.get('cache-control')).toBe('no-cache');
    }
  });

  test('missing files with extensions are 404', async () => {
    expect((await get('/assets/missing.js')).status).toBe(404);
  });

  test('traversal, dotfiles and symlink escapes are refused', async () => {
    for (const p of ['/../outside.txt', '/%2e%2e/outside.txt', '/assets/%2e%2e/%2e%2e/outside.txt', '/.env', '/escape.txt', '/%2e%65nv']) {
      const response = await get(p);
      expect([400, 404]).toContain(response.status);
      expect(await response.text()).not.toContain('outside');
    }
    expect((await get('/a%00b')).status).toBe(400);
    expect((await get('/%E0%A4%A')).status).toBe(400);
    expect((await get('/a%5c..%5coutside.txt')).status).toBe(400);
  });

  test('only GET and HEAD', async () => {
    expect((await get('/', 'POST')).status).toBe(405);
    const head = await get('/assets/index-abc.js', 'HEAD');
    expect(head.status).toBe(200);
    expect(await head.text()).toBe('');
  });
});

test('dist without index.html fails startup', async () => {
  const empty = await mkdtemp(path.join(tmpdir(), 'up-web-empty-'));
  await expect(createStaticHandler({ distDir: empty })).rejects.toThrow();
  await rm(empty, { recursive: true, force: true });
});
