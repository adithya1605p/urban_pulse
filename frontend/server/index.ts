/// <reference types="node" />
// Production web server for the public instance. Bun serves the built SPA
// on loopback; Nginx terminates TLS in front of it and proxies /api/v1/ to
// the private API instance. Env: HOST, PORT, DIST_DIR, NODE_ENV.
import path from 'node:path';
import { createStaticHandler } from './handler.ts';

declare const Bun: {
  serve(options: { hostname: string; port: number; fetch: (request: Request) => Promise<Response> | Response }): { stop(): void; port: number };
};

const host = process.env.HOST || '127.0.0.1';
const port = Number(process.env.PORT || '3000');
const distDir = process.env.DIST_DIR || path.resolve(import.meta.dirname, '../dist');

if (!Number.isInteger(port) || port < 1 || port > 65535) {
  console.error('invalid PORT');
  process.exit(2);
}

const handle = await createStaticHandler({ distDir });
const server = Bun.serve({
  hostname: host,
  port,
  fetch: async (request) => {
    try {
      return await handle(request);
    } catch {
      console.error('request failed', { method: request.method, path: new URL(request.url).pathname });
      return new Response('Internal Server Error\n', { status: 500, headers: { 'Content-Type': 'text/plain; charset=utf-8' } });
    }
  },
});
console.log(JSON.stringify({ msg: 'web server listening', host, port: server.port, env: process.env.NODE_ENV ?? 'development' }));

for (const signal of ['SIGTERM', 'SIGINT'] as const) {
  process.on(signal, () => {
    server.stop();
    process.exit(0);
  });
}
