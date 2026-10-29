import { createServer } from 'node:http';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const checkout = fileURLToPath(new URL('..', import.meta.url));
const allowed = path.join(checkout, '.local/r1026-02-integration/phase11-main-2905');
const owned = path.resolve(process.env.ORAFO_ASSET_PREVIEW_RETRY_ROOT ?? path.join(allowed, 'audio-retry-red'));
if (path.dirname(owned) !== allowed || !/^audio-retry-(red|green)$/.test(path.basename(owned))) throw new Error('Asset retry server requires an owned phase11 directory');
const port = Number(process.env.ORAFO_ASSET_PREVIEW_RETRY_PORT ?? 5447);
if (!Number.isSafeInteger(port) || port < 1024 || port > 65535) throw new Error('Invalid owned fixture port');
const root = path.join(owned, 'dist');
await readFile(path.join(root, 'e2e/asset-preview-retry.html'));
// Valid PCM silence exercises native metadata loading. The video control also
// accepts this audio-only container; this test proves rereading, not codec quality.
const wav = Buffer.alloc(44 + 32_000);
wav.write('RIFF'); wav.writeUInt32LE(wav.length - 8, 4); wav.write('WAVEfmt ', 8); wav.writeUInt32LE(16, 16); wav.writeUInt16LE(1, 20); wav.writeUInt16LE(1, 22); wav.writeUInt32LE(16_000, 24); wav.writeUInt32LE(32_000, 28); wav.writeUInt16LE(2, 32); wav.writeUInt16LE(16, 34); wav.write('data', 36); wav.writeUInt32LE(wav.length - 44, 40);
const image = Buffer.from('<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32"><rect width="32" height="32" fill="green"/></svg>');
const ledger = { requests: [], media: {}, violations: [] };
const types = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript; charset=utf-8', '.css': 'text/css; charset=utf-8', '.woff2': 'font/woff2', '.svg': 'image/svg+xml' };
createServer(async (request, response) => {
 try {
  const url = new URL(request.url, `http://127.0.0.1:${port}`), pathname = decodeURIComponent(url.pathname);
  response.setHeader('Cache-Control', 'no-store');
  ledger.requests.push({ method: request.method, url: url.pathname + url.search });
  if (request.method !== 'GET' || pathname.startsWith('/api/')) { ledger.violations.push({ method: request.method, url: url.pathname }); response.writeHead(500).end('Forbidden request in isolated media fixture'); return; }
  if (pathname === '/__ready') { response.writeHead(200).end('ready'); return; }
  if (pathname === '/__ledger') { response.writeHead(200, { 'Content-Type': 'application/json' }).end(JSON.stringify(ledger)); return; }
  if (pathname === '/favicon.ico') { response.writeHead(204).end(); return; }
  if (/^\/media\/(audio|image|video)-(a|b)\.(wav|svg)$/.test(pathname)) {
   const key = url.pathname + url.search, count = ledger.media[key] = (ledger.media[key] ?? 0) + 1;
   if (url.searchParams.get('always') === '1' || count === 1 && !pathname.includes('-b.')) { response.writeHead(503).end('Synthetic first-read media failure'); return; }
   const bytes = pathname.endsWith('.svg') ? image : wav;
   response.writeHead(200, { 'Content-Type': pathname.endsWith('.svg') ? 'image/svg+xml' : 'audio/wav', 'Content-Length': bytes.length, 'Accept-Ranges': 'none' }).end(bytes); return;
  }
  const file = path.resolve(root, '.' + (pathname === '/' ? '/e2e/asset-preview-retry.html' : pathname));
  const relative = path.relative(root, file);
  if (relative === '..' || relative.startsWith('..' + path.sep) || path.isAbsolute(relative)) { response.writeHead(403).end(); return; }
  response.writeHead(200, { 'Content-Type': types[path.extname(file)] ?? 'application/octet-stream' }).end(await readFile(file));
 } catch { response.writeHead(404).end(); }
}).listen(port, '127.0.0.1');
