import { createServer } from 'node:http';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { createHash } from 'node:crypto';
const worktree = fileURLToPath(new URL('..', import.meta.url));
const root = fileURLToPath(new URL('../.local/web5-sidebar-reconcile/build/', import.meta.url));
const index = path.join(root, 'e2e/sidebar-4nav.html');
await readFile(index);
const receipt = JSON.parse(await readFile(path.join(worktree, '.local/web5-sidebar-reconcile/build-receipt.json'), 'utf8'));
for (const source of receipt.sources) {
  const current = createHash('sha256').update(await readFile(path.join(worktree, source.path))).digest('hex');
  if (current !== source.sha256) throw new Error('Source changed since fixture build: ' + source.path);
}
const types = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript; charset=utf-8', '.css': 'text/css; charset=utf-8', '.svg': 'image/svg+xml', '.woff2': 'font/woff2' };
createServer(async (req, res) => {
  try {
    if (req.method !== 'GET') return void res.writeHead(405).end();
    const pathname = decodeURIComponent(new URL(req.url, 'http://127.0.0.1:54084').pathname);
    if (pathname === '/__ready') return void res.writeHead(200).end('ready');
    const file = pathname === '/' ? index : path.resolve(root, '.' + pathname);
    const relative = path.relative(root, file);
    if (relative.startsWith('..') || path.isAbsolute(relative)) return void res.writeHead(403).end();
    res.writeHead(200, { 'Content-Type': types[path.extname(file)] ?? 'application/octet-stream', 'Cache-Control': 'no-store' }).end(await readFile(file));
  } catch { res.writeHead(404).end(); }
}).listen(54084, '127.0.0.1');
