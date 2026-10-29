import { createServer } from 'node:http';
import { readFile, stat } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const root = fileURLToPath(new URL('../.local/contact-auth/build', import.meta.url));
const mime = { '.html': 'text/html; charset=utf-8', '.css': 'text/css; charset=utf-8', '.js': 'text/javascript; charset=utf-8', '.woff2': 'font/woff2', '.svg': 'image/svg+xml' };
createServer(async (request, response) => {
  if (request.url === '/__ready') { response.end('contact-auth-fixture'); return; }
  const name = path.resolve(root, `.${decodeURIComponent(new URL(request.url, 'http://127.0.0.1').pathname)}`);
  if (!name.startsWith(`${root}${path.sep}`)) { response.writeHead(403).end(); return; }
  try {
    if (!(await stat(name)).isFile()) throw Error('not file');
    response.writeHead(200, { 'Content-Type': mime[path.extname(name)] || 'application/octet-stream', 'Cache-Control': 'no-store' });
    response.end(await readFile(name));
  } catch { response.writeHead(404).end(); }
}).listen(5349, '127.0.0.1');
