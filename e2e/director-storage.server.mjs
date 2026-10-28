import { createServer } from 'node:http';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const checkout = fileURLToPath(new URL('..', import.meta.url));
const root = path.resolve(process.env.ORAFO_DIRECTOR_STORAGE_DIST ?? path.join(checkout, '.local/director-storage/build'));
await readFile(path.join(root, 'e2e/director-storage.html'));
const types = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript; charset=utf-8', '.css': 'text/css; charset=utf-8', '.woff2': 'font/woff2', '.svg': 'image/svg+xml' };
createServer(async (request, response) => {
 try {
  const pathname = decodeURIComponent(new URL(request.url, 'http://127.0.0.1:5443').pathname);
  if (request.method !== 'GET' || pathname.startsWith('/api/')) { response.writeHead(500).end('Forbidden request in local director fixture'); return; }
  if (pathname === '/__ready') { response.writeHead(200).end('ready'); return; }
  const file = path.resolve(root, '.' + (pathname === '/' ? '/e2e/director-storage.html' : pathname));
  const relative = path.relative(root, file);
  if (relative === '..' || relative.startsWith('..' + path.sep) || path.isAbsolute(relative)) { response.writeHead(403).end(); return; }
  response.writeHead(200, { 'Content-Type': types[path.extname(file)] ?? 'application/octet-stream', 'Cache-Control': 'no-store' }).end(await readFile(file));
 } catch { response.writeHead(404).end(); }
}).listen(5443, '127.0.0.1');
