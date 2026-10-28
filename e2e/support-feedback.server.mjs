import { access } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import path from 'node:path';
import { preview } from 'vite';
const port = Number(process.env.ORAFO_SUPPORT_PORT ?? '5429');
if (!Number.isInteger(port) || port < 1 || port > 65535 || !process.env.ORAFO_SUPPORT_DIST) throw new Error('Explicit frozen support build and valid loopback port required.');
const root = fileURLToPath(new URL('..', import.meta.url)), outDir = path.resolve(process.env.ORAFO_SUPPORT_DIST);
await access(path.join(outDir, 'index.html'));
await preview({ configFile: false, envFile: false, root: path.join(root, 'web'), publicDir: false, appType: 'spa', build: { outDir }, preview: { host: '127.0.0.1', port, strictPort: true, proxy: { '/api': { target: 'http://127.0.0.1:1' }, '/__orafo': { target: 'http://127.0.0.1:1' } } } });
