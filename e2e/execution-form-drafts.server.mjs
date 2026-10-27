import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { createServer } from 'node:http';
import { build } from 'vite';
import react from '@vitejs/plugin-react';
const root = fileURLToPath(new URL('..', import.meta.url));
const port = Number(process.env.ORAFO_EXECUTION_DRAFTS_PORT ?? 5295);
const local = path.join(root, '.local/execution-form-drafts');
const source = path.join(local, 'source'), dist = path.join(local, 'dist');
const fixture = path.relative(source, path.join(root, 'e2e/execution-form-drafts.fixture.tsx')).replaceAll(path.sep, '/');

// Build the actual components once before advertising readiness. A local
// artifact avoids cold dev dependency discovery and cross-worktree caches.
await mkdir(source, { recursive: true });
await writeFile(path.join(source, 'index.html'), `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"></head><body><div id="root"></div><script type="module" src="${fixture}"></script></body></html>`);
await build({
  configFile: false, envDir: false, root: source, plugins: [react()],
  resolve: { alias: { '@': path.join(root, 'web') }, dedupe: ['react', 'react-dom'] },
  build: { outDir: dist, emptyOutDir: true },
});

const types = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript; charset=utf-8', '.css': 'text/css; charset=utf-8', '.svg': 'image/svg+xml', '.png': 'image/png' };
createServer(async (request, response) => {
  try {
    const pathname = decodeURIComponent(new URL(request.url, 'http://127.0.0.1').pathname);
    const file = path.resolve(dist, pathname === '/' ? 'index.html' : `.${pathname}`);
    if (!file.startsWith(dist + path.sep)) { response.writeHead(403); response.end(); return; }
    const bytes = await readFile(file);
    response.writeHead(200, { 'Content-Type': types[path.extname(file)] ?? 'application/octet-stream', 'Cache-Control': 'no-store' });
    response.end(bytes);
  } catch { response.writeHead(404); response.end(); }
}).listen(port, '127.0.0.1');
