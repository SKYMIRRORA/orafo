import http from 'node:http';
import fs from 'node:fs/promises';
import path from 'node:path';
import { buildLegacyFixture } from './script-setter-legacy-feedback.build.mjs';

// Always build first: a stale or missing private bundle must never stand in for these guarded inputs.
const fixture = await buildLegacyFixture();
const types = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.jpg': 'image/jpeg', '.png': 'image/png', '.svg': 'image/svg+xml', '.woff2': 'font/woff2' };
http.createServer(async (req, res) => {
  res.setHeader('Cache-Control', 'no-store');
  if (req.method !== 'GET') { res.writeHead(405); res.end('fixture_write_blocked'); return; }
  let name;
  try { name = decodeURIComponent(new URL(req.url, 'http://fixture').pathname); }
  catch { res.writeHead(400); res.end(); return; }
  if (name === '/__ready') { res.end('owned-v1-setter-' + fixture.phase); return; }
  if (name === '/api' || name.startsWith('/api/')) { res.writeHead(503); res.end('unexpected_fixture_request'); return; }
  let file;
  if (name === '/' || name === '/' + fixture.htmlPath) file = path.join(fixture.buildDirectory, fixture.htmlPath);
  else if (name.startsWith('/assets/')) file = path.resolve(fixture.buildDirectory, '.' + name);
  else { res.writeHead(404); res.end(); return; }
  const relative = path.relative(fixture.buildDirectory, file);
  if (relative === '..' || relative.startsWith('..' + path.sep) || path.isAbsolute(relative)) { res.writeHead(404); res.end(); return; }
  try {
    const bytes = await fs.readFile(file);
    res.writeHead(200, { 'Content-Type': types[path.extname(file)] ?? 'application/octet-stream' });
    res.end(bytes);
  } catch { res.writeHead(404); res.end(); }
}).listen(5497, '127.0.0.1');
