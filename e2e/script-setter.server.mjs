import { createServer } from 'node:http';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('../.local/script-setter-v2/ui/build/', import.meta.url));
const index = path.join(root, 'e2e/script-setter.html');
await readFile(index); // Build the actual React fixture before starting the browser budget.
const contentTypes = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript; charset=utf-8', '.css': 'text/css; charset=utf-8', '.jpg': 'image/jpeg', '.png': 'image/png', '.svg': 'image/svg+xml' };

createServer(async (request, response) => {
  try {
    if (request.method !== 'GET') { response.writeHead(405).end(); return; }
    const pathname = decodeURIComponent(new URL(request.url, 'http://127.0.0.1:5486').pathname);
    if (pathname === '/__ready') { response.writeHead(200, { 'Content-Type': 'text/plain' }).end('ready'); return; }
    if (pathname.startsWith('/api/')) { response.writeHead(500).end('Unmocked API request in isolated script setter fixture'); return; }
    const file = pathname === '/' ? index : path.resolve(root, `.${pathname}`);
    const relative = path.relative(root, file);
    if (relative === '..' || relative.startsWith('..' + path.sep) || path.isAbsolute(relative)) { response.writeHead(403).end(); return; }
    const body = await readFile(file);
    response.writeHead(200, { 'Content-Type': contentTypes[path.extname(file)] ?? 'application/octet-stream', 'Cache-Control': 'no-store' }).end(body);
  } catch { response.writeHead(404).end(); }
}).listen(5486, '127.0.0.1');
