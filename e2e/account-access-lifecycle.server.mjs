import { createServer } from 'node:http';
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { execFileSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { build } from 'vite';
import react from '@vitejs/plugin-react';
import tailwind from '@tailwindcss/postcss';

const root = fileURLToPath(new URL('..', import.meta.url));
const evidence = path.resolve(process.env.ORAFO_ACCOUNT_ACCESS_LIFECYCLE_EVIDENCE ?? path.join(root, '.local/account-access-lifecycle'));
const source = path.join(evidence, 'source'), dist = path.join(evidence, 'build');
const reference = process.env.ORAFO_ACCOUNT_ACCESS_LIFECYCLE_COMPONENT_REF;
if (reference && !/^[a-f0-9]{7,40}$/i.test(reference)) throw Error('Historical component reference must be a fixed Git commit.');
const historical = reference ? execFileSync('git', ['show', `${reference}:web/components/account-access.tsx`], { cwd: root, encoding: 'utf8' }) : null;
await mkdir(source, { recursive: true });
await writeFile(path.join(source, 'index.html'), `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><div id="root"></div><script type="module" src="${path.relative(source, path.join(root, 'e2e/account-access-lifecycle.fixture.tsx')).replaceAll(path.sep, '/')}"></script></html>`);
await build({ configFile: false, envDir: false, root: source, cacheDir: path.join(evidence, 'vite-cache'),
  plugins: [{ name: 'fixed-historical-account-source', enforce: 'pre', transform(_code, id) { if (historical && id.replaceAll('\\', '/').endsWith('/web/components/account-access.tsx')) return historical; } }, react()],
  css: { postcss: { plugins: [tailwind()] } }, resolve: { dedupe: ['react', 'react-dom'], alias: [
    { find: '@/components/ui/dialog', replacement: path.join(root, 'e2e/account-access-lifecycle.probe.tsx') },
    { find: './ui/alert-dialog', replacement: path.join(root, 'e2e/account-access-lifecycle.probe.tsx') },
    { find: '@', replacement: path.join(root, 'web') },
  ] }, build: { outDir: dist, emptyOutDir: true } });
const mime = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript; charset=utf-8', '.css': 'text/css; charset=utf-8', '.woff2': 'font/woff2' };
createServer(async (request, response) => {
  try {
    const pathname = new URL(request.url, 'http://127.0.0.1').pathname;
    if (pathname === '/__ready') { response.end('account-access-lifecycle'); return; }
    const file = path.resolve(dist, pathname === '/' ? 'index.html' : `.${decodeURIComponent(pathname)}`);
    if (!file.startsWith(`${dist}${path.sep}`)) { response.writeHead(403).end(); return; }
    const bytes = await readFile(file);
    response.writeHead(200, { 'Content-Type': mime[path.extname(file)] ?? 'application/octet-stream', 'Cache-Control': 'no-store' });
    response.end(bytes);
  } catch { response.writeHead(404).end(); }
}).listen(5417, '127.0.0.1');
