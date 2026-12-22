/// <reference types="node" />
// Static handler for the production web server. It serves only the built
// SPA from DIST_DIR: no API proxying (Nginx routes /api/v1/ to the private
// API), no directory listings, no dotfiles, and no paths outside DIST_DIR.
import { readFile, realpath, stat } from 'node:fs/promises';
import path from 'node:path';

const CONTENT_TYPES: Record<string, string> = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.mjs': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.map': 'application/json; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.jpg': 'image/jpeg',
  '.jpeg': 'image/jpeg',
  '.webp': 'image/webp',
  '.gif': 'image/gif',
  '.ico': 'image/x-icon',
  '.woff': 'font/woff',
  '.woff2': 'font/woff2',
  '.txt': 'text/plain; charset=utf-8',
  '.webmanifest': 'application/manifest+json',
};

const IMMUTABLE = 'public, max-age=31536000, immutable';
const REVALIDATE = 'no-cache';
const SHORT = 'public, max-age=3600';

function plain(status: number, body: string, extra: Record<string, string> = {}): Response {
  return new Response(body, {
    status,
    headers: { 'Content-Type': 'text/plain; charset=utf-8', 'Cache-Control': 'no-store', 'X-Content-Type-Options': 'nosniff', ...extra },
  });
}

function apiNotFound(): Response {
  return new Response(JSON.stringify({ error: { code: 'NOT_FOUND', message: 'Not found' } }), {
    status: 404,
    headers: { 'Content-Type': 'application/json; charset=utf-8', 'Cache-Control': 'no-store', 'X-Content-Type-Options': 'nosniff' },
  });
}

export interface StaticHandlerOptions {
  distDir: string;
}

/** Builds a fetch handler bound to one resolved dist directory. */
export async function createStaticHandler({ distDir }: StaticHandlerOptions): Promise<(request: Request) => Promise<Response>> {
  const root = await realpath(path.resolve(distDir));
  const indexPath = path.join(root, 'index.html');
  if (!(await stat(indexPath)).isFile()) {
    throw new Error('DIST_DIR has no index.html');
  }

  async function file(filePath: string, cacheControl: string, head: boolean): Promise<Response> {
    const body = await readFile(filePath);
    const type = CONTENT_TYPES[path.extname(filePath).toLowerCase()] ?? 'application/octet-stream';
    return new Response(head ? null : body, {
      status: 200,
      headers: {
        'Content-Type': type,
        'Content-Length': String(body.byteLength),
        'Cache-Control': cacheControl,
        'X-Content-Type-Options': 'nosniff',
      },
    });
  }

  // resolveInside returns a regular file under root, or null.
  async function resolveInside(relative: string): Promise<string | null> {
    const candidate = path.join(root, relative);
    if (candidate !== root && !candidate.startsWith(root + path.sep)) {
      return null;
    }
    try {
      const real = await realpath(candidate);
      if (!real.startsWith(root + path.sep)) {
        return null; // a symlink escaping the dist directory
      }
      return (await stat(real)).isFile() ? real : null;
    } catch {
      return null;
    }
  }

  return async function handle(request: Request): Promise<Response> {
    const url = new URL(request.url);
    const pathname = url.pathname;

    if (pathname === '/healthz') {
      return request.method === 'GET' || request.method === 'HEAD' ? plain(200, request.method === 'HEAD' ? '' : 'ok\n') : plain(405, 'Method Not Allowed\n', { Allow: 'GET, HEAD' });
    }
    // The API lives on the private instance behind Nginx. Anything under
    // /api reaching this server is a misroute and must never become HTML.
    if (pathname === '/api' || pathname.startsWith('/api/')) {
      return apiNotFound();
    }
    if (request.method !== 'GET' && request.method !== 'HEAD') {
      return plain(405, 'Method Not Allowed\n', { Allow: 'GET, HEAD' });
    }
    const head = request.method === 'HEAD';

    let decoded: string;
    try {
      decoded = decodeURIComponent(pathname);
    } catch {
      return plain(400, 'Bad Request\n');
    }
    if (decoded.includes('\0') || decoded.includes('\\')) {
      return plain(400, 'Bad Request\n');
    }
    const segments = decoded.split('/').filter(Boolean);
    if (segments.some((segment) => segment === '..' || segment.startsWith('.'))) {
      return plain(404, 'Not Found\n');
    }
    const relative = segments.join('/');

    if (relative !== '' && relative !== 'index.html') {
      const found = await resolveInside(relative);
      if (found) {
        return file(found, relative.startsWith('assets/') ? IMMUTABLE : SHORT, head);
      }
      // A missing asset is a 404, not the SPA shell, so broken builds show up.
      if (path.posix.extname(relative) !== '') {
        return plain(404, 'Not Found\n');
      }
    }
    return file(indexPath, REVALIDATE, head);
  };
}
