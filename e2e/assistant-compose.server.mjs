import { createServer } from 'node:http';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('../.local/assistant-compose/build/', import.meta.url));
const index = path.join(root, 'e2e/assistant-compose.html');
await readFile(index); // Compile explicitly before starting the functional test budget.

const types = {
 '.html': 'text/html; charset=utf-8',
 '.js': 'text/javascript; charset=utf-8',
 '.css': 'text/css; charset=utf-8',
 '.svg': 'image/svg+xml',
};

createServer(async (req, res) => {
 try {
  if (req.method !== 'GET') {
   res.writeHead(405).end();
   return;
  }
  const pathname = decodeURIComponent(new URL(req.url, 'http://127.0.0.1:5296').pathname);
  if (pathname === '/__ready') {
   res.writeHead(200, { 'Content-Type': 'text/plain' }).end('ready');
   return;
  }
  const file = pathname === '/' ? index : path.resolve(root, `.${pathname}`);
  const relative = path.relative(root, file);
  if (relative.startsWith('..') || path.isAbsolute(relative)) {
   res.writeHead(403).end();
   return;
  }
  const body = await readFile(file);
  res.writeHead(200, {
   'Content-Type': types[path.extname(file)] ?? 'application/octet-stream',
   'Cache-Control': 'no-store',
  }).end(body);
 } catch {
  res.writeHead(404).end();
 }
}).listen(5296, '127.0.0.1');
